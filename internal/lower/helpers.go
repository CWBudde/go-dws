package lower

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Helpers are statically bound routines, not new runtime types. Keep their
// declarations distinct even when two aliases share the same IR layout.
type helpers struct {
	helperBodies map[*ast.FunctionDecl]*ast.FunctionDecl
	helperOwners map[*ir.Function]*helper
	helperList   []*helper
}

type helper struct {
	target           types.Type
	decl             *ast.HelperDecl
	methods          map[string][]*ast.FunctionDecl
	fields           map[string]storage
	properties       map[string]*ast.PropertyDecl
	accessors        map[*ast.PropertyDecl]*property
	unit             string
	id               ir.Type
	active, exported bool
}

func (b *body) prepareHelper(d *ast.HelperDecl) {
	if b.helperBodies == nil {
		b.helperBodies = make(map[*ast.FunctionDecl]*ast.FunctionDecl)
		b.helperOwners = make(map[*ir.Function]*helper)
	}
	h := &helper{
		decl: d, unit: b.helperUnit, exported: b.publicHelpers[d],
		target: b.info.GetResolvedType(d.ForType), id: b.resolved(d.ForType),
		methods:    make(map[string][]*ast.FunctionDecl),
		fields:     make(map[string]storage),
		properties: make(map[string]*ast.PropertyDecl),
	}
	for _, m := range d.Methods {
		key := ident.Normalize(m.Name.Value)
		h.methods[key] = append(h.methods[key], m)
		if m.Body != nil {
			b.helperBodies[m] = m
		}
	}
	for _, p := range d.Properties {
		h.properties[ident.Normalize(p.Name.Value)] = p
	}
	b.helperList = append(b.helperList, h)
}

func (b *body) namedHelper(name string) *helper {
	var imported *helper
	for _, h := range b.helperList {
		if b.helperVisible(h) && h.decl != nil && ident.Equal(h.decl.Name.Value, name) {
			if h.unit == b.helperUnit {
				return h
			}
			imported = h
		}
	}
	return imported
}

func sameHelperMethod(x, y *ast.FunctionDecl) bool {
	if x.IsClassMethod != y.IsClassMethod || len(x.Parameters) != len(y.Parameters) {
		return false
	}
	for i, p := range x.Parameters {
		other := y.Parameters[i]
		if p.ByRef != other.ByRef || !ident.Equal(p.Type.String(), other.Type.String()) {
			return false
		}
	}
	return true
}

func (b *body) attachHelper(d *ast.FunctionDecl) bool {
	if d.ClassName == nil {
		if !d.IsHelper {
			return false
		}
		b.functionHelper(d)
		return true
	}
	h := b.namedHelper(d.ClassName.Value)
	if h == nil {
		return false
	}
	for _, m := range h.methods[ident.Normalize(d.Name.Value)] {
		if b.helperBodies[m] == nil && sameHelperMethod(m, d) {
			b.helperBodies[m] = d
			return true
		}
	}
	b.unsupported(d, "helper implementation")
	return true
}

// A function helper also remains callable under its ordinary routine name.
// Its existing first parameter supplies Self, including any var semantics.
func (b *body) functionHelper(d *ast.FunctionDecl) {
	if len(d.Parameters) == 0 || d.Body == nil || d.PreConditions != nil || d.PostConditions != nil {
		b.unsupported(d, "function helper")
		return
	}
	name := ident.Normalize(d.Name.Value)
	key := name
	if d.HelperName != nil {
		key = ident.Normalize(d.HelperName.Value)
	}
	ret := ir.Void
	if d.ReturnType != nil {
		ret = b.resolved(d.ReturnType)
	}
	fn := b.module.AddFunction(d.Name.Value, ret)
	b.parameters(fn, d)
	b.routines[d] = fn
	b.names[name] = append(b.names[name], d)
	target := d.Parameters[0].Type
	h := &helper{
		unit: b.helperUnit, exported: b.publicHelpers[d], active: true,
		target: b.info.GetResolvedType(target), id: b.resolved(target),
		methods: map[string][]*ast.FunctionDecl{key: {d}},
	}
	b.helperList = append(b.helperList, h)
}

