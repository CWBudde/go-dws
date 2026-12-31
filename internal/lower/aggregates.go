package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func (b *body) aggregateExpression(expr ast.Expression) *ir.Value {
	switch e := expr.(type) {
	case *ast.NewExpression:
		return b.newException(e)
	case *ast.ArrayLiteralExpression:
		return b.arrayLiteral(e, e.Elements)
	case *ast.SetLiteral:
		if t := b.resolved(e); b.definition(t).Kind == ir.SetType {
			return b.setLiteral(e, t, e.Elements)
		}
		return b.arrayLiteral(e, e.Elements)
	case *ast.RecordLiteralExpression:
		return b.recordLiteral(e)
	case *ast.AnonymousRecordExpression:
		return b.anonymousRecord(e)
	case *ast.NewArrayExpression:
		t := b.resolved(e)
		sizes := make([]*ir.Value, len(e.Dimensions))
		for i, dim := range e.Dimensions {
			sizes[i] = b.expr(dim)
		}
		return b.newArray(e, t, sizes)
	}
	return b.unsupported(expr, "")
}

// Each row owns an independent allocation. Dimensions are evaluated once
// before entering the generated loops, even if an outer dimension is zero.
func (b *body) newArray(site ast.Node, t ir.Type, sizes []*ir.Value) *ir.Value {
	d := b.definition(t)
	if len(sizes) == 0 || d.Kind != ir.ArrayType || d.Len != -1 || sizes[0].Type != ir.Int {
		return b.unsupported(site, "array dimensions")
	}
	x := b.allocateArray(t, sizes[0])
	if len(sizes) == 1 {
		return x
	}
	head, done := b.fn.AddBlock("array.init"), b.fn.AddBlock("array.ready")
	start := b.zero(ir.Int)
	first := ir.Input{From: b.block, Value: start}
	b.emit.Branch(b.emit.Emit(ir.OpLt, ir.Bool, start, sizes[0]), head, done)
	b.enter(head)
	i := b.emit.Phi(ir.Int, first)
	row := b.newArray(site, d.Elem, sizes[1:])
	ptr, _ := b.elementAddress(site, x, i.Result)
	b.emit.Effect(ir.OpStore, ptr, row)
	next := b.emit.Emit(ir.OpAdd, ir.Int, i.Result, b.emit.Const(ir.Int, int64(1)))
	i.AddInput(b.block, next)
	b.emit.Branch(b.emit.Emit(ir.OpLt, ir.Bool, next, sizes[0]), head, done)
	b.enter(done)
	return x
}

func (b *body) allocateArray(t ir.Type, length *ir.Value) *ir.Value {
	if b.definition(t).Len >= 0 {
		return b.emit.Emit(ir.OpArray, t)
	}
	return b.emit.Emit(ir.OpArray, t, length)
}

func (b *body) arrayLiteral(site ast.Expression, elements []ast.Expression) *ir.Value {
	return b.typedArrayLiteral(site, b.resolved(site), elements)
}

func (b *body) typedArrayLiteral(site ast.Expression, t ir.Type, elements []ast.Expression) *ir.Value {
	d := b.definition(t)
	if d.Kind != ir.ArrayType {
		return b.unsupported(site, "array literal type")
	}
	if d.Len >= 0 && len(elements) == 0 {
		return b.returned(b.zero(t))
	}
	var values []*ir.Value
	for i, expr := range elements {
		if r, ok := expr.(*ast.RangeExpression); ok {
			values = b.expandRange(values, r, d.Elem)
		} else {
			// Elements are stored only once all of them have been evaluated.
			v := b.assignedValue(expr, d.Elem)
			values = append(values, b.savedOperand(v, elements[i+1:]...))
		}
	}
	if d.Len >= 0 && int64(len(values)) != d.Len {
		return b.unsupported(site, "array literal length")
	}
	a := b.allocateArray(t, b.emit.Const(ir.Int, int64(len(values))))
	if d.Len >= 0 {
		b.returned(a)
	}
	for i, value := range values {
		index := b.emit.Const(ir.Int, d.Low+int64(i))
		ptr, _ := b.elementAddress(site, a, index)
		b.emit.Effect(ir.OpStore, ptr, value)
	}
	return a
}

func (b *body) expandRange(values []*ir.Value, r *ast.RangeExpression, t ir.Type) []*ir.Value {
	a, ok := b.arrayOrdinal(r.Start)
	z, end := b.arrayOrdinal(r.RangeEnd)
	if !ok || !end {
		b.unsupported(r, "array range bounds")
		return values
	}
	n, ok := types.ArrayRangeSize(a, z)
	if !ok {
		b.unsupported(r, "array range size")
		return values
	}
	step := int64(1)
	if a > z {
		step = -1
	}
	for i := range n {
		v := b.emit.Const(ir.Int, a+int64(i)*step)
		values = append(values, b.convert(r, v, t))
	}
	return values
}

func (b *body) recordLiteral(e *ast.RecordLiteralExpression) *ir.Value {
	t := b.resolved(e)
	if b.definition(t).Kind != ir.RecordType {
		return b.unsupported(e, "record literal type")
	}
	result := b.returned(b.zero(t))
	for _, f := range e.Fields {
		if f.Name == nil {
			return b.unsupported(e, "positional field")
		}
		ptr, typ := b.fieldAddress(e, result, f.Name.Value)
		b.emit.Effect(ir.OpStore, ptr, b.assignedValue(f.Value, typ))
	}
	return result
}

