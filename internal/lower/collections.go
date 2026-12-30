package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type collectionLayout struct {
	key, elem ir.Type
	kind      ir.TypeKind
}

func (p *program) collection(kind ir.TypeKind, key, elem ir.Type) ir.Type {
	layout := collectionLayout{key, elem, kind}
	if id, ok := p.collections[layout]; ok {
		return id
	}
	t := p.module.AddType(ir.TypeDef{Kind: kind, Key: key, Elem: elem})
	p.collections[layout] = t
	return t
}

func (p *program) enumType(t *types.EnumType) ir.Type {
	if id, ok := p.enums[t]; ok {
		return id
	}
	d := ir.TypeDef{Kind: ir.EnumType, Name: t.Name}
	for _, name := range t.OrderedNames {
		d.Members = append(d.Members, ir.EnumMember{Name: name, Ordinal: irOrdinal(t.Values[name])})
	}
	id := p.module.AddType(d)
	p.enums[t] = id
	return id
}

func (b *body) collectionCast(site ast.Node, v *ir.Value, t ir.Type) (*ir.Value, bool) {
	src, dst := b.definition(v.Type), b.definition(t)
	switch {
	case src.Kind == ir.ArrayType && dst.Kind == ir.ArrayType:
		return b.arrayCast(site, v, t), true
	case dst.Kind == ir.EnumType && v.Type == ir.Float:
		return b.emit.Emit(ir.OpConvert, t, b.convert(site, v, ir.Int)), true
	case src.Kind == ir.EnumType && t == ir.Int || dst.Kind == ir.EnumType && v.Type == ir.Int:
		return b.emit.Emit(ir.OpConvert, t, v), true
	}
	return b.setCast(site, v, t)
}

func (b *body) setCast(site ast.Node, v *ir.Value, t ir.Type) (*ir.Value, bool) {
	src, dst := b.definition(v.Type), b.definition(t)
	switch {
	case src.Kind == ir.SetType && t == ir.Int:
		return b.intrinsicCall(site, "set.toint", t, v), true
	case src.Kind == ir.SetType && t == ir.Variant:
		return b.intrinsicCall(site, "set.tovariant", t, v), true
	case dst.Kind == ir.SetType && v.Type == ir.Int:
		return b.intrinsicCall(site, "set.fromint", t, v), true
	case dst.Kind == ir.SetType && src.Kind == ir.ArrayType:
		return b.intrinsicCall(site, "set.fromarray", t, v), true
	}
	return nil, false
}

func (b *body) assignedValue(expr ast.Expression, t ir.Type) *ir.Value {
	v := b.contextualValue(expr, t)
	if t == ir.Variant {
		return b.intrinsicCall(expr, "variant.box", t, v)
	}
	return v
}

// contextualValue resolves literals against the expected type. A conditional
// arm has this context, but no assignment that would box a raw scalar.
func (b *body) contextualValue(expr ast.Expression, t ir.Type) *ir.Value {
	d := b.definition(t)
	if isNilLiteral(expr) {
		switch {
		case t == ir.Variant:
			return b.intrinsicCall(expr, "variant.nil", t)
		case t == ir.Exception || b.objectType(t) || d.Kind == ir.MapType || d.Kind == ir.ArrayType:
			return b.zero(t)
		}
	}
	if d.Kind == ir.FunctionType {
		return b.contextualFunction(expr, t)
	}
	if items, _, ok := ast.BracketElements(expr); ok {
		if d.Kind == ir.ArrayType {
			return b.typedArrayLiteral(expr, t, items)
		}
		if d.Kind == ir.SetType {
			return b.setLiteral(expr, t, items)
		}
		if len(items) == 0 && d.Kind == ir.MapType {
			return b.zero(t)
		}
	}
	return b.convert(expr, b.expr(expr), t)
}

func (b *body) contextualFunction(expr ast.Expression, t ir.Type) *ir.Value {
	_, call := expr.(*ast.CallExpression)
	if call || b.browser != nil && types.GetUnderlyingType(b.info.GetResolvedType(expr)) == types.VARIANT {
		return b.convert(expr, b.expr(expr), t)
	}
	return b.functionValue(expr, expr, t)
}

func (b *body) setLiteral(site ast.Expression, t ir.Type, items []ast.Expression) *ir.Value {
	set := b.zero(t)
	elem := b.definition(t).Elem
	for _, item := range items {
		if r, ok := item.(*ast.RangeExpression); ok {
			start := b.assignedValue(r.Start, elem)
			end := b.assignedValue(r.RangeEnd, elem)
			part := b.intrinsicCall(r, "set.range", t, start, end)
			set = b.intrinsicCall(site, "set.add", t, set, part)
		} else {
			set = b.intrinsicCall(site, "set.include", t, set, b.assignedValue(item, elem))
		}
	}
	return set
}