func (b *body) helperDeclaration(d *ast.HelperDecl) {
	h := b.namedHelper(d.Name.Value)
	if h == nil || h.decl != d || d.ParentHelper != nil {
		b.unsupported(d, "helper declaration")
		return
	}
	h.active = true
	for _, c := range d.ClassConsts {
		b.helperField(h, c.Name, c.Type, c.Value)
	}
	for _, v := range d.ClassVars {
		b.helperField(h, v.Name, v.Type, v.InitValue)
	}
	b.helperSignatures(h)
	h.accessors = make(map[*ast.PropertyDecl]*property)
	for _, decl := range d.Properties {
		p := &property{helper: h, name: decl.Name, read: decl.ReadSpec, write: decl.WriteStmt, owner: h.id, typ: b.helperFieldType(decl.Type), indices: decl.IndexParams, classProperty: decl.IsClassProperty}
		for _, index := range decl.IndexParams {
			p.indexTypes = append(p.indexTypes, b.helperFieldType(index.Type))
		}
		if name, ok := decl.ReadSpec.(*ast.Identifier); ok {
			p.read, p.getter = nil, name.Value
		}
		if name, ok := decl.WriteSpec.(*ast.Identifier); ok {
			p.setter = name.Value
		}
		h.accessors[decl] = p
	}
	for _, m := range d.Methods {
		if m.Body != nil && b.err == nil {
			b.helperRoutine(m)
		}
	}
}

func (b *body) helperSignatures(h *helper) {
	// Install signatures before lowering any bodies, including those defined
	// separately. The implementation carries the checked parameter types.
	for _, m := range h.decl.Methods {
		impl := b.helperBodies[m]
		if impl == nil || impl.Body == nil || impl.PreConditions != nil || impl.PostConditions != nil {
			b.unsupported(m, "helper body")
			return
		}
		ret := ir.Void
		if impl.ReturnType != nil {
			ret = b.resolved(impl.ReturnType)
		}
		fn := b.module.AddFunction(h.decl.Name.Value+"."+m.Name.Value, ret)
		if !m.IsClassMethod {
			fn.AddParam("Self", h.id)
		} else if !m.IsStatic && b.definition(h.id).Kind == ir.ClassType {
			fn.AddParam("Self", b.classRef(h.id))
		}
		b.parameters(fn, impl)
		b.helperOwners[fn] = h
		b.routines[m], b.routines[impl] = fn, fn
		b.compileDefaults(m, fn)
	}
}

// The analyzer resolves helper class fields by name, leaving their type
// expression unannotated. Reuse the checked alias table or a primitive.
func (b *body) helperFieldType(t ast.TypeExpression) ir.Type {
	if b.info.GetResolvedType(t) != nil {
		return b.resolved(t)
	}
	id, ok := b.aliases[ident.Normalize(t.String())]
	if !ok {
		typ, err := types.TypeFromString(t.String())
		if err != nil {
			b.unsupported(t, "helper field type")
			return ir.Invalid
		}
		id = b.valueType(t, typ)
	}
	return id
}

func (b *body) helperInitial(t ast.TypeExpression, init ast.Expression) *ir.Value {
	if t == nil {
		return b.expr(init)
	}
	id := b.helperFieldType(t)
	if init == nil {
		return b.zero(id)
	}
	return b.assignedValue(init, id)
}

func (b *body) helperField(h *helper, name *ast.Identifier, t ast.TypeExpression, init ast.Expression) {
	v := b.helperInitial(t, init)
	if b.err != nil {
		return
	}
	s := storage{global: b.module.AddGlobal(h.decl.Name.Value+"."+name.Value, v.Type), typ: v.Type}
	h.fields[ident.Normalize(name.Value)] = s
	b.storeStatic(s, v)
}

func (b *body) helperRoutine(d *ast.FunctionDecl) bool {
	fn := b.routines[d]
	h := b.helperOwners[fn]
	if h == nil {
		return false
	}
	f := b.body(fn, b)
	maps.Copy(f.vars, h.fields)
	if len(fn.Params) > len(d.Parameters) {
		f.receiver = fn.Params[0]
	}
	f.bindParameters(d)
	if fn.Return != ir.Void {
		f.result = f.declare("Result", f.zero(fn.Return))
	}
	f.statements(d.Body.Statements)
	f.finish()
	return true
}

