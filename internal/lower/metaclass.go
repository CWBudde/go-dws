package lower

import (
	"fmt"
	"maps"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Each class has one matching class reference type. Aliases preserve the
// underlying class identity, including distinct private types in units.
func (p *program) classRef(class ir.Type) ir.Type {
	return p.collection(ir.ClassRefType, ir.Invalid, class)
}

func (p *program) metaType(node ast.Node, meta *types.ClassOfType) ir.Type {
	if meta.ClassType == nil {
		p.unsupported(node, "unresolved class reference")
		return ir.Invalid
	}
	return p.classRef(p.classType(node, meta.ClassType))
}

// Storage lookup runs first. A bare function returning a class reference
// must still execute the call, so require a checked type name or alias.
func (b *body) classLiteral(id *ast.Identifier) (*ir.Value, bool) {
	meta, ok := types.GetUnderlyingType(b.info.GetResolvedType(id)).(*types.ClassOfType)
	if !ok || meta.ClassType == nil || b.info.IsImplicitCall(id) {
		return nil, false
	}
	key := ident.Normalize(id.Value)
	if !ident.Equal(meta.ClassType.Name, key) && !ident.HasSuffix(meta.ClassType.Name, "."+key) &&
		key != "tclass" && b.aliases[key] == ir.Invalid {
		return nil, false
	}
	return b.emit.EmitAt(id.Pos(), ir.OpClassRef, b.metaType(id, meta)), true
}

func (b *body) methodSelfType(owner ir.Type, d *ast.FunctionDecl) ir.Type {
	if d.IsClassMethod && !d.IsConstructor && b.definition(owner).Kind == ir.ClassType {
		return b.classRef(owner)
	}
	return b.selfType(owner)
}

// A property implemented by class accessors also accepts type receivers,
// even when its own declaration omits the class keyword.
func (b *body) propertySelfType(p *property) ir.Type {
	if b.definition(p.owner).Kind == ir.ClassType && (p.classProperty || b.classAccessor(p)) {
		return b.classRef(p.owner)
	}
	return b.selfType(p.owner)
}

func (b *body) classAccessor(p *property) bool {
	for _, name := range []string{p.getter, p.setter} {
		if name == "" {
			continue
		}
		key := ident.Normalize(name)
		if _, ok := b.sharedField(p.owner, key); ok {
			return true
		}
		for owner := p.owner; owner != ir.Invalid; owner = b.definition(owner).Parent {
			for _, m := range b.members[owner] {
				if m.name == key && b.definition(m.fn.Params[0].Type).Kind == ir.ClassRefType {
					return true
				}
			}
		}
	}
	return false
}

func (b *body) propertyReceiver(p *property, x *ir.Value) *ir.Value {
	return b.adaptReceiver(p.name, x, b.propertySelfType(p))
}

func (b *body) methodReceiver(site ast.Node, x *ir.Value, m *method) *ir.Value {
	if m.decl != nil && m.decl.IsStatic && b.definition(m.fn.Params[0].Type).Kind == ir.ClassRefType {
		return b.emit.EmitAt(site.Pos(), ir.OpClassRef, m.fn.Params[0].Type)
	}
	return b.adaptReceiver(site, x, m.fn.Params[0].Type)
}

func (b *body) adaptReceiver(site ast.Node, x *ir.Value, want ir.Type) *ir.Value {
	if b.definition(want).Kind == ir.ClassRefType && b.definition(x.Type).Kind == ir.ClassType {
		x = b.emit.EmitAt(site.Pos(), ir.OpClassRef, b.classRef(x.Type), x)
	}
	return b.convert(site, x, want)
}

func classBuiltin(key string) bool {
	switch key {
	case "classname", "classtype", "classparent", "inheritsfrom", "free", "destroy":
		return true
	}
	return false
}

// An instance determines the actual receiver of a class method. A class
// reference already carries this identity, even after an upcast.
func (b *body) runtimeClass(site ast.Node, x *ir.Value) *ir.Value {
	switch b.definition(x.Type).Kind {
	case ir.ClassRefType:
		return x
	case ir.ClassType:
		return b.emit.EmitAt(site.Pos(), ir.OpClassRef, b.classRef(x.Type), x)
	default:
		return b.unsupported(site, "class receiver")
	}
}

func (b *body) classBuiltinCall(site *ast.Identifier, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	ref := b.runtimeClass(site, x)
	switch key {
	case "classtype":
		return ref
	case "classparent":
		root := b.receiverID(ref)
		for parent := b.definition(root).Parent; parent != ir.Invalid; parent = b.definition(root).Parent {
			root = parent
		}
		return b.intrinsicCall(site, "object.classparent", b.classRef(root), ref)
	case "inheritsfrom":
		if len(args) == 1 {
			return b.intrinsicCall(site, "object.inheritsfrom", ir.Bool, ref, b.expr(args[0]))
		}
	}
	return b.unsupported(site, "class operation")
}

func constructorCall(m *method, key string) bool {
	if m == nil {
		return key == "create"
	}
	return m.decl != nil && m.decl.IsConstructor
}

func (b *body) defaultConstructor(class ir.Type) string {
	for owner := class; owner != ir.Invalid; owner = b.definition(owner).Parent {
		for _, m := range b.members[owner] {
			if m.decl != nil && m.decl.IsConstructor && m.decl.IsDefault {
				return m.name
			}
		}
	}
	return "create"
}

// The operand of new can be a class name, a variable or a parenthesized
// expression returning a class reference. Evaluate the latter exactly once.
func (b *body) construct(site ast.Expression, class ir.Type, key string, args []ast.Expression) *ir.Value {
	var ref *ir.Value
	if e, ok := site.(*ast.NewExpression); ok {
		if v, found := b.namedFactory(e); found {
			return v
		}
		if e.Operand != nil {
			ref = b.expr(e.Operand)
		} else if e.ClassName != nil {
			if s, found := b.lookup(e.ClassName); found && b.definition(s.typ).Kind == ir.ClassRefType {
				ref = b.emit.Emit(ir.OpLoad, s.typ, b.addr(s))
			}
		}
		if binding, ok := b.info.GetOverload(site); ok && binding.Method != nil && binding.Method.IsConstructor && binding.Signature.Name != "" {
			key = ident.Normalize(binding.Signature.Name)
		} else if !e.ConstructorPos.IsValid() {
			key = b.defaultConstructor(class)
		}
	}
	return b.allocateInstance(site, class, key, args, ref)
}

func (b *body) allocateInstance(site ast.Expression, class ir.Type, key string, args []ast.Expression, ref *ir.Value) *ir.Value {
	if b.definition(class).Kind != ir.ClassType {
		return b.unsupported(site, "constructor type")
	}
	m := b.findMethod(site, class, key)
	if b.browser != nil && b.browser.Classes[class] != nil && b.nativeConstructor(class, m) {
		return b.pageConstruct(site, class, m, args)
	}
	var operands []*ir.Value
	if ref != nil {
		ref = b.convert(site, ref, b.classRef(class))
		b.checkAbstractReference(site, class, ref)
		operands = append(operands, ref)
	}
	x := b.emit.EmitAt(site.Pos(), ir.OpNew, class, operands...)
	b.acquire(x)
	b.returned(x)
	if ref == nil || b.browser != nil && b.browser.Classes[class] != nil {
		b.initializeFields(x)
	} else {
		b.emit.DispatchAt(site.Pos(), ir.OpVirtualCall, b.initializerMethod(class), 0, x)
	}
	if m == nil {
		if key == "create" && len(args) == 0 {
			return x
		}
		return b.unsupported(site, "constructor")
	}
	if m.decl == nil || !m.decl.IsConstructor {
		return b.unsupported(site, "constructor target")
	}
	b.methodCall(site, site, x, m, args, ref != nil)
	return x
}

// Compare the already evaluated reference with the exact abstract targets
// assignable to its static view. A subclass of an abstract class can be
// concrete. Reject before allocating storage or running field initializers.
func (b *body) checkAbstractReference(site ast.Expression, class ir.Type, ref *ir.Value) {
	var reject *ir.Value
	for _, target := range b.abstractClasses {
		for owner := target; owner != nil; owner = owner.Parent {
			if b.classes[owner] != class {
				continue
			}
			literal := b.emit.Emit(ir.OpClassRef, b.classRef(b.classType(site, target)))
			match := b.operation(site, ir.OpEq, ref, literal)
			if reject == nil {
				reject = match
			} else {
				reject = b.emit.Emit(ir.OpOr, ir.Bool, reject, match)
			}
			break
		}
	}
	if reject == nil {
		return
	}
	fail, pass := b.fn.AddBlock("abstract"), b.fn.AddBlock("construct")
	b.emit.Branch(reject, fail, pass)
	b.enter(fail)
	pos := site.Pos()
	msg := fmt.Sprintf("%s [line: %d, column: %d]", errors.AbstractClassMessage, pos.Line, pos.Column)
	b.emit.Throw(b.intrinsicCall(site, "exception.create", ir.Exception, b.emit.Const(ir.String, "Exception"), b.emit.Const(ir.String, msg)))
	b.enter(pass)
}

// A built-in class name such as TObject has no local type declaration.
// The call's checked result must name the same class before it can be a cast.
func (b *body) classCast(site ast.Expression, key string, args []ast.Expression) (*ir.Value, bool) {
	if len(args) != 1 {
		return nil, false
	}
	switch t := types.GetUnderlyingType(b.info.GetResolvedType(site)).(type) {
	case *types.ClassType:
		if ident.Equal(t.Name, key) {
			return b.assignedValue(args[0], b.valueType(site, t)), true
		}
	case *types.ClassOfType:
		if key == "tclass" {
			return b.assignedValue(args[0], b.metaType(site, t)), true
		}
	}
	return nil, false
}

// A checked cast may fail at runtime even when the static classes are
// siblings. Upcast to their shared base before the checked downcast.
func (b *body) objectCastOperand(site ast.Node, x *ir.Value, want ir.Type) *ir.Value {
	from, to := b.definition(x.Type), b.definition(want)
	if from.Kind != to.Kind || (from.Kind != ir.ClassRefType && from.Kind != ir.ClassType) {
		return x
	}
	src, dst := x.Type, want
	if from.Kind == ir.ClassRefType {
		src, dst = from.Elem, to.Elem
	}
	for a := src; a != ir.Invalid; a = b.definition(a).Parent {
		for c := dst; c != ir.Invalid; c = b.definition(c).Parent {
			if a != c {
				continue
			}
			if a == src || a == dst {
				return x
			}
			if from.Kind == ir.ClassRefType {
				a = b.classRef(a)
			}
			return b.emit.Emit(ir.OpConvert, a, x)
		}
	}
	return b.unsupported(site, "unrelated classes")
}

// The parser represents T.Create(...) as a NewExpression. An overloaded
// class procedure with this name can win ordinary overload resolution.
func (b *body) namedFactory(e *ast.NewExpression) (*ir.Value, bool) {
	binding, ok := b.info.GetOverload(e)
	if !ok || binding.Declaration == nil || binding.Declaration.IsConstructor {
		return nil, false
	}
	m := b.owners[binding.Declaration]
	if m == nil || !m.decl.IsClassMethod {
		return nil, false
	}
	owner := m.owner
	if e.ClassName != nil {
		if class := b.aliases[ident.Normalize(e.ClassName.Value)]; b.definition(class).Kind == ir.ClassType {
			owner = class
		}
	}
	ref := b.emit.Emit(ir.OpClassRef, b.classRef(owner))
	return b.methodCall(e, e, ref, m, e.Arguments, true), true
}

// A class reference cannot invoke an instance overload of ClassName.
// When a user overload takes arguments the original zero-argument builtin
// remains visible, unless the checker selected a defaulted overload.
func (b *body) builtinClassName(site ast.Expression, x *ir.Value) bool {
	if _, bound := b.info.GetOverload(site); bound {
		return false
	}
	classReceiver := b.definition(x.Type).Kind == ir.ClassRefType
	for owner := b.receiverID(x); owner != ir.Invalid; owner = b.definition(owner).Parent {
		for _, m := range b.members[owner] {
			if m.name == "classname" && len(m.fn.Params) == 1 && (!classReceiver || b.definition(m.fn.Params[0].Type).Kind == ir.ClassRefType) {
				return false
			}
		}
	}
	return true
}

// Keep virtual class methods separate from instance and interface slots.
func (p *program) matchReceiver(sig, target *method) bool {
	isClass := p.definition(sig.fn.Params[0].Type).Kind == ir.ClassRefType
	return isClass == (p.definition(target.fn.Params[0].Type).Kind == ir.ClassRefType)
}

func (b *body) qualifiedClass(site ast.Expression, member *ast.Identifier, args []ast.Expression) (*ir.Value, bool) {
	switch t := types.GetUnderlyingType(b.info.GetResolvedType(site)).(type) {
	case *types.ClassOfType:
		if len(args) == 0 && t.ClassType != nil && ident.Equal(member.Value, t.ClassType.Name) {
			return b.emit.EmitAt(member.Pos(), ir.OpClassRef, b.metaType(site, t)), true
		}
	case *types.ClassType:
		if len(args) == 1 && ident.Equal(member.Value, t.Name) {
			return b.assignedValue(args[0], b.valueType(site, t)), true
		}
	}
	return nil, false
}

// A named metaclass cast must report the spelling of the target alias.
// Keep this diagnostic-specific type local to the checked cast, then use
// the canonical type for all subsequent storage and call boundaries.
func (b *body) checkedCast(e *ast.AsExpression) *ir.Value {
	x, t := b.expr(e.Left), b.resolved(e)
	if d := b.definition(t); d.Kind == ir.ClassRefType && x.Type != t && e.TargetType != nil {
		d.Name = e.TargetType.String()
		x = b.convert(e, x, b.module.AddType(d))
	}
	return b.convert(e, x, t)
}

// On instance access, check the receiver at the property use site before
// passing the class reference to the synthesized accessor.
func (b *body) propertyAt(site ast.Expression, p *property, x *ir.Value) *ir.Value {
	if b.definition(x.Type).Kind != ir.ClassType || b.definition(b.propertySelfType(p)).Kind != ir.ClassRefType {
		return x
	}
	if member, ok := site.(*ast.MemberAccessExpression); ok {
		site = member.Member
	}
	return b.runtimeClass(site, x)
}

func (b *body) memberScope(owner ir.Type, receiver *ir.Value) func() {
	prev, vars := b.receiver, b.vars
	b.receiver, b.vars = receiver, maps.Clone(vars)
	b.bindShared(owner)
	return func() { b.receiver, b.vars = prev, vars }
}

func (b *body) bindShared(owner ir.Type) {
	for key := range b.shared {
		if s, ok := b.sharedField(owner, key.name); ok {
			b.vars[key.name] = s
		}
	}
}

// Dynamic allocation needs the runtime class's field initializers even
// when the constructor is inherited or implicit. The private virtual slot
// is separate from the constructor, so initialization happens exactly once.
func (b *body) initializerMethod(class ir.Type) *ir.Function {
	const name = "$initialize"
	for _, m := range b.members[class] {
		if m.name == name {
			return m.fn
		}
	}
	fn := b.module.AddFunction(name+"."+b.definition(class).Name, ir.Void)
	self := fn.AddParam("Self", class)
	b.members[class] = append(b.members[class], &method{name: name, owner: class, fn: fn, virtual: true})
	f := b.body(fn, b)
	f.initializeFields(self)
	f.finish()
	return fn
}
