package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) expr(expr ast.Expression) *ir.Value {
	if b.err != nil {
		return &ir.Value{}
	}
	if binding := b.info.PropertyRead(expr); binding != nil {
		if binding.Method != nil {
			return b.readStoredValue(expr, b.propertyMethod(expr, binding))
		}
		p, x, args := b.propertyTarget(expr)
		if p == nil {
			return b.unsupported(expr, "property read")
		}
		return b.readStoredValue(expr, b.readProperty(expr, x, p, args))
	}
	if binding, ok := b.info.EnumElementBinding(expr); ok && binding.EnumType != nil {
		return b.convert(expr, b.emit.Const(ir.Int, irOrdinal(binding.Ordinal)), b.valueType(expr, binding.EnumType))
	}
	switch e := expr.(type) {
	case *ast.IntegerLiteral:
		return b.emit.Const(ir.Int, e.Value)
	case *ast.FloatLiteral:
		return b.emit.Const(ir.Float, e.Value)
	case *ast.BooleanLiteral:
		return b.emit.Const(ir.Bool, e.Value)
	case *ast.StringLiteral:
		return b.emit.Const(ir.String, e.Value)
	case *ast.CharLiteral:
		return b.emit.Const(ir.String, string(e.Value))
	case *ast.GroupedExpression:
		return b.readStoredValue(e, b.expr(e.Expression))
	case *ast.Identifier:
		return b.identifier(e)
	case *ast.BinaryExpression:
		return b.binary(e)
	case *ast.UnaryExpression:
		return b.unary(e)
	case *ast.OldExpression:
		return b.oldValue(e)
	case *ast.IfExpression:
		return b.choice(e)
	}
	return b.callOrMember(expr)
}

func (b *body) callOrMember(expr ast.Expression) *ir.Value {
	switch e := expr.(type) {
	case *ast.AddressOfExpression, *ast.LambdaExpression:
		return b.functionValue(expr, expr, b.resolved(expr))
	case *ast.SelfExpression:
		if b.receiver != nil {
			return b.self()
		}
		return b.unsupported(e, "Self outside method")
	case *ast.IsExpression:
		return b.isExpression(e)
	case *ast.ImplementsExpression:
		return b.objectTest(e, e.Left, e.TargetType)
	case *ast.AsExpression:
		return b.checkedCast(e)
	case *ast.InheritedExpression:
		return b.inherited(e)
	case *ast.CallExpression:
		if id, ok := e.Function.(*ast.Identifier); ok {
			return b.call(e, id, e.Arguments)
		}
		if member, ok := e.Function.(*ast.MemberAccessExpression); ok {
			return b.memberCall(e, member.Object, member.Member, e.Arguments)
		}
		if b.browser != nil && types.GetUnderlyingType(b.info.GetResolvedType(e.Function)) == types.VARIANT {
			return b.pageCallable(e)
		}
		return b.callback(e, b.expr(e.Function), e.Arguments)
	case *ast.MethodCallExpression:
		return b.memberCall(e, e.Object, e.Method, e.Arguments)
	case *ast.IndexExpression:
		return b.readStoredValue(e, b.readIndex(e))
	case *ast.MemberAccessExpression:
		if s, ok := b.unitStorage(e); ok {
			return b.readStoredValue(e, b.emit.Emit(ir.OpLoad, s.typ, b.addr(s)))
		}
		return b.memberCall(e, e.Object, e.Member, nil)
	}
	return b.aggregateExpression(expr)
}

func (b *body) isExpression(e *ast.IsExpression) *ir.Value {
	// A bare name can denote a boolean value even when the parser also
	// supplied a type annotation. Only boolean targets are evaluated.
	if e.Right != nil {
		if _, ok := types.GetUnderlyingType(b.info.GetResolvedType(e.Right)).(*types.BooleanType); ok {
			return b.emit.Emit(ir.OpEq, ir.Bool, b.condition(e.Left), b.condition(e.Right))
		}
		if e.TargetType == nil {
			return b.objectTest(e, e.Left, e.Right)
		}
	}
	return b.objectTest(e, e.Left, e.TargetType)
}

func (b *body) identifier(e *ast.Identifier) *ir.Value {
	if b.receiver != nil && b.info.IsStoredMember(e) {
		return b.objectMember(e, e, b.receiver, ident.Normalize(e.Value), nil)
	}
	if s, ok := b.lookup(e); ok {
		v := b.emit.Emit(ir.OpLoad, s.typ, b.addr(s))
		if s.lazy {
			return b.callback(e, v, nil)
		}
		return b.readStoredValue(e, v)
	}

	if v, ok := b.classLiteral(e); ok {
		return v
	}
	return b.call(e, e, nil)
}