func (h *helper) has(key string) bool {
	_, field := h.fields[key]
	return h.active && (field || len(h.methods[key]) != 0 || h.properties[key] != nil)
}

func (h *helper) matches(t types.Type) bool {
	if t == nil || h.target == nil {
		return false
	}
	switch meta := t.(type) {
	case *types.ClassOfType:
		t = meta.ClassType
	case *types.RecordMetaType:
		t = meta.SourceType
	}
	// A helper declared on an alias is only visible through that alias.
	// A cast back to the underlying class restores its own methods.
	if _, alias := h.target.(*types.TypeAlias); alias || h.decl != nil && h.decl.IsStrict {
		return ident.Equal(t.String(), h.target.String())
	}
	return types.GetUnderlyingType(t).Equals(types.GetUnderlyingType(h.target))
}

// A checked call may refer to either a method header or its out-of-line
// implementation. Both declarations share exactly one IR function.
func (b *body) helperTarget(h *helper, key string, binding ast.OverloadBinding) *ast.FunctionDecl {
	if binding.Signature == nil || binding.Declaration == nil {
		return nil
	}
	fn := b.routines[binding.Declaration]
	for _, m := range h.methods[key] {
		if fn != nil && b.routines[m] == fn {
			return m
		}
	}
	return nil
}

func (b *body) checkedHelper(owner *types.HelperType, key string) *helper {
	for _, h := range b.helperList {
		if !b.helperVisible(h) || !h.has(key) {
			continue
		}
		if owner.Decl == h.decl || h.decl == nil && owner.Decl == h.methods[key][0] {
			return h
		}
	}
	return nil
}

func (b *body) helperFor(site, object ast.Expression, member *ast.Identifier, key string) *helper {
	if len(b.helperList) == 0 {
		return nil
	}
	if binding, ok := b.info.GetOverload(site); ok {
		owner, helper := binding.Owner.(*types.HelperType)
		if !helper || owner.Decl == nil {
			return nil
		}
		h := b.checkedHelper(owner, key)
		if h != nil && b.helperTarget(h, key, binding) != nil {
			return h
		}
		b.unsupported(site, "helper overload target")
		return nil
	}
	return b.helperMember(object, member, key)
}

func (b *body) helperMember(object ast.Expression, member *ast.Identifier, key string) *helper {
	if owner, ok := b.info.GetResolvedType(member).(*types.HelperType); ok && owner.Decl != nil {
		return b.checkedHelper(owner, key)
	}
	if id, ok := object.(*ast.Identifier); ok {
		if h := b.namedHelper(id.Value); h != nil && h.has(key) {
			return h
		}
	}
	t := b.info.HelperReceiver(member)
	if t == nil {
		t = b.info.GetResolvedType(object)
	}
	if t == nil {
		return b.helperInAccessor(object, key)
	}
	for _, h := range b.helperList {
		if b.helperVisible(h) && h.has(key) && h.matches(t) {
			return h
		}
	}
	return nil
}

// The analyzer checks a helper property's declared type but leaves the
// accessor's subexpressions unannotated. Resolve fields and explicit casts
// from their checked owner layouts, without evaluating the receiver twice.
func (b *body) helperInAccessor(object ast.Expression, key string) *helper {
	if b.receiver == nil {
		return nil
	}
	typ := b.aggregateType(object)
	if typ == ir.Invalid {
		return nil
	}
	for _, h := range b.helperList {
		if h.id == typ && b.helperVisible(h) && h.has(key) && h.decl != nil && !h.decl.IsStrict {
			return h
		}
	}
	return nil
}

