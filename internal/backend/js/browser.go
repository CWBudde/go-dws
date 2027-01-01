package js

import (
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/ir/browser"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type browserHost struct {
	*browser.Program
	resume      string
	host        string
	links       map[string]string
	reserved    map[string]bool
	accessors   []string
	importNames []string
	helpers     []string
}

// ResumeName is the one page-level binding needed when a generator
// continues across script tags. The caller chooses a free numeric suffix.
func ResumeName(id uint) string {
	return "$dwsResume" + strconv.FormatUint(uint64(id), 10)
}

func (h *browserHost) prefix() string {
	if h.resume == "" {
		return ";"
	}
	return ";let " + h.resume + " = "
}

// EmitBrowser returns one fragment per pas2js section. A generator keeps
// locals, unit initialization and finalization in a single activation while
// the page runs its own JavaScript between calls. Single sections need no
// global binding. Script failures propagate to the browser.
func EmitBrowser(m *browser.Program, sections int, id uint, opts BrowserOptions) ([]string, error) {
	if sections < 1 {
		return nil, errors.New("browser program has no sections")
	}
	if m.Release {
		opts = BrowserOptions{Optimize: true, SmartLink: true, Obfuscate: true}
	}
	h := &browserHost{Program: m, links: make(map[string]string)}
	h.reserveInlineNames()
	if sections > 1 {
		h.resume = ResumeName(id)
	}
	code, err := emit(m.Module, false, h, Options{Optimize: opts.Optimize, Obfuscate: opts.Obfuscate})
	if err != nil {
		return nil, err
	}
	body, err := opts.transform(string(code), false)
	if err != nil {
		return nil, err
	}
	out := make([]string, sections)
	out[0] = h.prefix() + "(($page) => {\n" + body + "\n})([" + strings.Join(h.accessors, ", ") + "]);\n"
	if opts.Obfuscate {
		out[0], err = opts.transform(out[0], true)
		if err != nil {
			return nil, err
		}
		// Adjacent raw code may end in an expression without a semicolon.
		out[0] = ";" + out[0]
	}
	if h.resume != "" {
		for i := range out {
			out[i] += ";" + h.resume + ".next();"
		}
		out[sections-1] += h.resume + " = undefined;"
	}
	return out, nil
}

// Inline code shares a lexical scope with the generated program (including
// return and loop control). Keep compiler variables out of the way of page
// references and local declarations. Reserving extra words from comments
// and literals is harmless and avoids a second JavaScript parser.
var inlineName = regexp.MustCompile(`[a-zA-Z_$][a-zA-Z_$0-9]*`)

func (h *browserHost) reserveInlineNames() {
	h.reserved = make(map[string]bool)
	if h.Standalone {
		// Names used only by external declarations may never appear
		// in raw code. Keep generated fn_, g_ and v_ locals distinct.
		for _, imp := range h.Imports {
			root, _, _ := strings.Cut(imp.Name, ".")
			h.reserved[root] = true
		}
		for _, class := range h.Classes {
			root, _, _ := strings.Cut(class.External, ".")
			h.reserved[root] = true
		}
	}
	for _, block := range h.Inline {
		for _, raw := range block.Fragments {
			for _, name := range inlineName.FindAllString(raw, -1) {
				h.reserved[name] = true
			}
		}
	}
}

func (e *emitter) browserCall(fn *ir.Function, args []string) string {
	if block := e.browser.Inline[fn]; block != nil {
		return e.inlineScript(block, fn, args)
	}
	if imp, ok := e.browser.Imports[fn]; ok {
		return e.pageCall(fn, imp, args)
	}
	return e.pageBuiltin(fn, args, ident.Normalize(fn.Name))
}

func (e *emitter) pageBuiltin(fn *ir.Function, args []string, name string) string {
	switch name {
	case "browser.object":
		return "({})"
	case "browser.new":
		for i, a := range args {
			args[i] = e.toPage(fn.Params[i].Type, a)
		}
		return "new (" + pageClass(fn.Return) + ")(" + strings.Join(args, ", ") + ")"
	case "browser.cast":
		return "(" + e.toPage(fn.Params[0].Type, args[0]) + ")"
	case "object.is":
		if len(args) == 2 && fn.Params[1].Type == ir.Int {
			return "$pageIs(" + args[0] + ", Number(" + args[1] + "))"
		}
	case "browser.yield":
		if e.browser.resume != "" && signature(fn, ir.Void) {
			return "yield"
		}
	case "browser.await":
		return e.toPage(fn.Params[0].Type, "(await "+args[0]+")")
	case "print", "println":
		if e.browser.Standalone {
			return ""
		}
		if name == "println" {
			name = "PrintLn"
		} else {
			name = "Print"
		}
		return e.pageCall(fn, browser.Import{Name: name}, args)
	}
	return e.pageDynamic(fn, args, name)
}

