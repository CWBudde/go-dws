package js

import (
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (e *emitter) stringCall(fn *ir.Function, args []string, pos token.Position) string {
	if len(args) < 2 {
		return ""
	}
	name := ident.Normalize(fn.Name)
	joined := strings.Join(args, ", ")
	switch name {
	case "format.values":
		if fn.Return == ir.String && fn.Params[0].Type == ir.String {
			return e.formatValues(fn, args)
		}
	case "string.index":
		if signature(fn, ir.String, ir.String, ir.Int) {
			return checked("$stringIndex", joined, pos)
		}
	case "string.set":
		if signature(fn, ir.String, ir.String, ir.Int, ir.String) {
			return checked("$stringSet", joined, pos)
		}
	case "trystrtoint", "trystrtofloat":
		return e.tryParse(fn, name, joined)
	case "strsplit", "strjoin":
		return e.splitJoin(fn, name, args)
	case "strreplacemacros", "format":
		return e.formatCall(fn, name, joined)
	}
	return ""
}

func (e *emitter) formatValues(fn *ir.Function, args []string) string {
	cells := make([]string, len(args)-1)
	for i, param := range fn.Params[1:] {
		x := args[i+1]
		if param.Type > ir.Variant {
			switch e.definition(param.Type).Kind {
			case ir.ArrayType:
				x = "$strArrayArgument(" + x + ")"
			case ir.EnumType, ir.ClassType, ir.InterfaceType:
			default:
				return ""
			}
		}
		cells[i] = "{ value: " + x + " }"
	}
	return "$strFormat(" + args[0] + ", [" + strings.Join(cells, ", ") + "])"
}

func (e *emitter) tryParse(fn *ir.Function, name, joined string) string {
	t := fn.Params[len(fn.Params)-1].Type
	d := e.definition(t)
	if d.Kind != ir.AddressType {
		return ""
	}
	switch name {
	case "trystrtoint":
		if d.Elem == ir.Int && (signature(fn, ir.Bool, ir.String, t) || signature(fn, ir.Bool, ir.String, ir.Int, t)) {
			return "$strTryInt(" + joined + ")"
		}
	case "trystrtofloat":
		if d.Elem == ir.Float && signature(fn, ir.Bool, ir.String, t) {
			return "$strTryFloat(" + joined + ")"
		}
	}
	return ""
}

func (e *emitter) formatCall(fn *ir.Function, name, joined string) string {
	t := fn.Params[1].Type
	d := e.definition(t)
	if d.Kind != ir.ArrayType {
		return ""
	}
	switch name {
	case "format":
		if d.Elem <= ir.Variant && signature(fn, ir.String, ir.String, t) {
			return "$strFormat(" + joined + ")"
		}
	case "strreplacemacros":
		if d.Elem == ir.String && (signature(fn, ir.String, ir.String, t) || signature(fn, ir.String, ir.String, t, ir.String) || signature(fn, ir.String, ir.String, t, ir.String, ir.String)) {
			return "$strReplaceMacros(" + joined + ")"
		}
	}
	return ""
}

func (e *emitter) splitJoin(fn *ir.Function, name string, args []string) string {
	switch name {
	case "strsplit":
		d := e.definition(fn.Return)
		if d.Kind == ir.ArrayType && d.Len < 0 && d.Elem == ir.String && signature(fn, fn.Return, ir.String, ir.String) {
			return args[0] + ".split(" + args[1] + ").map(value => ({ value }))"
		}
	case "strjoin":
		t := fn.Params[0].Type
		d := e.definition(t)
		if d.Kind == ir.ArrayType && d.Elem == ir.String && signature(fn, ir.String, t, ir.String) {
			return "(" + args[0] + " ?? []).map(cell => cell.value).join(" + args[1] + ")"
		}
	}
	return ""
}