func (b *body) helperCall(site, object ast.Expression, member *ast.Identifier, args []ast.Expression) (*ir.Value, bool) {
	key := ident.Normalize(member.Value)
	if _, self := object.(*ast.SelfExpression); self && b.helperOwners[b.fn] != nil && !b.info.IsImplicitCall(member) && len(args) == 0 {
		if _, ok := site.(*ast.MemberAccessExpression); ok && ident.Equal(b.fn.Name, b.helperOwners[b.fn].decl.Name.Value+"."+member.Value) {
			return nil, false
		}
	}
	h := b.helperFor(site, object, member, key)
	if h == nil {
		return nil, false
	}
	if h.decl == nil {
		return b.direct(site, h.methods[key][0], append([]ast.Expression{object}, args...)), true
	}
	if binding, ok := b.info.GetOverload(site); ok {
		switch binding.HelperReceiver {
		case ast.HelperWrittenSelf:
			return b.helperAccess(site, h, key, nil, args, false), true
		case ast.HelperFirstArgument:
			return b.helperAccess(site, h, key, nil, append([]ast.Expression{object}, args...), false), true
		case ast.HelperReceiverDefault:
			if m := b.helperTarget(h, key, binding); m != nil && !types.HelperNeedsReceiver(h.target, m.IsClassMethod, m.IsStatic) {
				return b.helperInvoke(site, m, nil, args), true
			}
		}
	} else if methods := h.methods[key]; len(methods) == 1 && !types.HelperNeedsReceiver(h.target, methods[0].IsClassMethod, methods[0].IsStatic) {
		return b.helperInvoke(site, methods[0], nil, args), true
	}
	var x *ir.Value
	if !b.helperQualifier(h, object, key) {
		x = b.expr(object)
	}
	return b.helperAccess(site, h, key, x, args, false), true
}

func (b *body) helperQualifier(h *helper, object ast.Expression, key string) bool {
	id, ok := object.(*ast.Identifier)
	if !ok {
		return false
	}
	switch types.GetUnderlyingType(b.info.GetResolvedType(id)).(type) {
	case *types.HelperType:
		return true // an imported declaration has no unit storage
	case *types.ClassOfType:
		if len(h.methods[key]) > 0 {
			return false // pass the class reference as Self
		}
	}
	if _, ok := b.lookup(id); ok {
		return false
	}
	return ident.Equal(id.Value, h.decl.Name.Value) || ident.Equal(id.Value, h.decl.ForType.String()) || b.aliases[ident.Normalize(id.Value)] == h.id
}

func (b *body) implicitHelper(site ast.Expression, id *ast.Identifier, args []ast.Expression) (*ir.Value, bool) {
	key := ident.Normalize(id.Value)
	if local, ok := b.vars[key]; ok && b.definition(local.typ).Kind == ir.FunctionType {
		// A callback parameter can hide an overloaded helper method.
		if _, bound := b.info.GetResolvedType(id).(*types.HelperType); !bound {
			return nil, false
		}
	}
	h := b.helperOwners[b.fn]
	if h != nil && key == "classname" && len(args) == 0 && b.definition(h.id).Kind == ir.ClassType {
		if b.receiver == nil {
			return b.emit.Const(ir.String, b.definition(h.id).Name), true
		}
		return nil, false
	}
	if h != nil && h.has(key) {
		if binding, ok := b.info.GetOverload(site); ok {
			switch binding.HelperReceiver {
			case ast.HelperWrittenSelf:
				return b.helperAccess(site, h, key, nil, args, false), true
			case ast.HelperFirstArgument:
				self := &ast.SelfExpression{BaseNode: ast.BaseNode{Token: id.Token}}
				return b.helperAccess(site, h, key, nil, append([]ast.Expression{self}, args...), false), true
			}
		}
		return b.helperAccess(site, h, key, b.receiver, args, false), true
	}
	if b.receiver == nil {
		return nil, false
	}
	for _, h := range b.helperList {
		if b.helperVisible(h) && h.decl != nil && h.has(key) && h.id == b.receiverID(b.receiver) {
			return b.helperAccess(site, h, key, b.self(), args, false), true
		}
	}
	return nil, false
}