func (e *emitter) pageDynamic(fn *ir.Function, args []string, name string) string {
	switch name {
	case "browser.from":
		switch fn.Return {
		case ir.Int:
			return "$pageInteger(" + args[0] + ")"
		case ir.Bool:
			return "Boolean(" + args[0] + ")"
		case ir.String:
			return "String(" + args[0] + ")"
		case ir.Float:
			return "Number(" + args[0] + ")"
		}
		return "(" + e.fromPage(fn.Return, args[0]) + ")"
	case "browser.typeof":
		return "(typeof " + e.toPage(fn.Params[0].Type, args[0]) + ")"
	case "defined":
		if len(args) == 1 {
			return "(" + args[0] + " !== undefined)"
		}
	case "browser.keys":
		return "Object.keys(" + args[0] + ").map(value => ({value}))"
	case "browser.invoke":
		return args[0] + "(" + strings.Join(args[1:], ", ") + ")"
	case "browser.method":
		return args[0] + "[" + args[1] + "](" + strings.Join(args[2:], ", ") + ")"
	case "browser.read":
		return e.fromPage(fn.Return, args[0]+"["+args[1]+"]")
	case "browser.write":
		t := fn.Params[2].Type
		v := e.toPage(t, args[2])
		if e.definition(t).Kind == ir.ArrayType {
			// A typed array stored in a dynamic property is a value
			// snapshot. Explicit casts still share the underlying array.
			v = "Array.from(" + v + ")"
		}
		return args[0] + "[" + args[1] + "] = " + v
	}
	return ""
}

// Keep lexical page variables and dotted receivers outside the generated
// scope, even when they happen to have the same names as compiler locals.
// Only an identifier can be emitted verbatim. All keys are quoted.
var pageIdentifier = regexp.MustCompile(`^[a-zA-Z_$][a-zA-Z_$0-9]*$`)

const pageReserved = " arguments await break case catch class const continue debugger default delete do else enum eval export extends false finally for function if implements import in instanceof interface let new null package private protected public return static super switch this throw true try typeof var void while with yield "

func (h *browserHost) link(name string) string {
	if seen := h.links[name]; seen != "" {
		return seen
	}
	path := strings.Split(name, ".")
	root := path[0]
	arg := "$arg"
	if root == arg {
		arg += "$"
	}
	if !pageIdentifier.MatchString(root) || strings.Contains(pageReserved, " "+root+" ") {
		root = "globalThis[" + quoted(root) + "]"
	} else if h.Standalone && strings.HasPrefix(root, "$") {
		// Standalone accessors run inside the program so they can close
		// over asm declarations. Prefer a provided host binding to a
		// same-named compiler local (such as $write). Look up at call
		// time, after initialization, and retain any dotted receiver.
		key := quoted(root)
		root = "(" + key + " in globalThis ? globalThis[" + key + "] : " + root + ")"
	}
	for _, s := range path[1:] {
		root += "[" + quoted(s) + "]"
	}
	table := "$page"
	if h.Standalone {
		table = h.host + ".imports"
		h.importNames = append(h.importNames, name)
	}
	ref := table + "[" + strconv.Itoa(len(h.accessors)) + "]"
	h.links[name] = ref
	accessor := "{get value() { return " + root + "; }, "
	if !h.Standalone {
		// Standalone external variables use externalVariable directly.
		accessor += "set value(" + arg + ") { " + root + " = " + arg + "; }, "
	}
	h.accessors = append(h.accessors, accessor+"call(..."+arg+") { return "+root+"(..."+arg+"); }}")
	return ref
}

func (e *emitter) toPage(t ir.Type, v string) string {
	if t == ir.Int || e.definition(t).Kind == ir.EnumType {
		return "Number(" + v + ")"
	}
	if d := e.definition(t); d.Kind == ir.ArrayType {
		var owner string
		if e.browser.Standalone && e.managed(d.Elem) {
			owner = ", $hostArray"
		}
		return "$outArray(" + v + ", " + strconv.Itoa(int(t)) + ", x => " + e.toPage(d.Elem, "x") + ", x => " + e.fromPage(d.Elem, "x") + owner + ")"
	} else if d.Kind == ir.FunctionType {
		return e.pageCallback(t, v, true)
	}
	return v
}