// Use the checked reading of the loaded value. The index and its receiver
// have already been evaluated, even when the value needs an implicit call.
func (b *body) readStoredValue(site ast.Expression, value *ir.Value) *ir.Value {
	if inherited, ok := site.(*ast.InheritedExpression); ok && inherited.IsCall && b.info.IsStoredMember(site) {
		return b.callback(site, value, inherited.Arguments)
	}
	if b.info.IsImplicitCall(site) && b.definition(value.Type).Kind == ir.FunctionType {
		return b.callback(site, value, nil)
	}
	return value
}

func (b *body) convert(node ast.Node, v *ir.Value, to ir.Type) *ir.Value {
	from := v.Type
	if from == to && from != ir.Void {
		return v
	}
	// Only template Variants are raw JavaScript values. Standalone programs
	// keep checked conversions and interface ownership.
	if b.browser != nil && !b.browser.Standalone {
		if value := b.pageConversion(node, v, to); value != nil {
			return value
		}
	}
	if x, ok := b.collectionCast(node, v, to); ok {
		return x
	}
	switch {
	case from == ir.Void || to == ir.Void:
		return b.unsupported(node, "void conversion")
	case from == ir.Float && to == ir.Bool:
		return b.emit.Emit(ir.OpNe, ir.Bool, v, b.zero(ir.Float))
	case b.objectType(from) && b.objectType(to), from == ir.Variant || to == ir.Variant,
		integerConversion(from, to), integerConversion(to, from):
		pos := node.Pos()
		if e, ok := node.(*ast.AsExpression); ok {
			pos = e.Token.Pos
		}
		return b.emit.EmitAt(pos, ir.OpConvert, to, b.objectCastOperand(node, v, to))
	}
	return b.unsupported(node, "scalar conversion")
}

func integerConversion(from, to ir.Type) bool {
	return from == ir.Int && (to == ir.Float || to == ir.Bool)
}

func (b *body) promiseOperand(expr ast.Expression) *ir.Value {
	if b.browser == nil {
		return b.expr(expr)
	}
	prev := b.promiseSite
	b.promiseSite = ungroup(expr)
	v := b.expr(expr)
	b.promiseSite = prev
	return v
}

func (b *body) unary(e *ast.UnaryExpression) *ir.Value {
	op := ident.Normalize(e.Operator)
	if op == "await" && b.browser != nil && b.browser.Async[b.fn] {
		v := b.promiseOperand(e.Right)
		if v.Type == ir.Void {
			return b.unsupported(e, "await of procedure")
		}
		return b.intrinsicCall(e, "browser.await", ir.Variant, v)
	}
	v := b.expr(e.Right)
	switch op {
	case "+":
		if numeric(v.Type) {
			return v
		}
	case "-":
		if v.Type == ir.Variant {
			return b.scalarIntrinsic(e, "variant.neg", ir.Variant, v)
		}
		if numeric(v.Type) {
			return b.emit.Emit(ir.OpNeg, v.Type, v)
		}
	case "not":
		if v.Type == ir.Variant {
			return b.scalarIntrinsic(e, "variant.not", b.resolved(e), v)
		}
		if v.Type == ir.Bool || v.Type == ir.Int {
			return b.emit.Emit(ir.OpNot, v.Type, v)
		}
	}
	return b.unsupported(e, "unary operator")
}

var operators = map[string]ir.Op{
	"+": ir.OpAdd, "-": ir.OpSub, "*": ir.OpMul, "/": ir.OpDiv, "div": ir.OpIntDiv, "mod": ir.OpMod,
	"and": ir.OpAnd, "or": ir.OpOr, "xor": ir.OpXor, "shl": ir.OpShl, "shr": ir.OpShr, "sar": ir.OpShr,
	"==": ir.OpEq, "=": ir.OpEq, "<>": ir.OpNe, "<": ir.OpLt, "<=": ir.OpLe, ">": ir.OpGt, ">=": ir.OpGe,
}

func numeric(t ir.Type) bool { return t == ir.Int || t == ir.Float }

func isNilLiteral(expr ast.Expression) bool {
	_, ok := ungroup(expr).(*ast.NilLiteral)
	return ok
}

func ungroup(expr ast.Expression) ast.Expression {
	for {
		group, ok := expr.(*ast.GroupedExpression)
		if !ok {
			return expr
		}
		expr = group.Expression
	}
}

