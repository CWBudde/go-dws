// Package js emits standalone Node.js programs from verified DWScript SSA.
package js

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js/datelib"
	"github.com/cwbudde/go-dws/internal/backend/js/mathlib"
	"github.com/cwbudde/go-dws/internal/backend/js/stringlib"
	"github.com/cwbudde/go-dws/internal/backend/js/variantlib"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Emit structures a module and emits a script that invokes its parameterless
// entry procedure once. The result is valid in both CommonJS and ES modules.
// Invalid input and unsupported operations return no partial script.
func Emit(m *ir.Module) ([]byte, error) {
	tree, err := structure.Build(m)
	if err != nil {
		return nil, fmt.Errorf("invalid IR: %w", err)
	}
	if len(tree.Functions) == 0 || tree.Functions[0].Source.Builtin || tree.Functions[0].Source.Abstract || tree.Functions[0].Source.Return != ir.Void || len(tree.Functions[0].Source.Params) != 0 {
		return nil, errors.New("JavaScript requires a parameterless procedure as entry")
	}
	for _, d := range m.Types {
		// A static array must fit a JS Array even during global initialization.
		if d.Kind == ir.ArrayType && d.Len > math.MaxUint32 {
			return nil, fmt.Errorf("%w: static array length %d", backend.ErrUnsupported, d.Len)
		}
		switch d.Kind {
		case ir.AddressType, ir.RecordType, ir.ArrayType, ir.MapType, ir.SetType, ir.EnumType, ir.ClassType, ir.InterfaceType, ir.FunctionType, ir.ClassRefType:
		default:
			return nil, fmt.Errorf("%w: unsupported type %q", backend.ErrUnsupported, d.Name)
		}
	}
	e := emitter{module: m, globals: make(map[*ir.Global]string), routines: make(map[*ir.Function]string)}
	if err = e.script(tree); err != nil {
		return nil, err
	}
	return []byte(e.out.String()), nil
}

type emitter struct {
	module      *ir.Module
	globals     map[*ir.Global]string
	routines    map[*ir.Function]string
	functionIDs map[*ir.Function]int
	values      map[*ir.Value]string
	routine     string
	out         strings.Builder
	depth       int
}

func (e *emitter) line(s string) {
	if s != "" {
		e.out.WriteString(strings.Repeat("  ", e.depth))
		e.out.WriteString(s)
	}
	e.out.WriteByte('\n')
}

func (e *emitter) script(tree *structure.Module) error {
	e.line("(() => {")
	e.depth++
	e.line("\"use strict\";")
	e.line("class $ScriptError extends Error {")
	e.line("  constructor(message, line = 0, column = 0, className) {")
	e.line("    super(message);")
	e.line("    this.line = line;")
	e.line("    this.column = column;")
	e.line("    this.className = className;")
	e.line("    this.trace = $trace(line, column);")
	e.line("  }")
	e.line("}")
	e.line("function $write(s) { process.stdout.write(s); }")
	for _, source := range []string{runtimeJS, collectionsJS, objectJS, mathlib.Runtime(), stringlib.Runtime(), datelib.Runtime(), variantlib.Runtime()} {
		for line := range strings.Lines(source) {
			e.line(strings.TrimSuffix(line, "\n"))
		}
	}
	e.layouts()
	e.line("")
	names := make(nameSet)
	for _, g := range tree.Source.Globals {
		name := names.claim("g_", g.Name)
		e.globals[g] = name
		e.line("const " + name + " = " + e.cell(g.Type) + ";")
	}
	if err := e.declare(tree, names); err != nil {
		return err
	}
	if err := e.classes(); err != nil {
		return err
	}
	for _, fn := range tree.Functions {
		if !fn.Source.Builtin && !fn.Source.Abstract {
			if err := e.function(fn); err != nil {
				return fmt.Errorf("function %q: %w", fn.Source.Name, err)
			}
		}
	}
	e.line("try {")
	e.line("  $program();")
	e.line("} catch (e) {")
	e.line("  if (!(e instanceof $ScriptError)) throw e;")
	e.line("  const error = { message: e.routine ? $message(e) : e.message, line: e.line, column: e.column };")
	e.line("  process.stderr.write(JSON.stringify(error) + \"\\n\");")
	e.line("  process.exitCode = 1;")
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
		switch {
		case i == 0:
			e.routines[f] = "$program"
		case f.Abstract:
			continue
		case f.Builtin:
			if _, err := e.builtin(f, make([]string, len(f.Params)), token.Position{}); err != nil {
				return err
			}
		default:
			e.routines[f] = names.claim("fn_", f.Name)
		}
	}
	return nil
}

func (e *emitter) function(fn *structure.Function) error {
	e.routine = ""
	if fn.Source != e.module.Functions[0] {
		e.routine = fn.Source.Name
	}
	e.values = make(map[*ir.Value]string, len(fn.Locals)+len(fn.Source.Params))
	e.bindConstants(fn.Body)
	names := make(nameSet)
	for _, v := range fn.Source.Params {
		e.values[v] = names.claim("v_", v.Name)
	}
	e.line("function " + e.routines[fn.Source] + "(" + strings.Join(e.args(fn.Source.Params), ", ") + ") {")
	e.depth++
	var locals []string
	for _, v := range fn.Locals {
		if _, ok := e.values[v]; ok {
			continue
		}
		name := names.claim("v_", v.Name)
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
	if err := e.functionBody(fn); err != nil {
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
	if in.Result != nil {
		rhs = e.values[in.Result] + " = " + rhs
	}
	e.line(rhs + ";")
	return nil
}

// Only user routines count toward the DWScript recursion limit. A return,
// rethrow, or exception escaping an inner cleanup must all release the frame.
func (e *emitter) functionBody(fn *structure.Function) error {
	if fn.Source == e.module.Functions[0] {
		return e.seq(fn.Body)
	}
	e.line("$enter(" + quoted(e.routine) + ");")
	if err := e.block("try", fn.Body); err != nil {
		return err
	}
	e.line("finally { $callDepth--; }")
	return nil
}

func (e *emitter) callExpression(in *ir.Instr, args []string) (string, error) {
	// All arguments are already materialized in SSA order. Mark the call
	// site last, including builtins that may invoke user callbacks.
	if in.Op != ir.OpClosure {
		e.line(fmt.Sprintf("$position(%d, %d);", in.Pos.Line, in.Pos.Column))
	}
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
