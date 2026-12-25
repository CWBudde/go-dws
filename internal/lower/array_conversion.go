package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// A static source must lose its bounds and inline storage on conversion to
// a dynamic array. Compatible dynamic class arrays still share the same slots.
func (b *body) arrayCast(site ast.Node, v *ir.Value, t ir.Type) *ir.Value {
	src, dst := b.definition(v.Type), b.definition(t)
	if dst.Len >= 0 && src.Len != dst.Len {
		return b.unsupported(site, "array conversion length")
	}
	if dst.Len < 0 && src.Elem == dst.Elem {
		return b.intrinsicCall(site, "array.copy", t, v)
	}
	if src.Len < 0 && dst.Len < 0 && b.definition(src.Elem).Kind == ir.ClassType && b.definition(dst.Elem).Kind == ir.ClassType {
		return b.intrinsicCall(site, "array.upcast", t, v)
	}
	n := b.emit.Emit(ir.OpLen, ir.Int, v)
	result := b.allocateArray(t, n)
	b.eachIndex(n, func(i *ir.Value) {
		ptr, elem := b.elementAddress(site, v, b.withLow(i, src.Low))
		value := b.convert(site, b.emit.Emit(ir.OpLoad, elem, ptr), dst.Elem)
		dest, _ := b.elementAddress(site, result, b.withLow(i, dst.Low))
		b.emit.Effect(ir.OpStore, dest, value)
	})
	return result
}

func (b *body) withLow(i *ir.Value, low int64) *ir.Value {
	if low == 0 {
		return i
	}
	return b.emit.Emit(ir.OpAdd, ir.Int, i, b.emit.Const(ir.Int, low))
}

// Compound addition appends to existing storage. Ordinary addition allocates
// the checked expression's result, even if both input arrays are static.
func (b *body) arrayPlus(site ast.Node, x, y *ir.Value) *ir.Value {
	if _, compound := site.(*ast.AssignmentStatement); compound {
		d := b.definition(x.Type)
		if d.Len >= 0 {
			return b.unsupported(site, "static array append")
		}
		b.intrinsicCall(site, "array.add", ir.Void, x, b.arrayGroup(site, y, d.Elem))
		return x
	}
	t := b.resolved(site)
	d := b.definition(t)
	if d.Kind != ir.ArrayType {
		return b.unsupported(site, "array concatenation")
	}
	return b.intrinsicCall(site, "array.concat", t, b.arrayGroup(site, x, d.Elem), b.arrayGroup(site, y, d.Elem))
}

// Add and concatenation flatten arrays except when an array is itself one
// element of the destination (e.g. adding a row to a matrix).
func (b *body) arrayGroup(site ast.Node, v *ir.Value, elem ir.Type) *ir.Value {
	if v.Type == elem {
		if elem == ir.Variant {
			return b.intrinsicCall(site, "variant.box", elem, v)
		}
		return v
	}
	d := b.definition(v.Type)
	if d.Kind != ir.ArrayType {
		return b.convert(site, v, elem)
	}
	if d.Elem == elem || elem == ir.Variant && d.Elem <= ir.Variant {
		return v
	}
	t := b.arrayLayout(arrayLayout{length: -1, elem: elem})
	return b.arrayCast(site, v, t)
}

func (b *body) arrayArgument(key string, elem ir.Type, arg ast.Expression, i int) *ir.Value {
	switch key {
	case "sort":
		return b.functionValue(arg, arg, b.callableType([]ir.Type{elem, elem}, ir.Int))
	case "add":
		if _, ok := arg.(*ast.NilLiteral); ok || b.definition(elem).Kind == ir.FunctionType {
			return b.assignedValue(arg, elem)
		}
		return b.arrayGroup(arg, b.expr(arg), elem)
	case "indexof", "contains", "remove":
		if i == 0 {
			return b.assignedValue(arg, elem)
		}
	case "insert":
		if i == 1 && elem == ir.Float {
			v := b.expr(arg)
			if v.Type == ir.Variant {
				return v
			}
			return b.convert(arg, v, elem)
		}
		if i == 1 {
			return b.assignedValue(arg, elem)
		}
	}
	return b.expr(arg)
}

func (b *body) arrayIndex(site ast.Node, v *ir.Value) *ir.Value {
	return b.intrinsicCall(site, "array.index", ir.Int, v)
}

func (b *body) arrayOrdinal(x ast.Expression) (int64, bool) {
	if v, ok := x.(*ast.IntegerLiteral); ok {
		return irOrdinal(v.Value), true
	}
	if binding, ok := b.info.EnumElementBinding(x); ok {
		return irOrdinal(binding.Ordinal), true
	}
	return 0, false
}
