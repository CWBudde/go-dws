// Package js emits Node.js and browser programs from verified DWScript SSA.
package js

import (
	"errors"
	"fmt"
	"strings"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Emit structures a module and emits a script that invokes its parameterless
// entry procedure once. The result is valid in both CommonJS and ES modules.
// Interfaces boxed in Variants use the same representation as DWScript.
// Invalid input and unsupported operations return no partial script.
func Emit(m *ir.Module) ([]byte, error) {
	return EmitWithOptions(m, Options{})
}

// EmitForUJSCodeGen preserves the Variant conventions of upstream's JavaScript
// harness. It shares the production lowering and cleanup path.
func EmitForUJSCodeGen(m *ir.Module) ([]byte, error) {
	return emit(m, false, nil, Options{})
}

func emit(m *ir.Module, nativeVariants bool, browser *browserHost, opts Options) ([]byte, error) {
	tree, err := structure.Build(m)
	if err != nil {
		return nil, fmt.Errorf("invalid IR: %w", err)
	}
	if len(tree.Functions) == 0 || tree.Functions[0].Source.Builtin || tree.Functions[0].Source.Abstract || tree.Functions[0].Source.Return != ir.Void || len(tree.Functions[0].Source.Params) != 0 {
		return nil, errors.New("JavaScript requires a parameterless procedure as entry")
	}
	e := emitter{
		browser: browser, options: opts,
		module: m, globals: make(map[*ir.Global]string), routines: make(map[*ir.Function]string),
		nativeVariants: nativeVariants,
	}
	if opts.SmartLink && !e.page() {
		e.link()
	}
	if err = e.checkLayouts(); err != nil {
		return nil, err
	}
	if err = e.script(tree); err != nil {
		return nil, err
	}
	code := e.out.String()
	if !e.page() {
		code, err = opts.transform(code, api.PlatformNode)
		if err != nil {
			// A trusted asm block can supply syntax the JS transform
			// rejects. Attribute that rejection to the individual driver.
			if browser != nil && len(browser.Inline) != 0 {
				return nil, fmt.Errorf("%w: %w", backend.ErrUnsupported, err)
			}
			return nil, err
		}
	}
	return []byte(code), nil
}

type emitter struct {
	direct         map[methodSlot]bool
	constants      map[*ir.Value]any
	live           *liveSet
	browser        *browserHost
	module         *ir.Module
	globals        map[*ir.Global]string
	routines       map[*ir.Function]string
	functionIDs    map[*ir.Function]int
	values         map[*ir.Value]string
	routine        string
	out            strings.Builder
	depth          int
	options        Options
	nativeVariants bool
	inBody         bool
}

func (e *emitter) line(s string) {
	if e.inBody && e.browser != nil && e.browser.Standalone {
		s = e.browser.protectHelpers(s)
	}
	e.rawLine(s)
}

func (e *emitter) rawLine(s string) {
	if s != "" {
		e.out.WriteString(strings.Repeat("  ", e.depth))
		e.out.WriteString(s)
	}
	e.out.WriteByte('\n')
}

func (e *emitter) claim(names nameSet, prefix, source string) string {
	name := names.claim(prefix, source)
	for e.browser != nil && e.browser.reserved[name] {
		name = names.claim(prefix, source)
	}
	return name
}

func (e *emitter) script(tree *structure.Module) error {
	if !e.page() {
		e.line("(() => {")
	}
	e.depth++
	e.line("\"use strict\";")
	names := make(nameSet)
	if e.browser != nil && e.browser.Standalone {
		e.browser.host = e.claim(names, "g_", "Host")
	}
	e.prelude()
	e.line("")
	for _, g := range tree.Source.Globals {
		if e.live != nil && !e.live.globals[g] {
			continue
		}
		name := e.claim(names, "g_", g.Name)
		e.globals[g] = name
		value := e.cell(g.Type)
		if e.browser != nil && e.browser.Globals[g] != "" {
			value = e.pageCell(g.Type, e.browser.externalVariable(e.browser.Globals[g]))
		}
		e.line("const " + name + " = " + value + ";")
	}
	if err := e.declare(tree, names); err != nil {
		return err
	}
	if err := e.classes(); err != nil {
		return err
	}
	for _, fn := range tree.Functions {
		if e.keeps(fn.Source) && !fn.Source.Builtin && !fn.Source.Abstract {
			if err := e.function(fn); err != nil {
				return fmt.Errorf("function %q: %w", fn.Source.Name, err)
			}
		}
	}
	if e.page() {
		// EmitBrowser supplies the host wrapper after linking the body.
		e.line("return $program();")
		return nil
	}
	e.bindHost()
	e.line("try {")
	if e.browser != nil && e.browser.Standalone {
		e.line("  $runStandalone($program);")
	} else {
		e.line("  $program();")
	}
	e.line("} catch (e) {")
	e.failure()
	e.line("}")
	e.depth--
	e.line("})();")
	return nil
}

func (e *emitter) declare(tree *structure.Module, names nameSet) error {
	// Declare names before emitting any bodies so mutual and recursive calls
	// resolve by declaration identity, even with repeated source names.
	e.functionIDs = make(map[*ir.Function]int, len(tree.Functions))
	for i, fn := range tree.Functions {
		f := fn.Source
		e.functionIDs[f] = i
		if !e.keeps(f) {
			continue
		}
		switch {
		case i == 0:
			e.routines[f] = "$program"
		case f.Abstract:
			continue
		case f.Builtin:
			if e.browser != nil && e.browser.Standalone {
				if err := checkStandaloneBlock(e.browser.Inline[f]); err != nil {
					return err
				}
			}
			if _, err := e.builtin(f, make([]string, len(f.Params)), token.Position{}); err != nil {
				return err
			}
		default:
			e.routines[f] = e.claim(names, "fn_", f.Name)
		}
	}
	return nil
}

// Standalone exception messages always identify the DWScript routine,
// including when its private JavaScript identifier has been shortened.
func (e *emitter) diagnosticName(f *ir.Function) string {
	if f == e.module.Functions[0] || e.page() && e.options.Obfuscate {
		return ""
	}
	return f.Name
}

func (e *emitter) function(fn *structure.Function) error {
	e.routine = e.diagnosticName(fn.Source)
	e.values = make(map[*ir.Value]string, len(fn.Locals)+len(fn.Source.Params))
	if e.options.Optimize {
		e.constants = make(map[*ir.Value]any)
	}
	e.bindConstants(fn.Body)
	names := make(nameSet)
	for _, v := range fn.Source.Params {
		e.values[v] = e.claim(names, "v_", v.Name)
	}
	kind := "function "
	if e.browser != nil && e.browser.resume != "" && fn.Source == e.module.Functions[0] {
		kind = "function* "
	} else if e.browser != nil && e.browser.Async[fn.Source] {
		kind = "async function "
	}
	e.line(kind + e.routines[fn.Source] + "(" + strings.Join(e.args(fn.Source.Params), ", ") + ") {")
	e.depth++
	var locals []string
	for _, v := range fn.Locals {
		if _, ok := e.values[v]; ok {
			continue
		}
		name := e.claim(names, "v_", v.Name)
		e.values[v] = name
		locals = append(locals, name)
		if len(locals) == 8 {
			e.line("let " + strings.Join(locals, ", ") + ";")
			locals = locals[:0]
		}
	}
	if len(locals) > 0 {
		e.line("let " + strings.Join(locals, ", ") + ";")
	}
	e.inBody = true
	err := e.functionBody(fn)
	e.inBody = false
	if err != nil {
		return err
	}
	e.depth--
	e.line("}")
	e.line("")
	return nil
}

func (e *emitter) args(values []*ir.Value) []string {
	args := make([]string, len(values))
	for i, v := range values {
		args[i] = e.values[v]
	}
	return args
}

func (e *emitter) instruction(in *ir.Instr) error {
	if e.browser != nil && e.browser.Release {
		local := *in
		local.Pos = token.Position{}
		in = &local
	}
	args := e.args(in.Args)
	var rhs string
	var err error
	switch in.Op {
	case ir.OpConst, ir.OpGlobal:
		return nil // materialized at each use
	case ir.OpAlloc:
		rhs = e.cell(e.definition(in.Result.Type).Elem)
	case ir.OpLoad:
		rhs = args[0] + ".value"
	case ir.OpStore:
		if e.inline(in.Args[1].Type) {
			e.line("$assign($writable(" + args[0] + "), " + args[1] + ");")
		} else {
			e.line(args[0] + ".value = " + args[1] + ";")
		}
		return nil
	case ir.OpCall, ir.OpVirtualCall, ir.OpInterfaceCall, ir.OpClosure, ir.OpInvoke:
		rhs, err = e.callExpression(in, args)
	case ir.OpRetain, ir.OpRelease:
		if !e.managed(in.Args[0].Type) {
			return nil
		}
		rhs = "$" + in.Op.String() + "(" + args[0] + ")"
	default:
		rhs, err = e.expression(in, args)
	}
	if err != nil {
		return err
	}
	e.emitResult(in, rhs)
	return nil
}

func (e *emitter) emitResult(in *ir.Instr, rhs string) {
	if h := e.browser; h != nil && h.Standalone && h.Inline[in.Callee] != nil {
		e.rawLine(rhs + ";")
		return
	}
	if in.Result != nil {
		rhs = e.values[in.Result] + " = " + rhs
	}
	if e.browser != nil && in.Op == ir.OpCall && in.Callee.Builtin && in.Callee.Name == "browser.await" {
		// A pending promise owns no synchronous stack frame. Re-enter
		// the routine even if the promise rejected and unwinding resumes.
		e.line("$callDepth--;")
		e.line("try { " + rhs + "; } finally { $enter(" + quoted(e.routine) + "); }")
	} else {
		e.line(rhs + ";")
	}
}

// Only user routines count toward the DWScript recursion limit. A return,
// rethrow, or exception escaping an inner cleanup must all release the frame.
func (e *emitter) functionBody(fn *structure.Function) error {
	if fn.Source == e.module.Functions[0] {
		e.bindImports()
		return e.seq(fn.Body)
	}
	e.line("$enter(" + quoted(e.routine) + ");")
	if err := e.block("try", fn.Body); err != nil {
		return err
	}
	if e.browser != nil && e.browser.Standalone {
		e.line("finally { $leave(); }")
	} else {
		e.line("finally { $callDepth--; }")
	}
	return nil
}

func (e *emitter) callExpression(in *ir.Instr, args []string) (string, error) {
	// All arguments are already materialized in SSA order. Mark the call
	// site last, including builtins that may invoke user callbacks.
	if in.Op != ir.OpClosure && (e.browser == nil || !e.browser.Release) {
		e.line(fmt.Sprintf("$position(%d, %d);", in.Pos.Line, in.Pos.Column))
	}
	return e.hostCall(in, args)
}

func (e *emitter) hostCall(in *ir.Instr, args []string) (string, error) {
	switch in.Op {
	case ir.OpClosure:
		fn := e.routines[in.Callee]
		if len(args) == 0 {
			return fn, nil
		}
		return "$bind(" + fn + ", [" + strings.Join(args, ", ") + "])", nil
	case ir.OpInvoke:
		return checked("$callable", args[0], in.Pos) + "(" + strings.Join(args[1:], ", ") + ")", nil
	case ir.OpVirtualCall, ir.OpInterfaceCall:
		return e.methodCall(in, args), nil
	default:
		if in.Callee.Builtin {
			return e.builtin(in.Callee, args, in.Pos)
		}
		return e.routines[in.Callee] + "(" + strings.Join(args, ", ") + ")", nil
	}
}