// An anonymous record has a checked layout and methods like a named
// record. Only the field initializers run on every evaluation, in the
// order written, independently of the layout's sorted field indices.
func (b *body) anonymousRecord(e *ast.AnonymousRecordExpression) *ir.Value {
	t := b.resolved(e)
	if b.definition(t).Kind != ir.RecordType {
		return b.unsupported(e, "anonymous record type")
	}
	if b.browser != nil {
		b.inlineKeys(t, e)
	}
	b.unnamedRecordMembers(t, e.Methods, e.Properties)
	result := b.returned(b.zero(t))
	for _, f := range e.Fields {
		if f.Value == nil {
			continue
		}
		ptr, typ := b.fieldAddress(f, result, f.Name.Value)
		b.write(ptr, b.assignedValue(f.Value, typ))
	}
	return result
}

// Inline declarations and record expressions have no separate type statement
// at which to register their accessors. Compile members once per layout.
func (b *body) unnamedRecordMembers(t ir.Type, methods []*ast.FunctionDecl, props []ast.RecordPropertyDecl) {
	if len(methods) > 0 && b.routines[methods[0]] != nil {
		return
	}
	b.recordMembers(t, methods, props)
	b.recordAccessorScope(t, props)
	for _, d := range methods {
		b.routine(d)
	}
}

func (b *body) bound(x *ir.Value, name string) *ir.Value {
	d := b.definition(x.Type)
	low := d.Low
	if x.Type == ir.String {
		low = 1
	}
	if name == "low" {
		return b.emit.Const(ir.Int, low)
	}
	if d.Kind == ir.ArrayType && d.Len >= 0 {
		return b.emit.Const(ir.Int, low+d.Len-1)
	}
	n := b.emit.Emit(ir.OpLen, ir.Int, x)
	if low == 1 {
		return n
	}
	return b.emit.Emit(ir.OpSub, ir.Int, n, b.emit.Const(ir.Int, int64(1)))
}

func (b *body) arrayMember(site ast.Expression, member *ast.Identifier, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	// An argument can replace the receiver before the operation runs.
	// Retain a dynamic array but keep a static receiver's original storage.
	if len(args) != 0 {
		b.keepAlive(x)
	}
	switch key {
	case "map":
		return b.arrayMap(site, x, args)
	case "foreach", "filter":
		return b.arrayCallback(site, x, key, args)
	case "length", "count":
		return b.emit.Emit(ir.OpLen, ir.Int, x)
	case "low", "high":
		return b.bound(x, key)
	case "push":
		key = "add"
	case "offset", "multiply", "multiplyadd", "reciprocal":
		return b.arrayMath(site, x, key, args)
	}
	name := "array." + key
	if key == "join" {
		name = "strjoin"
	}
	d := b.definition(x.Type)
	actual := []*ir.Value{x}
	for i, arg := range args {
		v := b.arrayArgument(key, d.Elem, arg, i)
		if i+1 < len(args) {
			v = b.savedArgument(v)
		}
		actual = append(actual, v)
	}
	if key == "pop" {
		// The element type also carries the callable signature when the
		// expression statement immediately invokes a popped procedure.
		return b.returned(b.intrinsicCall(member, name, d.Elem, actual...))
	}
	return b.intrinsicCall(member, name, b.memberResult(site), actual...)
}

// DWScript skips scalar operand evaluation on an empty vector.
func (b *body) arrayMath(site ast.Expression, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	work, done := b.fn.AddBlock("vector.update"), b.fn.AddBlock("vector.end")
	n := b.emit.Emit(ir.OpLen, ir.Int, x)
	b.emit.Branch(b.emit.Emit(ir.OpGt, ir.Bool, n, b.zero(ir.Int)), work, done)
	b.enter(work)
	finish := b.temporaries()
	actual := []*ir.Value{x}
	for _, arg := range args {
		actual = append(actual, b.convert(arg, b.expr(arg), ir.Float))
	}
	b.intrinsicCall(site, "array."+key, x.Type, actual...)
	finish()
	b.emit.Jump(done)
	b.enter(done)
	return x
}

func (b *body) forIn(s *ast.ForInStatement) {
	defer b.scope()()
	x, start, limit, enum := b.iterationSource(s)
	if start == nil {
		return
	}
	// The body can reassign the variable holding the array.
	if x != nil {
		b.keepAlive(x)
	}
	stride := b.loopStep(s, s.Step)
	l := &loop{done: b.fn.AddBlock("each.end")}
	head := b.fn.AddBlock("each.body")
	first := ir.Input{From: b.block, Value: start}
	b.emit.Branch(b.emit.Emit(ir.OpLe, ir.Bool, start, limit), head, l.done)
	b.enter(head)
	index := b.emit.Phi(ir.Int, first)
	var value *ir.Value
	if enum != ir.Invalid {
		value = b.convert(s, index.Result, enum)
	} else {
		addr, t := b.elementAddress(s, x, index.Result)
		value = b.emit.Emit(ir.OpLoad, t, addr)
	}
	outerCleanup := b.cleanup
	endIteration := b.scope()
	if dest, found := b.lookup(s.Variable); found && !s.InlineVar {
		if value.Type == ir.String && dest.typ == ir.Int {
			value = b.intrinsicCall(s, "ord", ir.Int, value)
		}
		b.write(b.addr(dest), b.convert(s, value, dest.typ))
	} else {
		b.declare(s.Variable.Value, value)
	}
	outer := b.loop
	l.cleanup = outerCleanup
	b.loop = l
	b.branch(s.Body)
	b.loop = outer
	endIteration()
	b.jump(&l.next, "loop.next")
	if l.next != nil {
		b.enter(l.next)
		b.advance(head, l.done, index, limit, ir.OpLe, stride)
	}
	b.enter(l.done)
}
