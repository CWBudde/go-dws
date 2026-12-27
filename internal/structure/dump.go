package structure

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
)

// Dump renders a module returned by Build. Declaration IDs match ir.Dump,
// with any scratch locals numbered after the source values. Each copy is
// printed at its execution point, in order.
func Dump(m *Module) string {
	d := dumper{
		globals:   dumpIDs(m.Source.Globals),
		functions: dumpIDs(m.Source.Functions),
	}
	d.out.WriteString(ir.Dump(&ir.Module{Types: m.Source.Types, Globals: m.Source.Globals}))
	for _, f := range m.Functions {
		d.function(f)
	}
	return d.out.String()
}

type dumper struct {
	globals   map[*ir.Global]int
	functions map[*ir.Function]int
	values    map[*ir.Value]int
	out       strings.Builder
}

func (d *dumper) printf(format string, args ...any) {
	fmt.Fprintf(&d.out, format, args...)
}

func dumpIDs[T any](items []*T) map[*T]int {
	ids := make(map[*T]int, len(items))
	for i, item := range items {
		ids[item] = i
	}
	return ids
}

func dumpType(t ir.Type) string {
	if t >= ir.FirstUser {
		return fmt.Sprintf("t%d", t-ir.FirstUser)
	}
	return [...]string{
		ir.Void: "void", ir.Bool: "bool", ir.Int: "int", ir.Float: "float",
		ir.String: "string", ir.Variant: "variant", ir.Exception: "exception",
	}[t]
}

func (d *dumper) function(f *Function) {
	src := f.Source
	d.values = dumpIDs(src.Params)
	for i, local := range f.Locals {
		d.values[local] = len(src.Params) + i
	}
	kind := "func"
	if src.Builtin {
		kind = "builtin"
	} else if src.Abstract {
		kind = "abstract"
	}
	d.printf("%s f%d %q(%s) -> %s", kind, d.functions[src], src.Name, d.defs(src.Params), dumpType(src.Return))
	if src.Builtin || src.Abstract {
		d.out.WriteByte('\n')
		return
	}
	d.out.WriteString(" {\n")
	for locals := range slices.Chunk(f.Locals, 6) {
		d.printf("  locals %s\n", d.defs(locals))
	}
	d.seq(f.Body, "  ")
	d.out.WriteString("}\n")
}

func (d *dumper) defs(values []*ir.Value) string {
	defs := make([]string, len(values))
	for i, v := range values {
		name := ""
		if v.Name != "" {
			name = " " + strconv.Quote(v.Name)
		}
		defs[i] = fmt.Sprintf("%%%d%s: %s", d.values[v], name, dumpType(v.Type))
	}
	return strings.Join(defs, ", ")
}

func (d *dumper) seq(seq Seq, indent string) {
	for _, stmt := range seq {
		d.out.WriteString(indent)
		d.statement(stmt, indent)
		d.out.WriteByte('\n')
	}
}

func (d *dumper) statement(stmt Stmt, indent string) {
	switch s := stmt.(type) {
	case *Exec:
		d.instruction(s.Instr)
	case *Copy:
		d.printf("%%%d = copy %%%d", d.values[s.Dst], d.values[s.Src])
	case *If:
		d.conditional(s, indent)
	case *Scope:
		d.printf("scope L%d ", s.Label)
		d.block(s.Body, indent)
	case *Loop:
		d.printf("loop L%d ", s.Label)
		d.block(s.Body, indent)
	case *Break:
		d.printf("break L%d", s.Label)
	case *Continue:
		d.printf("continue L%d", s.Label)
	case *Return:
		d.out.WriteString("return")
		if s.Value != nil {
			d.printf(" %%%d", d.values[s.Value])
		}
	case *Throw:
		d.printf("throw %%%d", d.values[s.Value])
	case *Try:
		d.out.WriteString("try ")
		d.block(s.Body, indent)
		kind := [...]string{ir.Catch: "catch", ir.Finally: "unwind finally"}[s.Kind]
		d.printf(" %s %%%d ", kind, d.values[s.Exception])
		d.block(s.Handler, indent)
	case *Dispatch:
		d.dispatch(s, indent)
	case *Next:
		d.printf("next %d", s.Case)
	}
}

func (d *dumper) conditional(s *If, indent string) {
	d.printf("if %%%d ", d.values[s.Cond])
	d.block(s.Then, indent)
	if len(s.Else) > 0 {
		d.out.WriteString(" else ")
		d.block(s.Else, indent)
	}
}

func (d *dumper) block(body Seq, indent string) {
	d.out.WriteString("{\n")
	d.seq(body, indent+"  ")
	d.out.WriteString(indent + "}")
}

func (d *dumper) dispatch(s *Dispatch, indent string) {
	d.out.WriteString("dispatch {\n")
	for i, body := range s.Cases {
		d.printf("%s  case %d:\n", indent, i)
		d.seq(body, indent+"    ")
	}
	d.out.WriteString(indent + "}")
}

func (d *dumper) instruction(in *ir.Instr) {
	if in.Result != nil {
		d.printf("%%%d = ", d.values[in.Result])
	}
	d.out.WriteString(in.Op.String())
	args := make([]string, len(in.Args))
	for i, arg := range in.Args {
		args[i] = fmt.Sprintf("%%%d", d.values[arg])
	}
	switch in.Op {
	case ir.OpConst:
		if in.Literal == nil {
			d.out.WriteString(" nil")
		} else if f, ok := in.Literal.(float64); ok && math.IsNaN(f) {
			d.printf(" NaN(0x%016x)", math.Float64bits(f))
		} else {
			d.printf(" %#v", in.Literal)
		}
	case ir.OpGlobal:
		d.printf(" g%d", d.globals[in.Global])
	case ir.OpField:
		d.printf("[%d] %s", in.Index, args[0])
	case ir.OpCall, ir.OpVirtualCall, ir.OpInterfaceCall:
		d.printf(" f%d", d.functions[in.Callee])
		if in.Op != ir.OpCall {
			d.printf("[%d]", in.Index)
		}
		d.printf("(%s)", strings.Join(args, ", "))
	default:
		if len(args) > 0 {
			d.out.WriteByte(' ')
			d.out.WriteString(strings.Join(args, ", "))
		}
	}
}
