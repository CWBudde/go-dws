package js

import (
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir/browser"
)

// EmitHarness emits a checked Node.js program for the trusted upstream
// JavaScript harness, including its typed external and inline bindings.
func EmitHarness(m *browser.Program, opts Options) ([]byte, error) {
	if m == nil || !m.Standalone || m.Release {
		return nil, errors.New("expected checked standalone JavaScript bindings")
	}
	h := &browserHost{Program: m, links: make(map[string]string)}
	h.reserveInlineNames()
	return emit(m.Module, false, h, opts)
}

func (e *emitter) page() bool {
	return e.browser != nil && !e.browser.Standalone
}

// UJSCodeGenTests.Execution exposes these two functions to raw asm. Typed
// DWScript Print calls continue through their regular builtin adapters.
const standaloneBindings = `function Print(s) {
  if (s === true) $write("True");
  else if (s === false) $write("False");
  else if (Array.isArray(s)) $write(JSON.stringify(s));
  else if (s === null) $write("Null");
  else if (s !== undefined) $write(String(s));
}
function PrintLn(s) { Print(s); $write("\n"); }`

// Only scan compiler-generated expressions. Their strings are JSON literals,
// and property names following a dot cannot refer to a lexical binding.
// Never rewrite raw asm or the accessors that deliberately look up its names.
var expressionToken = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\.?[a-zA-Z_$][a-zA-Z_$0-9]*`)

func (h *browserHost) protectHelpers(expr string) string {
	if !h.Standalone || len(h.Inline) == 0 {
		return expr
	}
	return expressionToken.ReplaceAllStringFunc(expr, func(name string) string {
		if !h.reserved[name] {
			return name
		}
		switch name {
		case "Array", "BigInt", "Boolean", "Date", "Error", "Infinity", "JSON", "Map",
			"Math", "NaN", "Number", "Object", "String", "parseInt", "undefined":
		default:
			if !strings.HasPrefix(name, "$") {
				return name
			}
		}
		if !slices.Contains(h.helpers, name) {
			h.helpers = append(h.helpers, name)
		}
		return h.host + "." + name
	})
}

// Capture the helpers the generated expressions actually use before entering
// the scope of any asm declarations with the same names.
func (e *emitter) bindHost() {
	if h := e.browser; h != nil && h.Standalone && (len(h.accessors) != 0 || len(h.helpers) != 0) {
		e.line("const " + h.host + " = { " + strings.Join(append([]string{"imports: []"}, h.helpers...), ", ") + " };")
	}
}

// Accessors defer lookup until use. A global imported by a unit can be
// initialized before the first block of embedded JavaScript runs.
func (e *emitter) bindImports() {
	if e.browser != nil && e.browser.Standalone && len(e.browser.accessors) != 0 {
		e.line(e.browser.host + ".imports = [" + strings.Join(e.browser.accessors, ", ") + "];")
	}
}

func (h *browserHost) externalVariable(name string) string {
	if !h.Standalone {
		return h.link(name) + ".value"
	}
	// The standalone host has no enclosing page declarations. An initialized
	// external must be writable even if the global does not yet exist.
	ref := "globalThis"
	for _, part := range strings.Split(name, ".") {
		ref += "[" + quoted(part) + "]"
	}
	return ref
}