// Choose the representation of nil from the other operand. A dynamic
// array is equal to nil exactly when its length is zero, in either order.
func (b *body) nilComparison(e *ast.BinaryExpression) (*ir.Value, bool) {
	op := operators[e.Operator]
	if op != ir.OpEq && op != ir.OpNe {
		return nil, false
	}
	other := e.Right
	leadingNil := isNilLiteral(e.Left)
	if !leadingNil {
		if !isNilLiteral(e.Right) {
			return nil, false
		}
		other = e.Left
	}
	right := types.GetUnderlyingType(b.info.GetResolvedType(other))
	if arr, ok := right.(*types.ArrayType); ok && arr.IsDynamic() {
		length := b.emit.Emit(ir.OpLen, ir.Int, b.expr(other))
		return b.emit.Emit(op, ir.Bool, length, b.zero(ir.Int)), true
	}
	if !leadingNil {
		return nil, false
	}
	if _, ok := right.(*types.VariantType); ok {
		return b.operation(e, op, b.intrinsicCall(e.Left, "variant.nil", ir.Variant), b.expr(e.Right)), true
	}
	t, ok := right.(*types.ClassType)
	if !ok || !b.exceptionType(t) {
		return nil, false
	}
	return b.operation(e, op, b.zero(ir.Exception), b.expr(e.Right)), true
}

func (b *body) binary(e *ast.BinaryExpression) *ir.Value {
	if v, ok := b.helperOperator(e); ok {
		return v
	}
	if v, ok := b.operatorCall(e); ok {
		return v
	}
	if v, ok := b.nilComparison(e); ok {
		return v
	}
	name := ident.Normalize(e.Operator)
	if name == "in" {
		return b.inExpression(e)
	}
	x := b.expr(e.Left)
	switch name {
	case "===":
		return b.intrinsicCall(e, "variant.strict", ir.Bool, x, b.expr(e.Right))
	case "??":
		return b.coalesce(e, x)
	case "implies":
		if x.Type != ir.Bool {
			return b.unsupported(e, "implication operand type")
		}
		inverse := b.emit.Emit(ir.OpNot, ir.Bool, x)
		return b.shortCircuit(inverse, inverse, e.Right)
	}
	return b.binaryOperands(e, x, name)
}

func (b *body) inExpression(e *ast.BinaryExpression) *ir.Value {
	if a, ok := types.GetUnderlyingType(b.info.GetResolvedType(e.Right)).(*types.ArrayType); ok {
		if _, callable := types.GetUnderlyingType(a.ElementType).(*types.FunctionPointerType); callable {
			return b.membership(e, b.assignedValue(e.Left, b.valueType(e.Left, a.ElementType)))
		}
	}
	return b.membership(e, b.expr(e.Left))
}

func (b *body) coalesce(e *ast.BinaryExpression, x *ir.Value) *ir.Value {
	if x.Type == ir.Variant {
		return b.shortCircuit(b.intrinsicCall(e, "variant.truthy", ir.Bool, x), x, e.Right)
	}
	if d := b.definition(x.Type); d.Kind == ir.ArrayType && d.Len < 0 {
		skip := b.emit.Emit(ir.OpNe, ir.Bool, x, b.emit.Const(x.Type, nil))
		return b.shortCircuit(skip, b.convert(e, x, b.resolved(e)), e.Right)
	}
	if x.Type != ir.String && !numeric(x.Type) && x.Type != ir.Bool && !b.objectType(x.Type) {
		return b.unsupported(e, "coalesce operand type")
	}
	skip := b.emit.Emit(ir.OpNe, ir.Bool, x, b.zero(x.Type))
	return b.shortCircuit(skip, b.convert(e, x, b.resolved(e)), e.Right)
}

func (b *body) binaryOperands(e *ast.BinaryExpression, x *ir.Value, name string) *ir.Value {
	op, ok := operators[name]
	if !ok {
		return b.unsupported(e, "binary operator")
	}
	if x.Type == ir.Bool && op == ir.OpAnd {
		return b.shortCircuit(b.emit.Emit(ir.OpNot, ir.Bool, x), x, e.Right)
	}
	if x.Type == ir.Bool && op == ir.OpOr {
		return b.shortCircuit(x, x, e.Right)
	}
	if isNilLiteral(e.Right) && x.Type == ir.Variant {
		return b.operation(e, op, x, b.intrinsicCall(e.Right, "variant.nil", ir.Variant))
	}
	if isNilLiteral(e.Right) && (b.objectType(x.Type) || x.Type == ir.Exception || b.definition(x.Type).Kind == ir.FunctionType) {
		return b.operation(e, op, x, b.zero(x.Type))
	}
	if b.definition(x.Type).Kind == ir.SetType {
		return b.operation(e, op, x, b.assignedValue(e.Right, x.Type))
	}
	if b.definition(x.Type).Kind == ir.ArrayType {
		x = b.savedOperand(x, e.Right)
	}
	return b.operation(e, op, x, b.expr(e.Right))
}

