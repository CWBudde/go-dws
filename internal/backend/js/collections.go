package js

import (
	_ "embed"
	"fmt"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed collections.js
var collectionsJS string

func enumTable(t ir.Type) string { return "$enum" + strconv.FormatUint(uint64(t), 10) }

// Aliases share an ordinal. Name selects the first member in declaration
// order. Use numeric layout IDs for identifiers and quote all script text.
func (e *emitter) enumLayout(t ir.Type, members []ir.EnumMember) {
	pairs := make([]string, len(members))
	for i, m := range members {
		pairs[i] = fmt.Sprintf("[%dn, %s]", m.Ordinal, quoted(m.Name))
	}
	e.line("const " + enumTable(t) + " = $enumLayout([" + strings.Join(pairs, ", ") + "]);")
}

func (e *emitter) collectionCall(fn *ir.Function, args []string, pos token.Position) string {
	name := ident.Normalize(fn.Name)
	switch {
	case ident.HasPrefix(name, "set."):
		return e.setCall(fn, name, args, pos)
	case ident.HasPrefix(name, "map.") && len(args) > 0:
		return e.mapCall(fn, name, args)
	case ident.HasPrefix(name, "enum.") && len(args) > 0:
		return e.enumCall(fn, name, args, pos)
	case name == "string.characters" && signature(fn, fn.Return, ir.String):
		if d := e.definition(fn.Return); d.Kind == ir.ArrayType && d.Len < 0 && d.Elem == ir.String {
			return "Array.from(" + args[0] + ", value => ({value}))"
		}
	case name == "print" || name == "println":
		if fn.Return == ir.Void && e.printableParams(fn) {
			return printCall(args, name == "println")
		}
	}
	return ""
}

func (e *emitter) enumCall(fn *ir.Function, name string, args []string, pos token.Position) string {
	t := fn.Return
	if name == "enum.name" {
		t = fn.Params[0].Type
	}
	if e.definition(t).Kind != ir.EnumType {
		return ""
	}
	table := enumTable(t)
	switch name {
	case "enum.name":
		if signature(fn, ir.String, t) {
			return "(" + table + ".names.get(" + args[0] + ") ?? \"?\")"
		}
	case "enum.byname":
		if signature(fn, t, ir.String) {
			return "$enumByName(" + table + ", " + args[0] + ")"
		}
	case "enum.succ", "enum.pred", "enum.inc", "enum.dec":
		if signature(fn, t, t, ir.Int) {
			return checked("$enumStep", table+", "+quoted(name)+", "+strings.Join(args, ", "), pos)
		}
	}
	return ""
}

func (e *emitter) printableParams(fn *ir.Function) bool {
	for _, p := range fn.Params {
		if p.Type > ir.Variant && e.definition(p.Type).Kind != ir.EnumType {
			return false
		}
	}
	return true
}

func (e *emitter) mapCall(fn *ir.Function, name string, args []string) string {
	t := fn.Params[0].Type
	d := e.definition(t)
	if d.Kind != ir.MapType {
		return ""
	}
	x := args[0]
	switch name {
	case "map.keys":
		a := e.definition(fn.Return)
		if len(args) == 1 && a.Kind == ir.ArrayType && a.Len < 0 && a.Elem == d.Key {
			return "(" + x + "?.keys() ?? [])"
		}
	case "map.clear":
		if signature(fn, ir.Void, t) {
			return x + "?.clear()"
		}
	case "map.delete", "map.contains":
		if signature(fn, ir.Bool, t, d.Key) {
			method := "contains"
			if name == "map.delete" {
				method = "delete"
			}
			return "(" + x + "?." + method + "(" + args[1] + ") ?? false)"
		}
	}
	return ""
}

func (e *emitter) setCall(fn *ir.Function, name string, args []string, pos token.Position) string {
	t := fn.Return
	if e.definition(t).Kind != ir.SetType && len(args) > 0 {
		t = fn.Params[0].Type
	}
	d := e.definition(t)
	if d.Kind != ir.SetType {
		return ""
	}
	elem := d.Elem
	joined := strings.Join(args, ", ")
	switch name {
	case "set.empty", "set.fromint", "set.fromarray", "set.range":
		return e.setConstructor(fn, t, elem, name, joined)
	case "set.toint":
		if signature(fn, ir.Int, t) {
			return "$setMask(" + joined + ")"
		}
	case "set.tovariant":
		if signature(fn, ir.Variant, t) {
			return checked("$setWords", joined, pos)
		}
	case "set.items":
		a := e.definition(fn.Return)
		if len(args) == 1 && a.Kind == ir.ArrayType && a.Len < 0 && a.Elem == elem {
			return checked("$setItems", fmt.Sprintf("%s, %t", joined, elem == ir.Bool), pos)
		}
	default:
		return setOperation(fn, t, elem, name, joined)
	}
	return ""
}

func (e *emitter) setConstructor(fn *ir.Function, t, elem ir.Type, name, joined string) string {
	switch name {
	case "set.empty":
		if signature(fn, t) {
			return "$emptySet"
		}
	case "set.fromint":
		if signature(fn, t, ir.Int) {
			return "$setFromInt(" + joined + ")"
		}
	case "set.range":
		if signature(fn, t, elem, elem) {
			return "$setRange(" + joined + ")"
		}
	case "set.fromarray":
		if len(fn.Params) == 1 && fn.Return == t {
			a := e.definition(fn.Params[0].Type)
			if a.Kind == ir.ArrayType && a.Elem == elem {
				return "$setFromArray(" + joined + ")"
			}
		}
	}
	return ""
}

func setOperation(fn *ir.Function, t, elem ir.Type, name, joined string) string {
	switch name {
	case "set.include", "set.exclude":
		if signature(fn, t, t, elem) {
			return fmt.Sprintf("$setUpdate(%s, %t)", joined, name == "set.include")
		}
	case "set.contains":
		if signature(fn, ir.Bool, t, elem) {
			return "$setContains(" + joined + ")"
		}
	case "set.add", "set.sub", "set.mul":
		if signature(fn, t, t, t) {
			return fmt.Sprintf("$setCombine(%s, %q)", joined, name)
		}
	case "set.le", "set.ge":
		if signature(fn, ir.Bool, t, t) {
			return fmt.Sprintf("$setSubset(%s, %t)", joined, name == "set.ge")
		}
	}
	return ""
}
