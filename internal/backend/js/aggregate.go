package js

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
)

func (e *emitter) definition(t ir.Type) ir.TypeDef {
	if t < ir.FirstUser {
		return ir.TypeDef{}
	}
	return e.module.Types[t-ir.FirstUser]
}

func (e *emitter) inline(t ir.Type) bool {
	d := e.definition(t)
	return d.Kind == ir.RecordType || (d.Kind == ir.ArrayType && d.Len >= 0)
}

// Retain the canonical record name on live layout constructors in a linked
// artifact. The numeric prefix still distinguishes same-named declarations.
func (e *emitter) constructor(t ir.Type) string {
	name := "$make" + strconv.FormatUint(uint64(t), 10)
	if d := e.definition(t); e.live != nil && d.Kind == ir.RecordType && d.Name != "" {
		return identifier(name+"_", d.Name)
	}
	return name
}

// Use one constructor per by-value layout. References to other layouts are
// calls, so nested arrays and repeated field types don't expand the source.
func (e *emitter) layouts() {
	for i, d := range e.module.Types {
		t := ir.FirstUser + ir.Type(i)
		if !e.keepsType(t) {
			continue
		}
		if d.Kind == ir.EnumType {
			e.enumLayout(t, d.Members)
		}
		if !e.inline(t) {
			continue
		}
		var cells string
		if d.Kind == ir.ArrayType {
			cells = fmt.Sprintf("$resize([], %dn, () => %s, 0, 0)", d.Len, e.initial(d.Elem))
		} else {
			fields := make([]string, len(d.Fields))
			for j, field := range d.Fields {
				fields[j] = e.cell(field.Type)
			}
			cells = "[" + strings.Join(fields, ", ") + "]"
		}
		e.line("function " + e.constructor(t) + "() { return $inline(" + cells + "); }")
	}
}

func (e *emitter) expression(in *ir.Instr, args []string) (string, error) {
	switch in.Op {
	case ir.OpNew, ir.OpArray, ir.OpClassRef:
		return e.construct(in, args), nil
	case ir.OpField:
		switch e.definition(in.Args[0].Type).Kind {
		case ir.ClassType:
			return e.classField(in, args[0]), nil
		case ir.AddressType:
			return fmt.Sprintf("$slot(%s, true, %d)", args[0], in.Index), nil
		}
		return fmt.Sprintf("$slot(%s, false, %d)", args[0], in.Index), nil
	case ir.OpIndex:
		return e.index(in, args), nil
	case ir.OpLen:
		if in.Args[0].Type != ir.String {
			return "BigInt(" + args[0] + "?.length ?? 0)", nil
		}
	case ir.OpEq, ir.OpNe, ir.OpLt, ir.OpLe, ir.OpGt, ir.OpGe:
		switch e.definition(in.Args[0].Type).Kind {
		case ir.ArrayType, ir.EnumType, ir.MapType, ir.ClassType, ir.InterfaceType, ir.ClassRefType:
			return args[0] + " " + binaryOps[in.Op] + " " + args[1], nil
		case ir.FunctionType:
			return fmt.Sprintf("$sameFunction(%s, %s) %s true", args[0], args[1], binaryOps[in.Op]), nil
		case ir.SetType:
			return fmt.Sprintf("$setEqual(%s, %s) %s true", args[0], args[1], binaryOps[in.Op]), nil
		}
	case ir.OpConvert:
		return e.convert(in, args)
	}
	return expression(in, args)
}

func (e *emitter) convert(in *ir.Instr, args []string) (string, error) {
	if e.ordinalConversion(in.Args[0].Type, in.Result.Type) {
		return args[0], nil
	}
	if e.definition(in.Result.Type).Kind == ir.ClassRefType {
		d := e.definition(in.Result.Type)
		label := d.Name
		if label == "" {
			label = e.definition(d.Elem).Name
		}
		return checked("$classCast", fmt.Sprintf("%s, %d, %s", args[0], d.Elem, quoted(label)), in.Pos), nil
	}
	if e.definition(in.Args[0].Type).Kind == ir.ClassRefType && in.Result.Type == ir.Variant {
		return args[0], nil
	}
	if value := e.objectCast(in, args[0]); value != "" {
		return value, nil
	}
	return expression(in, args)
}

func (e *emitter) ordinalConversion(from, to ir.Type) bool {
	if e.definition(from).Kind == ir.EnumType {
		return to == ir.Int || to == ir.Variant
	}
	return from == ir.Int && e.definition(to).Kind == ir.EnumType
}

func (e *emitter) index(in *ir.Instr, args []string) string {
	d := e.definition(in.Args[0].Type)
	indirect := d.Kind == ir.AddressType
	if indirect {
		d = e.definition(d.Elem)
	}
	if d.Kind == ir.MapType {
		return checked("$mapSlot", fmt.Sprintf("%s, %s, () => %s", args[0], args[1], e.initial(d.Elem)), in.Pos)
	}
	return checked("$index", fmt.Sprintf("%s, %t, %s, %dn", args[0], indirect, args[1], d.Low), in.Pos)
}

func (e *emitter) construct(in *ir.Instr, args []string) string {
	d := e.definition(in.Result.Type)
	switch d.Kind {
	case ir.ClassRefType:
		if len(args) == 0 || e.browser != nil && e.browser.Classes[d.Elem] != nil {
			return fmt.Sprintf("$classes.get(%d).ref", d.Elem)
		}
		return checked("$classOf", args[0]+", "+quoted(e.routine), in.Pos)
	case ir.ClassType:
		if e.browser != nil && e.browser.Classes[in.Result.Type] != nil {
			return "new (" + pageClass(in.Result.Type) + ")()"
		}
		if len(args) == 0 {
			return fmt.Sprintf("new $Object(%d)", in.Result.Type)
		}
		return "new $Object(" + checked("$classID", args[0], in.Pos) + ")"
	}
	if len(args) == 0 {
		return e.initial(in.Result.Type)
	}
	return checked("$resize", "[], "+args[0]+", () => "+e.initial(d.Elem), in.Pos)
}
