package ir

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Dump returns a readable representation of a verified module. IDs follow
// declaration order, independent of debug names and allocation addresses.
// Block, region and value IDs restart at zero for each function.
func Dump(m *Module) string {
	d := dumper{globals: dumpIDs(m.Globals), functions: dumpIDs(m.Functions)}
	for i, def := range m.Types {
		d.printf("type t%d%s = ", i, dumpLabel(def.Name))
		d.typeDef(def)
		d.out.WriteByte('\n')
	}
	for _, impl := range m.Interfaces {
		if impl.Indirect {
			d.printf("indirect ")
		}
		d.printf("implements %s %s\n", dumpType(impl.Class), dumpType(impl.Interface))
	}
	for _, binding := range m.Dispatch {
		d.printf("dispatch %s f%d[%d] -> f%d\n", dumpType(binding.Class), d.functions[binding.Signature], binding.Slot, d.functions[binding.Target])
	}
	for i, g := range m.Globals {
		d.printf("global g%d%s: %s\n", i, dumpLabel(g.Name), dumpType(g.Type))
	}
	for _, f := range m.Functions {
		d.function(f)
	}
	return d.out.String()
}

type dumper struct {
	globals   map[*Global]int
	functions map[*Function]int
	blocks    map[*Block]int
	regions   map[*Region]int
	values    map[*Value]int
	out       strings.Builder
}

func dumpIDs[T any](items []*T) map[*T]int {
	ids := make(map[*T]int, len(items))
	for i, item := range items {
		ids[item] = i
	}
	return ids
}

func (d *dumper) printf(format string, args ...any) {
	fmt.Fprintf(&d.out, format, args...)
}

func dumpLabel(name string) string {
	if name == "" {
		return ""
	}
	return " " + strconv.Quote(name)
}

func dumpType(t Type) string {
	if t >= FirstUser {
		return "t" + strconv.FormatUint(uint64(t-FirstUser), 10)
	}
	return [...]string{
		Void: "void", Bool: "bool", Int: "int", Float: "float",
		String: "string", Variant: "variant", Exception: "exception",
	}[t]
}

func (d *dumper) typeDef(def TypeDef) {
	kinds := [...]string{
		AddressType: "address", ArrayType: "array", RecordType: "record",
		ClassType: "class", InterfaceType: "interface", EnumType: "enum", SetType: "set", MapType: "map",
		FunctionType: "function", ClassRefType: "classref",
	}
	d.out.WriteString(kinds[def.Kind])
	switch def.Kind {
	case FunctionType:
		d.out.WriteByte('(')
		for i, t := range def.Params {
			d.separator(i)
			d.out.WriteString(dumpType(t))
		}
		d.printf(") -> %s", dumpType(def.Return))
	case AddressType, SetType, ClassRefType:
		d.printf(" %s", dumpType(def.Elem))
	case MapType:
		d.printf("[%s] %s", dumpType(def.Key), dumpType(def.Elem))
	case EnumType:
		if len(def.Members) == 0 {
			return
		}
		d.out.WriteString(" {")
		for i, member := range def.Members {
			d.separator(i)
			d.printf("%q = %d", member.Name, member.Ordinal)
		}
		d.out.WriteByte('}')
	case ArrayType:
		if def.Len == -1 {
			d.printf("[] %s", dumpType(def.Elem))
		} else {
			d.printf("[low=%d, len=%d] %s", def.Low, def.Len, dumpType(def.Elem))
		}
	case ClassType, RecordType:
		if def.Parent != Invalid {
			d.printf(" extends %s", dumpType(def.Parent))
		}
		if def.Destructor != nil {
			d.printf(" destructor f%d", d.functions[def.Destructor])
		}
		d.out.WriteString(" {")
		for i, field := range def.Fields {
			d.separator(i)
			d.printf("%q: %s", field.Name, dumpType(field.Type))
		}
		d.out.WriteByte('}')
	}
}

func (d *dumper) separator(i int) {
	if i > 0 {
		d.out.WriteString(", ")
	}
}