func (b *body) helperAccess(site ast.Expression, h *helper, key string, x *ir.Value, args []ast.Expression, write bool) *ir.Value {
	if p := h.properties[key]; p != nil {
		spec := p.ReadSpec
		if write {
			spec = p.WriteSpec
		}
		id, ok := spec.(*ast.Identifier)
		if len(p.IndexParams) != 0 {
			return b.unsupported(site, "indexed helper property")
		}
		if !ok {
			return b.helperExpression(site, h.accessors[p], x, args, write)
		}
		key = ident.Normalize(id.Value)
	}
	if s, ok := h.fields[key]; ok {
		if write {
			b.write(b.addr(s), b.assignedValue(args[0], s.typ))
			return &ir.Value{Type: ir.Void}
		}
		return b.emit.Emit(ir.OpLoad, s.typ, b.addr(s))
	}
	return b.helperMethod(site, h, key, x, args)
}

func (b *body) helperExpression(site ast.Expression, p *property, x *ir.Value, args []ast.Expression, write bool) *ir.Value {
	if p == nil || write && p.write == nil || !write && p.read == nil {
		return b.unsupported(site, "helper property")
	}
	// A nested helper expression can name class storage through an
	// uninitialized instance. Its declaration supplies the metaclass.
	if p.classProperty && b.definition(p.owner).Kind == ir.ClassType {
		x = b.emit.EmitAt(site.Pos(), ir.OpClassRef, b.classRef(p.owner))
	} else if x == nil {
		x = b.zero(p.owner)
	}
	if b.definition(x.Type).Kind == ir.RecordType {
		x = b.temporary(x)
	}
	if !write {
		// A helper can supply a placeholder Self for a class property.
		// There is no instance dispatch in that case.
		return b.invoke(site, b.accessor(p, false), b.indexArguments(p, x, nil))
	}
	actual := b.indexArguments(p, x, nil, args[0])
	value := b.assignedValue(args[0], p.typ)
	return b.invoke(site, b.accessor(p, true), append(actual, value))
}

func (b *body) helperMethod(site ast.Expression, h *helper, key string, x *ir.Value, args []ast.Expression) *ir.Value {
	methods := h.methods[key]
	if binding, ok := b.info.GetOverload(site); ok {
		if m := b.helperTarget(h, key, binding); m != nil {
			return b.helperInvoke(site, m, x, args)
		}
		return b.unsupported(site, "helper overload target")
	}
	if len(methods) == 1 {
		return b.helperInvoke(site, methods[0], x, args)
	}
	// A bare procedure statement has no call node or overload binding.
	// Resolve it only if exactly one declaration takes no arguments.
	if _, bare := site.(*ast.Identifier); bare && len(args) == 0 {
		var match *ast.FunctionDecl
		for _, m := range methods {
			if len(m.Parameters) != 0 {
				continue
			}
			if match != nil {
				return b.unsupported(site, "ambiguous helper statement")
			}
			match = m
		}
		if match != nil {
			return b.helperInvoke(site, match, x, args)
		}
	}
	return b.unsupported(site, "helper overload")
}

func (b *body) helperInvoke(site ast.Expression, d *ast.FunctionDecl, x *ir.Value, args []ast.Expression) *ir.Value {
	fn := b.routines[d]
	if fn == nil {
		return b.unsupported(site, "helper target")
	}
	if binding, ok := b.info.GetOverload(site); ok && binding.HelperReceiver == ast.HelperClassArgument {
		view := *d
		view.Parameters = d.Parameters[1:]
		first := b.savedOperand(b.adaptReceiver(site, x, fn.Params[0].Type), args...)
		actual := b.arguments(site, &view, fn.Params[1:], args)
		return b.invoke(site, fn, append([]*ir.Value{first}, actual...))
	}
	if len(fn.Params) == len(d.Parameters) {
		return b.direct(site, d, args)
	}
	if x == nil {
		if len(args) == 0 {
			return b.unsupported(site, "missing helper receiver")
		}
		x, args = b.expr(args[0]), args[1:]
	}
	actual := []*ir.Value{b.savedOperand(b.adaptReceiver(site, x, fn.Params[0].Type), args...)}
	actual = append(actual, b.arguments(site, d, fn.Params[1:], args)...)
	if b.err != nil {
		return &ir.Value{}
	}
	return b.invoke(site, fn, actual)
}

