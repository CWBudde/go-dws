// Package js emits standalone Node.js programs from verified DWScript SSA.
package js

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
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
	if len(tree.Functions) == 0 || tree.Functions[0].Source.Builtin || tree.Functions[0].Source.Return != ir.Void || len(tree.Functions[0].Source.Params) != 0 {
		return nil, errors.New("JavaScript requires a parameterless procedure as entry")
	}
	for _, d := range m.Types {
		if d.Kind != ir.AddressType {
			return nil, fmt.Errorf("%w: non-scalar type %q", backend.ErrUnsupported, d.Name)
		}
	}
	e := emitter{module: m, globals: make(map[*ir.Global]string), routines: make(map[*ir.Function]string)}
	if err = e.script(tree); err != nil {
		return nil, err
	}
	return []byte(e.out.String()), nil
}

type emitter struct {
	module   *ir.Module
	globals  map[*ir.Global]string
	routines map[*ir.Function]string
	values   map[*ir.Value]string
	out      strings.Builder
	depth    int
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
	e.line("  constructor(message, line = 0, column = 0) {")
	e.line("    super(message);")
	e.line("    this.line = line;")
	e.line("    this.column = column;")
	e.line("  }")
	e.line("}")
	e.line("function $write(s) { process.stdout.write(s); }")
	for line := range strings.Lines(runtimeJS) {
		e.line(strings.TrimSuffix(line, "\n"))
	}
	e.line("")
	names := make(nameSet)
	for _, g := range tree.Source.Globals {
		name := names.claim("g_", g.Name)
		e.globals[g] = name
		e.line("const " + name + " = " + cell(g.Type) + ";")
	}
	// Declare names before emitting any bodies so mutual and recursive calls
	// resolve by declaration identity, even with repeated source names.
	for i, fn := range tree.Functions {
		f := fn.Source
		switch {
		case i == 0:
			e.routines[f] = "$program"
		case f.Builtin:
			if _, err := builtin(f, make([]string, len(f.Params)), token.Position{}); err != nil {
				return err
			}
		default:
			e.routines[f] = names.claim("fn_", f.Name)
		}
	}
	for _, fn := range tree.Functions {
		if !fn.Source.Builtin {
			if err := e.function(fn); err != nil {
				return fmt.Errorf("function %q: %w", fn.Source.Name, err)
			}
		}
	}
	e.line("try {")
	e.line("  $program();")
	e.line("} catch (e) {")
	e.line("  if (!(e instanceof $ScriptError)) throw e;")
	e.line("  const error = { message: e.message, line: e.line, column: e.column };")
	e.line("  process.stderr.write(JSON.stringify(error) + \"\\n\");")
	e.line("  process.exitCode = 1;")
	e.line("}")
	e.depth--
	e.line("})();")
	return nil
}

func (e *emitter) function(fn *structure.Function) error {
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
	if err := e.seq(fn.Body); err != nil {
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
		rhs = cell(e.module.Types[in.Result.Type-ir.FirstUser].Elem)
	case ir.OpLoad:
		rhs = args[0] + ".value"
	case ir.OpStore:
		e.line(args[0] + ".value = " + args[1] + ";")
		return nil
	case ir.OpCall:
		if in.Callee.Builtin {
			rhs, err = builtin(in.Callee, args, in.Pos)
		} else {
			rhs = e.routines[in.Callee] + "(" + strings.Join(args, ", ") + ")"
		}
	case ir.OpRetain, ir.OpRelease:
		// No observable destructors exist for the supported scalar payloads.
		return nil
	default:
		rhs, err = expression(in, args)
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
