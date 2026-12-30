package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// irOrdinal normalizes native array bounds and DWScript ordinal values at
// the IR boundary. Converting through a host int would truncate wide flags
// on 32-bit hosts, and an unconverted int is not a valid IR integer literal.
func irOrdinal[T int | int64](value T) int64 {
	return int64(value)
}

func (b *body) enumID(expr ast.Expression) ir.Type {
	id, ok := expr.(*ast.Identifier)
	if !ok {
		return ir.Invalid
	}
	t := b.aliases[ident.Normalize(id.Value)]
	if b.definition(t).Kind != ir.EnumType {
		return ir.Invalid
	}
	if _, shadowed := b.lookup(id); shadowed {
		return ir.Invalid
	}
	return t
}

// Low(E) and High(E) select the first and last declared members. In contrast
// E.Low(), E.High() and for-in use the full numeric range, including gaps.
func (b *body) enumBound(site ast.Node, t ir.Type, key string) *ir.Value {
	members := b.definition(t).Members
	if len(members) == 0 {
		return b.unsupported(site, "empty enum")
	}
	member := members[0]
	if key == "high" {
		member = members[len(members)-1]
	}
	return b.convert(site, b.emit.Const(ir.Int, member.Ordinal), t)
}

func enumRange(members []ir.EnumMember) (int64, int64) {
	if len(members) == 0 {
		return 0, -1
	}
	lo, hi := members[0].Ordinal, members[0].Ordinal
	for _, m := range members[1:] {
		lo = min(lo, m.Ordinal)
		hi = max(hi, m.Ordinal)
	}
	return lo, hi
}

func (b *body) enumStatic(site ast.Expression, t ir.Type, key string, args []ast.Expression) *ir.Value {
	members := b.definition(t).Members
	if _, access := site.(*ast.MemberAccessExpression); access {
		for _, m := range members {
			if ident.Equal(m.Name, key) {
				return b.convert(site, b.emit.Const(ir.Int, m.Ordinal), t)
			}
		}
	}
	if len(args) == 0 && (key == "low" || key == "high") {
		lo, hi := enumRange(members)
		if key == "high" {
			lo = hi
		}
		return b.emit.Const(ir.Int, lo)
	}
	if key == "byname" && len(args) == 1 {
		name := b.convert(args[0], b.expr(args[0]), ir.String)
		// The intrinsic carries the enum layout in its result type. The
		// language exposes the corresponding ordinal as an Integer.
		return b.convert(site, b.intrinsicCall(site, "enum.byname", t, name), ir.Int)
	}
	return b.unsupported(site, "enum type member")
}

func (b *body) enumMember(site ast.Node, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	if len(args) != 0 {
		return b.unsupported(site, "enum member arguments")
	}
	switch key {
	case "value":
		return b.convert(site, x, ir.Int)
	case "name", "tostring", "qualifiedname":
		name := b.intrinsicCall(site, "enum.name", ir.String, x)
		if key == "qualifiedname" {
			prefix := b.emit.Const(ir.String, b.definition(x.Type).Name+".")
			return b.emit.Emit(ir.OpAdd, ir.String, prefix, name)
		}
		return name
	}
	return b.unsupported(site, "enum member")
}

func (b *body) enumBitwise(site ast.Node, op ir.Op, x, y *ir.Value) *ir.Value {
	if op != ir.OpOr && op != ir.OpAnd && op != ir.OpXor {
		return nil
	}
	if x.Type != y.Type || b.definition(x.Type).Kind != ir.EnumType {
		return nil
	}
	left := b.convert(site, x, ir.Int)
	right := b.convert(site, y, ir.Int)
	return b.convert(site, b.emit.EmitAt(site.Pos(), op, ir.Int, left, right), x.Type)
}

func (b *body) asOrdinal(site ast.Node, x *ir.Value) *ir.Value {
	if x.Type == ir.Variant || b.definition(x.Type).Kind == ir.EnumType {
		return b.convert(site, x, ir.Int)
	}
	return x
}

func (b *body) ordinalChange(site ast.Node, name string, x, step *ir.Value) *ir.Value {
	if b.definition(x.Type).Kind == ir.EnumType {
		return b.intrinsicCall(site, "enum."+name, x.Type, x, step)
	}
	op := ir.OpAdd
	if name == "dec" || name == "pred" {
		op = ir.OpSub
	}
	return b.operation(site, op, x, step)
}

// Enum iteration needs no array materialization. A sparse enum may span
// the entire signed ordinal range, even if it declares only two names.
func (b *body) iterationSource(s *ast.ForInStatement) (x, start, limit *ir.Value, enum ir.Type) {
	if enum = b.enumID(s.Collection); enum != ir.Invalid {
		lo, hi := enumRange(b.definition(enum).Members)
		return nil, b.emit.Const(ir.Int, lo), b.emit.Const(ir.Int, hi), enum
	}
	x = b.expr(s.Collection)
	d := b.definition(x.Type)
	switch {
	case b.browser != nil && x.Type == ir.Variant:
		t := b.arrayLayout(arrayLayout{length: -1, elem: ir.String})
		x = b.intrinsicCall(s, "browser.keys", t, x)
	case d.Kind == ir.SetType:
		t := b.arrayLayout(arrayLayout{length: -1, elem: d.Elem})
		x = b.intrinsicCall(s, "set.items", t, x)
	case x.Type == ir.String:
		t := b.arrayLayout(arrayLayout{length: -1, elem: ir.String})
		x = b.intrinsicCall(s, "string.characters", t, x)
	case d.Kind != ir.ArrayType:
		b.unsupported(s, "collection type")
		return nil, nil, nil, ir.Invalid
	}
	return x, b.bound(x, "low"), b.bound(x, "high"), ir.Invalid
}