func (b *body) updateSet(site, receiver, element ast.Expression, name string) *ir.Value {
	addr, t := b.target(receiver)
	if b.definition(t).Kind != ir.SetType {
		return b.unsupported(site, "set update")
	}
	item := b.assignedValue(element, b.definition(t).Elem)
	previous := b.emit.Emit(ir.OpLoad, t, addr)
	next := b.intrinsicCall(site, "set."+name, t, previous, item)
	b.emit.Effect(ir.OpStore, addr, next)
	return &ir.Value{Type: ir.Void}
}

func (b *body) mapMember(site ast.Expression, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	d := b.definition(x.Type)
	x = b.savedOperand(x, args...)
	switch key {
	case "length", "count":
		return b.emit.Emit(ir.OpLen, ir.Int, x)
	case "keys":
		return b.intrinsicCall(site, "map.keys", b.arrayLayout(arrayLayout{length: -1, elem: d.Key}), x)
	case "clear":
		return b.intrinsicCall(site, "map.clear", ir.Void, x)
	case "delete", "contains":
		if len(args) == 1 {
			return b.intrinsicCall(site, "map."+key, ir.Bool, x, b.assignedValue(args[0], d.Key))
		}
	}
	return b.unsupported(site, "map method")
}

func (b *body) arrayMap(site ast.Expression, x *ir.Value, args []ast.Expression) *ir.Value {
	return b.arrayCallback(site, x, "map", args)
}

// Map, Filter and ForEach evaluate a callback once, then apply it in
// ascending source index order. Filter appends only selected values.
func (b *body) arrayCallback(site ast.Expression, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	if len(args) != 1 {
		return b.unsupported(site, "array callback")
	}
	elem := b.definition(x.Type).Elem
	var out *ir.Value
	ret := ir.Void
	n := b.emit.Emit(ir.OpLen, ir.Int, x)
	switch key {
	case "map":
		t := b.resolved(site)
		if b.definition(t).Kind != ir.ArrayType {
			return b.unsupported(site, "array map result")
		}
		ret = b.definition(t).Elem
		out = b.allocateArray(t, n)
	case "filter":
		ret = ir.Bool
		out = b.zero(b.resolved(site))
	}
	if out != nil {
		b.keepAlive(out)
	}
	apply := b.elementCallback(args[0], elem, ret)
	if b.err != nil {
		return &ir.Value{}
	}
	b.eachIndex(n, func(i *ir.Value) {
		index := i
		if low := b.definition(x.Type).Low; low != 0 {
			index = b.emit.Emit(ir.OpAdd, ir.Int, i, b.emit.Const(ir.Int, low))
		}
		ptr, _ := b.elementAddress(site, x, index)
		value := b.emit.Emit(ir.OpLoad, elem, ptr)
		v := apply(value)
		switch key {
		case "map":
			dest, _ := b.elementAddress(site, out, i)
			b.write(dest, v)
		case "filter":
			add, next := b.fn.AddBlock("filter.add"), b.fn.AddBlock("filter.next")
			b.emit.Branch(v, add, next)
			b.enter(add)
			b.intrinsicCall(site, "array.add", ir.Void, out, value)
			b.emit.Jump(next)
			b.enter(next)
		}
	})
	if out == nil {
		return &ir.Value{Type: ir.Void}
	}
	return out
}

func (b *body) elementCallback(arg ast.Expression, elem, ret ir.Type) func(*ir.Value) *ir.Value {
	if id, ok := arg.(*ast.Identifier); ok {
		key := ident.Normalize(id.Value)
		if len(b.names[key]) == 0 && scalarBuiltin(key) {
			if _, local := b.lookup(id); !local {
				return func(v *ir.Value) *ir.Value { return b.intrinsicCall(arg, key, ret, v) }
			}
		}
	}
	target := b.functionValue(arg, arg, b.callableType([]ir.Type{elem}, ret))
	return func(v *ir.Value) *ir.Value { return b.invokeCallback(arg, target, v) }
}

// eachIndex visits a zero-based sequence, evaluating the upper bound once.
func (b *body) eachIndex(n *ir.Value, visit func(*ir.Value)) {
	head, done := b.fn.AddBlock("index.body"), b.fn.AddBlock("index.done")
	start := b.zero(ir.Int)
	first := ir.Input{From: b.block, Value: start}
	b.emit.Branch(b.emit.Emit(ir.OpLt, ir.Bool, start, n), head, done)
	b.enter(head)
	i := b.emit.Phi(ir.Int, first)
	finish := b.temporaries()
	visit(i.Result)
	finish()
	next := b.emit.Emit(ir.OpAdd, ir.Int, i.Result, b.emit.Const(ir.Int, int64(1)))
	i.AddInput(b.block, next)
	b.emit.Branch(b.emit.Emit(ir.OpLt, ir.Bool, next, n), head, done)
	b.enter(done)
}
