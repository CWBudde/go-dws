package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) staticMember(site, object ast.Expression, member *ast.Identifier, key string, args []ast.Expression) (*ir.Value, bool) {
	if rec, ok := b.info.GetResolvedType(object).(*types.RecordMetaType); ok && rec.RecordType != nil {
		t := b.recordType(object, rec.RecordType)
		return b.objectMember(site, member, b.temporary(b.zero(t)), key, args), true
	}
	if id, ok := object.(*ast.Identifier); ok {
		if getter, found := b.info.UnitRoutine(id); found && getter != nil && getter.IsExternalProperty && b.info.IsImplicitCall(id) {
			if getter.ExternalName == "JSON" && key == "parse" && len(args) == 1 {
				return b.intrinsicCall(site, "variant.jsonparse", ir.Variant, b.expr(args[0])), true
			}
			return b.unsupported(site, "external property"), true
		}
		if b.info.IsDefaultNamespace(id) && (key == "print" || key == "println") {
			return b.builtin(site, key, args), true
		}
	}
	return nil, false
}

func (b *body) findMethod(site ast.Expression, id ir.Type, key string) *method {
	binding, bound := b.info.GetOverload(site)
	if bound && binding.Declaration != nil {
		if m := b.owners[binding.Declaration]; m != nil && m.name == key {
			return m
		}
	}
	for t := id; t != ir.Invalid; t = b.definition(t).Parent {
		var match *method
		for _, m := range b.members[t] {
			if m.name != key {
				continue
			}
			if bound && binding.Signature != nil && !b.signatureMatches(site, m, binding.Signature) {
				continue
			}
			if match != nil {
				b.unsupported(site, "ambiguous method")
				return nil
			}
			match = m
		}
		if match != nil {
			return match
		}
	}
	return nil
}

func (b *body) signatureMatches(site ast.Node, m *method, sig *types.FunctionType) bool {
	if len(sig.Parameters)+1 != len(m.fn.Params) {
		return false
	}
	for i, t := range sig.Parameters {
		typ := b.valueType(site, t)
		if i < len(sig.VarParams) && sig.VarParams[i] {
			typ = b.address(typ)
		}
		if m.fn.Params[i+1].Type != typ {
			return false
		}
	}
	return true
}

func (b *body) implicitMember(site ast.Expression, id *ast.Identifier, key string, args []ast.Expression) (*ir.Value, bool) {
	if key == "self" {
		return b.receiver, true
	}
	t := b.receiverID(b.receiver)
	if _, shared := b.sharedField(t, key); shared || b.property(t, key) != nil || classBuiltin(key) || b.findMethod(site, t, key) != nil || b.hasField(b.receiver, key) {
		return b.objectMember(site, id, b.receiver, key, args), true
	}
	return nil, false
}

func (b *body) hasField(x *ir.Value, key string) bool {
	for d := b.receiverType(x); ; d = b.definition(d.Parent) {
		for _, f := range d.Fields {
			if ident.Equal(f.Name, key) {
				return true
			}
		}
		if d.Parent == ir.Invalid {
			break
		}
	}
	return false
}

func (b *body) objectMember(site ast.Expression, member *ast.Identifier, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	t := b.receiverID(x)
	if p := b.property(t, key); p != nil {
		return b.readMemberProperty(site, x, p, args)
	}
	if key == "classname" && len(args) == 0 && b.builtinClassName(site, x) {
		return b.intrinsicCall(member, "object.classname", ir.String, x)
	}
	m := b.findMethod(site, t, key)
	if b.definition(t).Kind == ir.ClassType && constructorCall(m, key) {
		ref := b.runtimeClass(member, x)
		return b.allocateInstance(site, t, key, args, ref)
	}
	if m != nil {
		return b.methodCall(site, member, x, m, args, true)
	}
	switch key {
	case "classname", "tostring":
		return b.intrinsicCall(member, "object.classname", ir.String, x)
	case "free", "destroy":
		return b.intrinsicCall(member, "object.free", ir.Void, x)
	case "classtype", "classparent", "inheritsfrom":
		return b.classBuiltinCall(member, x, key, args)
	}
	return b.readMemberField(site, member, x, key, args)
}

func (b *body) readMemberProperty(site ast.Expression, x *ir.Value, p *property, args []ast.Expression) *ir.Value {
	if b.definition(p.typ).Kind == ir.FunctionType && len(p.indices) == 0 && (args != nil || b.info.IsImplicitCall(site)) {
		return b.callback(site, b.readProperty(site, x, p, nil), args)
	}
	return b.readProperty(site, x, p, args)
}

