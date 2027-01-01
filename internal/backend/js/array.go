package js

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The emitter has the module's type table for builtins whose signatures depend
// on the element type of an array or address.
func (e *emitter) builtin(fn *ir.Function, args []string, pos token.Position) (string, error) {
	if e.browser != nil {
		if expr := e.browserCall(fn, args); expr != "" {
			return expr, nil
		}
	}
	if e.options.InlineMagics {
		if expr := inlineMagic(fn, args, pos); expr != "" {
			return expr, nil
		}
	}
	if expr := e.arrayConversion(fn, args, pos); expr != "" {
		return expr, nil
	}
	if len(args) != 0 && e.definition(fn.Params[0].Type).Kind == ir.ArrayType {
		if expr := e.arrayCall(fn, args, pos); expr != "" {
			return expr, nil
		}
	}
	if expr := e.managedAssignment(fn, args); expr != "" {
		return expr, nil
	}
	if expr := e.objectCall(fn, args, pos); expr != "" {
		return expr, nil
	}
	if expr := e.collectionCall(fn, args, pos); expr != "" {
		return expr, nil
	}
	if expr := e.stringCall(fn, args, pos); expr != "" {
		return expr, nil
	}
	return builtin(fn, args, pos)
}

func (e *emitter) arrayCall(fn *ir.Function, args []string, pos token.Position) string {
	t := fn.Params[0].Type
	d := e.definition(t)
	name := ident.Normalize(fn.Name)
	switch name {
	case "array.copy":
		if e.copySignature(fn, t, d.Elem) {
			return checked("$arrayCopy", args[0]+", "+optional(args, 1, "undefined")+", "+optional(args, 2, "undefined"), pos)
		}
	case "array.indexof":
		if signature(fn, ir.Int, t, d.Elem) || signature(fn, ir.Int, t, d.Elem, ir.Int) {
			return fmt.Sprintf("$arrayIndexOf(%s, %s, %dn, %t, %s)", args[0], args[1], d.Low, d.Elem == ir.Variant, optional(args, 2, "undefined"))
		}
	case "array.peek":
		if signature(fn, d.Elem, t) {
			return checked("$arrayPeek", args[0], pos)
		}
	case "array.contains":
		if signature(fn, ir.Bool, t, d.Elem) {
			return fmt.Sprintf("$arrayIndexOf(%s, %s, 0n, %t) >= 0n", args[0], args[1], d.Elem == ir.Variant)
		}
	case "array.concat":
		return e.arrayConcat(fn, args)
	case "array.reverse", "array.sort", "array.move", "array.swap":
		return e.orderCall(fn, args, pos, t, d.Elem)
	}
	if d.Len < 0 {
		return e.dynamicCall(fn, args, pos)
	}
	return ""
}

func optional(args []string, index int, fallback string) string {
	if index < len(args) {
		return args[index]
	}
	return fallback
}

func (e *emitter) dynamicCall(fn *ir.Function, args []string, pos token.Position) string {
	t := fn.Params[0].Type
	elem := e.definition(t).Elem
	switch ident.Normalize(fn.Name) {
	case "array.add":
		if len(args) > 1 && (fn.Return == ir.Void || fn.Return == ir.Int) {
			groups := e.groups(fn.Params[1:], elem, args[1:])
			if groups != "" {
				return "$arrayAdd(" + args[0] + ", " + groups + ")"
			}
		}
	case "array.insert":
		convertFloat := elem == ir.Float && signature(fn, ir.Void, t, ir.Int, ir.Variant)
		if convertFloat || signature(fn, ir.Void, t, ir.Int, elem) {
			return checked("$arrayInsert", fmt.Sprintf("%s, %t", strings.Join(args, ", "), convertFloat), pos)
		}
	case "array.delete":
		if signature(fn, ir.Void, t, ir.Int) || signature(fn, ir.Void, t, ir.Int, ir.Int) {
			return checked("$arrayDelete", args[0]+", "+args[1]+", "+optional(args, 2, "1n"), pos)
		}
	case "array.setlength":
		if signature(fn, ir.Void, t, ir.Int) {
			return checked("$resize", strings.Join(args, ", ")+", () => "+e.initial(elem), pos)
		}
	}
	return dynamicMethod(fn, args, pos, t, elem)
}

func dynamicMethod(fn *ir.Function, args []string, pos token.Position, t, elem ir.Type) string {
	switch ident.Normalize(fn.Name) {
	case "array.clear":
		if signature(fn, ir.Void, t) {
			return "$truncate(" + args[0] + ", 0)"
		}
	case "array.pack":
		if elem == ir.String && signature(fn, t, t) {
			return "$arrayPack(" + args[0] + ")"
		}
	case "array.remove":
		if signature(fn, ir.Int, t, elem) || signature(fn, ir.Int, t, elem, ir.Int) {
			return fmt.Sprintf("$arrayRemove(%s, %s, %t, %s)", args[0], args[1], elem == ir.Variant, optional(args, 2, "undefined"))
		}
	case "array.pop":
		if signature(fn, elem, t) {
			return checked("$arrayPop", args[0], pos)
		}
	default:
		if elem == ir.Float {
			return floatArrayCall(fn, args, t)
		}
	}
	return ""
}