func (d *dumper) function(f *Function) {
	d.blocks = dumpIDs(f.Blocks)
	d.regions = dumpIDs(f.Regions)
	// Index all definitions before printing any uses, including loop inputs.
	d.values = dumpIDs(f.Params)
	for _, b := range f.Blocks {
		for _, phi := range b.Phis {
			d.values[phi.Result] = len(d.values)
		}
		for _, in := range b.Instrs {
			if in.Result != nil {
				d.values[in.Result] = len(d.values)
			}
		}
	}

	kind := "func"
	if f.Builtin {
		kind = "builtin"
	} else if f.Abstract {
		kind = "abstract"
	}
	d.printf("%s f%d%s(", kind, d.functions[f], dumpLabel(f.Name))
	for i, param := range f.Params {
		d.separator(i)
		d.definition(param)
	}
	d.printf(") -> %s", dumpType(f.Return))
	if f.Builtin || f.Abstract {
		d.out.WriteByte('\n')
		return
	}
	d.out.WriteString(" {\n")
	for i, r := range f.Regions {
		name := [...]string{Catch: "catch", Finally: "finally"}[r.Kind]
		d.printf("  region r%d %s handler b%d", i, name, d.blocks[r.Handler])
		if r.Parent != nil {
			d.printf(" parent r%d", d.regions[r.Parent])
		}
		d.out.WriteByte('\n')
	}
	for _, b := range f.Blocks {
		d.block(b)
	}
	d.out.WriteString("}\n")
}

func (d *dumper) definition(v *Value) {
	d.printf("%%%d%s: %s", d.values[v], dumpLabel(v.Name), dumpType(v.Type))
}

func (d *dumper) block(b *Block) {
	d.printf("  b%d%s", d.blocks[b], dumpLabel(b.Name))
	if b.Region != nil {
		d.printf(" in r%d", d.regions[b.Region])
	}
	d.out.WriteString(":\n")
	for _, phi := range b.Phis {
		d.out.WriteString("    ")
		d.definition(phi.Result)
		d.out.WriteString(" = phi ")
		for i, input := range phi.Inputs {
			d.separator(i)
			d.printf("[b%d: %%%d]", d.blocks[input.From], d.values[input.Value])
		}
		d.out.WriteByte('\n')
	}
	for _, in := range b.Instrs {
		d.instruction(in)
	}
	d.terminator(b.Term)
}

func (d *dumper) instruction(in *Instr) {
	d.out.WriteString("    ")
	if in.Result != nil {
		d.definition(in.Result)
		d.out.WriteString(" = ")
	}
	d.out.WriteString(in.Op.String())
	switch in.Op {
	case OpConst:
		d.literal(in.Literal)
	case OpGlobal:
		d.printf(" g%d", d.globals[in.Global])
	case OpField:
		d.printf("[%d] ", in.Index)
	case OpCall, OpVirtualCall, OpInterfaceCall, OpClosure:
		d.printf(" f%d", d.functions[in.Callee])
		if in.Op == OpVirtualCall || in.Op == OpInterfaceCall {
			d.printf("[%d]", in.Index)
		}
		d.out.WriteByte('(')
	default:
		if len(in.Args) > 0 {
			d.out.WriteByte(' ')
		}
	}
	for i, v := range in.Args {
		d.separator(i)
		d.printf("%%%d", d.values[v])
	}
	if in.Callee != nil {
		d.out.WriteByte(')')
	}
	d.out.WriteByte('\n')
}

func (d *dumper) literal(lit any) {
	switch v := lit.(type) {
	case nil:
		d.out.WriteString(" nil")
	case string:
		d.printf(" %q", v)
	case float64:
		if math.IsNaN(v) {
			d.printf(" NaN(0x%016x)", math.Float64bits(v))
		} else {
			d.printf(" %g", v)
		}
	default:
		d.printf(" %v", v)
	}
}

func (d *dumper) terminator(t *Term) {
	names := [...]string{Jump: "jump", Branch: "branch", Return: "return", Throw: "throw"}
	d.printf("    %s", names[t.Kind])
	if t.Value != nil {
		d.printf(" %%%d", d.values[t.Value])
	}
	for _, target := range t.Targets {
		if t.Kind == Branch {
			d.out.WriteByte(',')
		}
		d.printf(" b%d", d.blocks[target])
	}
	d.out.WriteByte('\n')
}