func (b *body) readMemberField(site ast.Expression, member *ast.Identifier, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	addr, field := b.fieldAddress(member, x, key)
	if b.definition(field).Kind == ir.FunctionType && (args != nil || b.info.IsImplicitCall(site)) {
		return b.callback(site, b.emit.Emit(ir.OpLoad, field, addr), args)
	}
	if len(args) != 0 {
		return b.unsupported(site, "object method")
	}
	return b.emit.Emit(ir.OpLoad, field, addr)
}

func (b *body) methodCall(site ast.Expression, at ast.Node, x *ir.Value, m *method, args []ast.Expression, dispatch bool) *ir.Value {
	// Explicit destruction must mark the object as destroyed before a
	// later release can run the finalizer again. An inherited call stays
	// inside that destruction and calls the parent implementation directly.
	if dispatch && m.decl != nil && m.decl.IsDestructor {
		return b.intrinsicCall(at, "object.free", ir.Void, x)
	}
	actual := []*ir.Value{b.methodReceiver(at, x, m)}
	if len(args) > 0 {
		b.keepAlive(actual[0])
	}
	if m.decl != nil {
		actual = append(actual, b.arguments(site, m.decl, m.fn.Params[1:], args)...)
	} else {
		if len(args)+1 != len(m.fn.Params) {
			return b.unsupported(site, "interface arguments")
		}
		for i, arg := range args {
			want := m.fn.Params[i+1].Type
			if b.definition(want).Kind == ir.AddressType {
				actual = append(actual, b.referenceArgument(arg))
			} else {
				v := b.assignedValue(arg, want)
				if i+1 < len(args) {
					v = b.savedArgument(v)
				}
				actual = append(actual, v)
			}
		}
	}
	if b.err != nil {
		return &ir.Value{}
	}
	return b.dispatchMethod(at, m, actual, dispatch)
}
func (b *body) dispatchMethod(at ast.Node, m *method, actual []*ir.Value, dispatch bool) *ir.Value {
	if !dispatch || !m.virtual {
		if dispatch && at != b.accessorName && !m.decl.IsConstructor {
			// Arguments have already been evaluated. Virtual calls perform
			// this check as part of method resolution.
			b.checkReceiver(at, actual[0], true)
		}
		return b.invoke(at, m.fn, actual)
	}
	op := ir.OpVirtualCall
	if b.definition(m.owner).Kind == ir.InterfaceType {
		op = ir.OpInterfaceCall
	}
	if v := b.emit.DispatchAt(at.Pos(), op, m.fn, 0, actual...); v != nil {
		return b.returned(v)
	}
	return &ir.Value{Type: ir.Void}
}

// Direct methods can run on nil until they need Self. Ordinary property
// reads require a live instance even if the getter ignores Self.
func (b *body) checkReceiver(at ast.Node, x *ir.Value, allowNil bool) {
	if b.browser != nil && (b.browser.Release || b.browser.Classes[x.Type] != nil) {
		return
	}
	if b.definition(x.Type).Kind != ir.ClassType {
		return
	}
	if member, ok := at.(*ast.MemberAccessExpression); ok {
		at = member.Member
	}
	b.intrinsicCall(at, "object.check", ir.Void, x, b.emit.Const(ir.Bool, allowNil))
}

func (b *body) inherited(e *ast.InheritedExpression) *ir.Value {
	if v, ok := b.inheritedHelper(e); ok {
		return v
	}
	if b.method == nil {
		return b.unsupported(e, "inherited outside method")
	}
	key := b.method.name
	if e.Method != nil {
		key = ident.Normalize(e.Method.Value)
	}
	parent := b.definition(b.method.owner).Parent
	if p := b.property(parent, key); p != nil {
		return b.readProperty(e, b.receiver, p, e.Arguments)
	}
	m := b.findMethod(e, parent, key)
	if m == nil {
		if key == "classname" && len(e.Arguments) == 0 {
			return b.intrinsicCall(e, "object.classname", ir.String, b.receiver)
		}
		if (key == "destroy" || key == "create") && len(e.Arguments) == 0 {
			return &ir.Value{Type: ir.Void}
		}
		return b.unsupported(e, "inherited method")
	}
	args := e.Arguments
	if e.Method == nil && !e.IsCall {
		for _, param := range b.method.decl.Parameters {
			args = append(args, param.Name)
		}
	}
	return b.methodCall(e, e, b.receiver, m, args, false)
}

func (b *body) objectTest(site, left ast.Expression, target ast.Node) *ir.Value {
	if target == nil {
		return b.unsupported(site, "dynamic type test")
	}
	t := b.resolved(target)
	if d := b.definition(t); d.Kind == ir.ClassRefType {
		t = d.Elem
	}
	x := b.expr(left)
	if _, ok := site.(*ast.ImplementsExpression); ok {
		return b.intrinsicCall(site, "object.implements", ir.Bool, x, b.emit.Const(ir.Int, int64(t)))
	}
	return b.intrinsicCall(site, "object.is", ir.Bool, x, b.emit.Const(ir.Int, int64(t)))
}