func (b *body) helperAssign(s *ast.AssignmentStatement) bool {
	if b.info.PropertyWrite(s.Target) != nil {
		return false
	}
	m, ok := s.Target.(*ast.MemberAccessExpression)
	if !ok {
		return false
	}
	key := ident.Normalize(m.Member.Value)
	h := b.helperFor(m, m.Object, m.Member, key)
	if h == nil {
		return false
	}
	if h.decl == nil || s.Operator != token.ASSIGN && s.Operator != 0 {
		b.unsupported(s, "helper assignment")
		return true
	}
	var x *ir.Value
	if !b.helperQualifier(h, m.Object, key) {
		if p := h.properties[key]; p != nil && p.WriteStmt != nil && !p.IsClassProperty {
			x = b.receiverValue(m.Object, h.id)
		} else {
			x = b.expr(m.Object)
		}
	}
	b.helperAccess(m, h, key, x, []ast.Expression{s.Value}, true)
	return true
}

func (b *body) helperOperatorDecl(d *ast.OperatorDecl) {
	if d.BindingHelper != nil && d.Binding != nil && len(d.OperandTypes) == 2 {
		h := b.namedHelper(d.BindingHelper.Value)
		binding, ok := b.info.GetOverload(d)
		if ok && h != nil && b.helperTarget(h, ident.Normalize(d.Binding.Value), binding) != nil {
			return
		}
	}
	b.unsupported(d, "operator declaration")
}

func (b *body) helperOperator(e *ast.BinaryExpression) (*ir.Value, bool) {
	binding, ok := b.info.GetOverload(e)
	owner, isHelper := binding.Owner.(*types.HelperType)
	if !ok || !isHelper {
		return nil, false
	}
	h := b.helperOwners[b.routines[binding.Declaration]]
	if binding.Signature == nil || h == nil || owner.Decl != h.decl || !b.helperVisible(h) {
		return b.unsupported(e, "helper operator target"), true
	}
	return b.helperInvoke(e, binding.Declaration, b.expr(e.Left), []ast.Expression{e.Right}), true
}

func (b *body) inheritedHelper(e *ast.InheritedExpression) (*ir.Value, bool) {
	h := b.helperOwners[b.fn]
	if h == nil || b.receiver == nil || e.Method == nil {
		return nil, false
	}
	key := ident.Normalize(e.Method.Value)
	if b.objectType(h.id) {
		return b.objectMember(e, e.Method, b.receiver, key, e.Arguments), true
	}
	if key == "length" && (h.id == ir.String || b.definition(h.id).Kind == ir.ArrayType) {
		return b.emit.Emit(ir.OpLen, ir.Int, b.receiver), true
	}
	return nil, false
}

// The parser also represents a helper's Type.Create(...) as a NewExpression.
func (b *body) helperConstructor(e *ast.NewExpression) (*ir.Value, bool) {
	if e.ClassName == nil || !e.ConstructorPos.IsValid() {
		return nil, false
	}
	t := b.info.GetResolvedType(e.ClassName)
	for _, h := range b.helperList {
		if b.helperVisible(h) && h.decl != nil && h.active && len(h.methods["create"]) > 0 && h.matches(t) && h.methods["create"][0].IsClassMethod {
			return b.helperAccess(e, h, "create", nil, e.Arguments, false), true
		}
	}
	return nil, false
}

// Unit initialization order is independent of the lexical uses clauses.
// Keep only direct imports in the fallback lookup for unbound members.
type helperScope struct {
	publicHelpers map[ast.Statement]bool
	helperUnit    string
	helperImports []string
}

func (b *body) importHelpers(clause *ast.UsesClause) {
	for _, unit := range clause.Units {
		b.helperImports = append(b.helperImports, ident.Normalize(unit.Value))
	}
}

func (b *body) setHelperUnit(name string, public []ast.Statement) {
	b.helperUnit = ident.Normalize(name)
	b.publicHelpers = make(map[ast.Statement]bool)
	for _, decl := range public {
		switch decl.(type) {
		case *ast.HelperDecl, *ast.FunctionDecl:
			b.publicHelpers[decl] = true
		}
	}
}

func (b *body) helperVisible(h *helper) bool {
	return h.unit == b.helperUnit || h.exported && slices.Contains(b.helperImports, h.unit)
}