func (e *emitter) orderCall(fn *ir.Function, args []string, pos token.Position, t, elem ir.Type) string {
	switch ident.Normalize(fn.Name) {
	case "array.reverse":
		if signature(fn, ir.Void, t) || signature(fn, t, t) {
			return args[0] + ".reverse()"
		}
	case "array.sort":
		return e.sortCall(fn, args, pos, t, elem)
	case "array.move":
		if signature(fn, ir.Void, t, ir.Int, ir.Int) {
			return checked("$arrayMove", strings.Join(args, ", "), pos)
		}
	case "array.swap":
		if signature(fn, t, t, ir.Int, ir.Int) {
			return checked("$arraySwap", strings.Join(args, ", "), pos)
		}
	}
	return ""
}

func (e *emitter) arrayConcat(fn *ir.Function, args []string) string {
	d := e.definition(fn.Return)
	if len(args) != 2 || d.Kind != ir.ArrayType || d.Len >= 0 {
		return ""
	}
	groups := e.groups(fn.Params, d.Elem, args)
	if groups == "" {
		return ""
	}
	return "$arrayConcat(" + groups + ")"
}

// Add and concatenation flatten arrays of compatible elements. When the
// element type is itself an array a matching argument stays a single value.
func (e *emitter) groups(params []*ir.Value, elem ir.Type, args []string) string {
	groups := make([]string, len(args))
	for i, p := range params {
		if p.Type == elem || (elem == ir.Variant && p.Type <= ir.Variant) {
			groups[i] = "[{ value: " + args[i] + " }]"
		} else if d := e.definition(p.Type); d.Kind == ir.ArrayType && (d.Elem == elem || (elem == ir.Variant && d.Elem <= ir.Variant)) {
			groups[i] = args[i]
		} else {
			return ""
		}
	}
	return "[" + strings.Join(groups, ", ") + "]"
}

func (e *emitter) copySignature(fn *ir.Function, t, elem ir.Type) bool {
	result := e.definition(fn.Return)
	return result.Kind == ir.ArrayType && result.Len == -1 && result.Elem == elem &&
		(signature(fn, fn.Return, t) || signature(fn, fn.Return, t, ir.Int) || signature(fn, fn.Return, t, ir.Int, ir.Int))
}

func floatArrayCall(fn *ir.Function, args []string, t ir.Type) string {
	var expr string
	switch ident.Normalize(fn.Name) {
	case "array.offset":
		if signature(fn, t, t, ir.Float) {
			expr = "x + " + args[1]
		}
	case "array.multiply":
		if signature(fn, t, t, ir.Float) {
			expr = "x * " + args[1]
		}
	case "array.multiplyadd":
		if signature(fn, t, t, ir.Float, ir.Float) {
			expr = "x * " + args[1] + " + " + args[2]
		}
	case "array.reciprocal":
		if signature(fn, t, t) {
			expr = "1 / x"
		}
	}
	if expr == "" {
		return ""
	}
	return "$arrayMath(" + args[0] + ", x => " + expr + ")"
}

func (e *emitter) sortCall(fn *ir.Function, args []string, pos token.Position, t, elem ir.Type) string {
	if signature(fn, t, t) && elem <= ir.String {
		return "$arraySort(" + args[0] + ")"
	}
	if len(args) != 2 || (fn.Return != t && fn.Return != ir.Void) {
		return ""
	}
	cmp := e.definition(fn.Params[1].Type)
	if cmp.Kind != ir.FunctionType || cmp.Return != ir.Int || len(cmp.Params) != 2 || cmp.Params[0] != elem || cmp.Params[1] != elem {
		return ""
	}
	return checked("$sortBy", strings.Join(args, ", "), pos)
}

// A checked upcast changes the static view of a dynamic array without
// replacing its storage or any of the object references in it.
func (e *emitter) arrayUpcast(src, dst ir.TypeDef) bool {
	if src.Len != -1 || dst.Kind != ir.ArrayType || dst.Len != -1 ||
		e.definition(src.Elem).Kind != ir.ClassType || e.definition(dst.Elem).Kind != ir.ClassType {
		return false
	}
	for t := src.Elem; t != ir.Invalid; t = e.definition(t).Parent {
		if t == dst.Elem {
			return true
		}
	}
	return false
}

func (e *emitter) arrayConversion(fn *ir.Function, args []string, pos token.Position) string {
	switch ident.Normalize(fn.Name) {
	case "array.upcast":
		if len(args) == 1 && e.arrayUpcast(e.definition(fn.Params[0].Type), e.definition(fn.Return)) {
			return "(" + args[0] + ")"
		}
	case "array.index":
		if signature(fn, ir.Int, ir.Variant) {
			// Native JS numeric coercion treats an empty index as zero.
			// Keep checked conversion for every other Variant value.
			return checked("$integer", "("+args[0]+" === '' ? 0n : "+args[0]+")", pos)
		}
	}
	return ""
}