func (b *body) operation(node ast.Node, op ir.Op, x, y *ir.Value) *ir.Value {
	if b.objectType(x.Type) && b.objectType(y.Type) && x.Type != y.Type && (op == ir.OpEq || op == ir.OpNe) {
		v := b.intrinsicCall(node, "object.equal", ir.Bool, x, y)
		if op == ir.OpNe {
			return b.emit.Emit(ir.OpNot, ir.Bool, v)
		}
		return v
	}
	if b.definition(x.Type).Kind == ir.SetType && x.Type == y.Type && op != ir.OpEq && op != ir.OpNe {
		ret := x.Type
		if op == ir.OpLe || op == ir.OpGe {
			ret = ir.Bool
		}
		return b.intrinsicCall(node, "set."+op.String(), ret, x, y)
	}
	return b.valueOperation(node, op, x, y)
}

func (b *body) valueOperation(node ast.Node, op ir.Op, x, y *ir.Value) *ir.Value {
	if v := b.enumBitwise(node, op, x, y); v != nil {
		return v
	}
	if op == ir.OpAdd && b.definition(x.Type).Kind == ir.ArrayType {
		return b.arrayPlus(node, x, y)
	}
	if x.Type == ir.Variant || y.Type == ir.Variant {
		ret := ir.Variant
		if op >= ir.OpEq && op <= ir.OpGe {
			ret = ir.Bool
		}
		return b.scalarIntrinsic(node, "variant."+op.String(), ret, x, y)
	}
	return b.scalarOperation(node, op, x, y)
}

func (b *body) scalarOperation(node ast.Node, op ir.Op, x, y *ir.Value) *ir.Value {
	if numeric(x.Type) && numeric(y.Type) && (x.Type != y.Type || op == ir.OpDiv) {
		x = b.convert(node, x, ir.Float)
		y = b.convert(node, y, ir.Float)
	}
	if op == ir.OpMod && x.Type == ir.Float && y.Type == ir.Float {
		return b.intrinsicCall(node, "float.mod", ir.Float, x, y)
	}
	result := b.module.BinaryResult(op, x.Type)
	if x.Type != y.Type || result == ir.Invalid {
		return b.unsupported(node, "operator operand types")
	}
	return b.emit.EmitAt(node.Pos(), op, result, x, y)
}

func (b *body) shortCircuit(skip, x *ir.Value, right ast.Expression) *ir.Value {
	rhs, join := b.fn.AddBlock("rhs"), b.fn.AddBlock("logic.end")
	first := ir.Input{From: b.block, Value: x}
	if b.managed(x.Type) {
		short := b.fn.AddBlock("logic.short")
		b.emit.Branch(skip, short, rhs)
		b.enter(short)
		b.acquire(x)
		first.From = b.block
		b.emit.Jump(join)
	} else {
		b.emit.Branch(skip, join, rhs)
	}
	b.enter(rhs)
	done := b.temporaries()
	y := b.convert(right, b.expr(right), x.Type)
	if b.managed(y.Type) {
		b.acquire(y)
	}
	done()
	last := ir.Input{From: b.block, Value: y}
	b.emit.Jump(join)
	b.enter(join)
	return b.returned(b.emit.Phi(x.Type, first, last).Result)
}

func (b *body) choice(e *ast.IfExpression) *ir.Value {
	t := b.resolved(e)
	if t == ir.Void {
		return b.unsupported(e, "void conditional")
	}
	cond := b.condition(e.Condition)
	yes, no, join := b.fn.AddBlock("then"), b.fn.AddBlock("else"), b.fn.AddBlock("choice.end")
	b.emit.Branch(cond, yes, no)
	arm := func(block *ir.Block, expr ast.Expression) ir.Input {
		b.enter(block)
		done := b.temporaries()
		var v *ir.Value
		if expr == nil {
			v = b.zero(t)
		} else {
			v = b.contextualValue(expr, t)
		}
		if b.managed(t) || b.ownedInline(t) {
			b.acquire(v)
		}
		done()
		b.emit.Jump(join)
		return ir.Input{From: b.block, Value: v}
	}
	left, right := arm(yes, e.Consequence), arm(no, e.Alternative)
	b.enter(join)
	return b.returned(b.emit.Phi(t, left, right).Result)
}