func (e *emitter) fromPage(t ir.Type, v string) string {
	if t == ir.Int || e.definition(t).Kind == ir.EnumType {
		return "BigInt(" + v + ")"
	}
	if d := e.definition(t); d.Kind == ir.ArrayType {
		return "$inArray(" + v + ", " + strconv.Itoa(int(t)) + ", x => " + e.fromPage(d.Elem, "x") + ", x => " + e.toPage(d.Elem, "x") + ")"
	} else if d.Kind == ir.FunctionType {
		return e.pageCallback(t, v, false)
	}
	return v
}

// Convert parameters in the opposite direction from the returned value.
// One page function can have several DWScript signatures.
func (e *emitter) pageCallback(t ir.Type, v string, outward bool) string {
	d := e.definition(t)
	in, out := e.fromPage, e.toPage
	if !outward {
		in, out = out, in
	}
	args := make([]string, len(d.Params))
	for i, typ := range d.Params {
		args[i] = in(typ, "a["+strconv.Itoa(i)+"]")
	}
	call := out(d.Return, "fn("+strings.Join(args, ", ")+")")
	if outward && e.browser.Standalone {
		call += ", $hostCallbacks"
	}
	return "$pageCallback(" + v + ", " + strconv.Itoa(int(t)) + ", " + strconv.FormatBool(outward) + ", (fn, a) => " + call + ")"
}

func (e *emitter) pageCell(t ir.Type, ref string) string {
	return "{get value(){ return " + e.fromPage(t, ref) + "; }, set value(x){ " + ref + " = " + e.toPage(t, "x") + "; }}"
}

func (e *emitter) pageCall(fn *ir.Function, imp browser.Import, args []string) string {
	for i, a := range args {
		args[i] = e.toPage(fn.Params[i].Type, a)
	}
	start := 0
	var target string
	if imp.Owner == ir.Invalid {
		ref := e.browser.link(imp.Name)
		if imp.Property {
			target = ref + ".value"
		} else {
			target = ref + ".call"
		}
	} else {
		start = 1
		receiver := args[0]
		if imp.Static {
			receiver = pageClass(imp.Owner)
		}
		target = receiver + "[" + quoted(imp.Name) + "]"
	}
	if imp.Property {
		if len(args) > start {
			target += "[" + args[start] + "]"
		}
	} else {
		target += "(" + strings.Join(args[start:], ", ") + ")"
	}
	return e.fromPage(fn.Return, target)
}

var scriptEnd = regexp.MustCompile(`(?i)</script`)

// A standalone binding can replace an owning slot, just like a DWScript
// var argument. Assign inline values into their existing backing storage.
func (e *emitter) inlineBinding(t ir.Type, arg string) string {
	var store string
	if e.browser.Standalone && e.managed(t) {
		store = ", $storeRef"
		if e.inline(t) {
			store = ", (slot, value) => $assign($writable(slot), value)"
		}
	}
	return "$pageBinding(" + arg + ", x => " + e.toPage(t, "x") + ", x => " + e.fromPage(t, "x") + store + ")"
}

func (e *emitter) inlineScript(block *browser.Block, fn *ir.Function, args []string) string {
	var code strings.Builder
	if e.page() {
		code.WriteString("{\n")
	}
	for i, arg := range args {
		code.WriteString(block.Fragments[i])
		param := fn.Params[i].Type
		if e.definition(param).Kind != ir.AddressType {
			code.WriteString(e.browser.protectHelpers(e.toPage(param, arg)))
			continue
		}
		binding := e.inlineBinding(e.definition(param).Elem, arg)
		code.WriteString(e.browser.protectHelpers(binding))
		if !block.Boxed[i] {
			code.WriteString(".v")
		}
	}
	code.WriteString(block.Fragments[len(args)])
	if !e.page() {
		// Declarations must remain visible to the entry routine's accessors.
		return code.String() + "\n"
	}
	code.WriteString("\n}")
	// Browsers recognize a closing tag even in a JS string or comment.
	return scriptEnd.ReplaceAllStringFunc(code.String(), func(tag string) string { return `<\` + tag[1:] })
}
