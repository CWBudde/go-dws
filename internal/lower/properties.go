package lower

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	propmeta "github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type property struct {
	helper            *helper
	readKey, writeKey *ast.StringLiteral
	name              *ast.Identifier
	load, store       *ir.Function
	globals           map[string]storage
	read              ast.Expression
	write             ast.Statement
	index             ast.Expression
	getter, setter    string
	indices           []*ast.Parameter
	indexTypes        []ir.Type
	owner, typ        ir.Type
	classProperty     bool
}
type memberKey struct {
	name  string
	owner ir.Type
}
type layouts struct {
	properties   map[memberKey]*property
	shared       map[memberKey]storage
	initializers map[ir.Type][]*ast.FieldDecl
}

func newLayouts() layouts {
	return layouts{properties: make(map[memberKey]*property), shared: make(map[memberKey]storage), initializers: make(map[ir.Type][]*ast.FieldDecl)}
}

func (b *body) registerProperties(owner ir.Type, props []*ast.PropertyDecl) {
	for _, d := range props {
		if d.IsPromotion || d.IsExternal {
			continue
		}
		p := &property{name: d.Name, owner: owner, classProperty: d.IsClassProperty, typ: b.resolved(d.Type), indices: d.IndexParams, read: d.ReadSpec, write: d.WriteStmt, index: d.IndexValue}
		if id, ok := p.read.(*ast.Identifier); ok {
			p.getter = id.Value
			p.read = nil
		}
		if id, ok := d.WriteSpec.(*ast.Identifier); ok {
			p.setter = id.Value
		}
		if b.browser != nil && b.browser.Classes[owner] != nil {
			if key, ok := d.ReadSpec.(*ast.StringLiteral); ok {
				p.readKey = key
			}
			if key, ok := d.WriteSpec.(*ast.StringLiteral); ok {
				p.writeKey = key
			}
		}
		b.registerProperty(p, d.IsDefault)
	}
}
func (b *body) registerProperty(p *property, def bool) {
	if len(p.indices) > 0 {
		b.propertyTypes(p)
	}
	b.properties[memberKey{ident.Normalize(p.name.Value), p.owner}] = p
	if def {
		b.properties[memberKey{"", p.owner}] = p
	}
}
func (b *body) propertyTypes(p *property) {
	name := p.name.Value
	var resolved []types.Type
	for class, id := range b.classes {
		if id == p.owner {
			if info, ok := class.GetProperty(name); ok {
				resolved = info.IndexParamTypes
			}
		}
	}
	for iface, id := range b.interfaces {
		if id == p.owner {
			if info := iface.GetProperty(name); info != nil {
				resolved = info.IndexParamTypes
			}
		}
	}
	for rec, id := range b.records {
		if id == p.owner {
			if info := rec.GetProperty(name); info != nil {
				resolved = info.IndexParamTypes
			}
		}
	}
	for i, index := range p.indices {
		t := b.info.GetResolvedType(index.Type)
		if i < len(resolved) {
			t = resolved[i]
		}
		p.indexTypes = append(p.indexTypes, b.valueType(index, t))
	}
}
func (b *body) property(t ir.Type, key string) *property {
	for ; t != ir.Invalid; t = b.definition(t).Parent {
		if p := b.properties[memberKey{key, t}]; p != nil {
			return p
		}
		// A nearer method with this name hides the inherited property.
		for _, m := range b.members[t] {
			if m.name == key {
				return nil
			}
		}
	}
	return nil
}
func (b *body) sharedField(t ir.Type, key string) (storage, bool) {
	for ; t != ir.Invalid; t = b.definition(t).Parent {
		if s, ok := b.shared[memberKey{key, t}]; ok {
			return s, true
		}
	}
	return storage{}, false
}

func (b *body) sharedVariable(t ir.Type, name string, v *ir.Value) {
	g := b.module.AddGlobal(b.definition(t).Name+"."+name, v.Type)
	s := storage{global: g, typ: v.Type}
	b.shared[memberKey{ident.Normalize(name), t}] = s
	b.vars[ident.Normalize(name)] = s
	b.storeStatic(s, v)
}

func (b *body) initializeFields(x *ir.Value) {
	t := b.receiverID(x)
	// Native base storage and its constructor belong to JavaScript.
	if b.browser != nil && b.browser.Classes[t] != nil && b.browser.Classes[t].External != "" {
		return
	}
	if parent := b.definition(t).Parent; parent != ir.Invalid {
		b.initializeFields(b.emit.Emit(ir.OpConvert, parent, x))
	}
	for i, f := range b.definition(t).Fields {
		if b.definition(f.Type).Kind == ir.RecordType {
			slot := b.emit.Field(x, i, b.address(f.Type))
			b.initializeFields(slot)
		}
	}
	if len(b.initializers[t]) != 0 {
		defer b.memberScope(t, x)()
	}
	for _, f := range b.initializers[t] {
		addr, t := b.fieldAddress(f, x, f.Name.Value)
		b.emit.Effect(ir.OpStore, addr, b.assignedValue(f.InitValue, t))
	}
}

// Record methods and property writers must retain the address of an lvalue.
// A temporary receives its own slot so an rvalue can be used as Self too.
func (b *body) receiverValue(expr ast.Expression, t ir.Type) *ir.Value {
	if b.definition(t).Kind != ir.RecordType {
		return b.expr(expr)
	}
	if id, ok := expr.(*ast.Identifier); ok {
		if _, local := b.lookup(id); !local {
			if b.aliases[ident.Normalize(id.Value)] == t {
				return b.temporary(b.zero(t))
			}
			if _, routine := b.info.GetResolvedType(id).(*types.FunctionPointerType); routine {
				return b.temporary(b.expr(id))
			}
		}
	}
	if _, self := expr.(*ast.SelfExpression); self && b.receiver != nil {
		return b.receiver
	}
	x := b.projection(expr)
	if x.Type == t {
		return b.temporary(x)
	}
	return x
}
func (b *body) temporary(x *ir.Value) *ir.Value {
	slot := b.emit.Emit(ir.OpAlloc, b.address(x.Type))
	b.emit.Effect(ir.OpStore, slot, x)
	if b.ownedInline(x.Type) {
		b.protectSlot(slot)
	}
	return slot
}

func (b *body) aggregateType(e ast.Expression) ir.Type {
	if c, ok := e.(*ast.CallExpression); ok && b.info.GetResolvedType(c) == nil && len(c.Arguments) == 1 {
		if name, ok := c.Function.(*ast.Identifier); ok {
			return b.aliases[ident.Normalize(name.Value)]
		}
	}
	if id, ok := e.(*ast.Identifier); ok && b.info.GetResolvedType(id) == nil {
		if s, ok := b.lookup(id); ok {
			return s.typ
		}
		if b.receiver != nil {
			if s, ok := b.sharedField(b.receiverID(b.receiver), ident.Normalize(id.Value)); ok {
				return s.typ
			}
			for _, f := range b.receiverType(b.receiver).Fields {
				if ident.Equal(id.Value, f.Name) {
					return f.Type
				}
			}
		}
		return b.aliases[ident.Normalize(id.Value)]
	}
	return b.aggregateDescriptor(b.info.GetResolvedType(e))
}

func (b *body) aggregateDescriptor(typ types.Type) ir.Type {
	switch t := types.GetUnderlyingType(typ).(type) {
	case *types.ClassType:
		return b.classes[t]
	case *types.ClassOfType:
		return b.classes[t.ClassType]
	case *types.InterfaceType:
		return b.interfaces[t]
	case *types.RecordMetaType:
		return b.records[t.RecordType]
	case *types.FunctionPointerType:
		if record, ok := types.GetUnderlyingType(t.ReturnType).(*types.RecordType); ok && len(t.Parameters) == 0 {
			return b.records[record]
		}
	case *types.RecordType:
		return b.records[t]
	}
	return ir.Invalid
}

// A checked method call bypasses the synthetic wrapper. This preserves
// the selected method slot and any references or defaults on the writer.
func (b *body) propertyMethod(site ast.Expression, binding *ast.PropertyBinding) *ir.Value {
	call := binding.Method
	owner, ok := b.classes[call.Owner]
	if !ok {
		return b.unsupported(site, "property method owner")
	}
	m := b.findMethod(site, owner, ident.Normalize(call.Name))
	if m == nil {
		return b.unsupported(site, "property method")
	}
	receiver := b.expr(binding.Read.Object)
	at := propmeta.ReceiverSite(binding.Read)
	// A freed receiver must fail at the property name before any argument
	// side effects. Nil Self remains valid for nonvirtual instance methods.
	if len(call.Arguments) > 0 {
		b.checkReceiver(at, receiver, !m.virtual)
	}
	return b.methodCall(site, at, receiver, m, call.Arguments, true)
}

func (b *body) propertyTarget(e ast.Expression) (*property, *ir.Value, []ast.Expression) {
	binding := b.info.PropertyWrite(e)
	if binding == nil {
		binding = b.info.PropertyRead(e)
	}
	if binding != nil && binding.Helper != nil {
		key := ident.Normalize(binding.Property.Name)
		if h := b.checkedHelper(binding.Helper, key); h != nil {
			if p := h.accessors[h.properties[key]]; p != nil && len(p.indices) == len(binding.Indices) {
				x := b.expr(binding.Read.Object)
				// A helper expression's class storage is lexical. Preserve
				// receiver effects before supplying its declaring class.
				if p.classProperty && (p.read != nil || p.write != nil) && b.definition(h.id).Kind == ir.ClassType {
					x = b.emit.EmitAt(e.Pos(), ir.OpClassRef, b.classRef(h.id))
				}
				return p, x, binding.Indices
			}
		}
		b.unsupported(e, "helper property binding")
		return nil, nil, nil
	}
	if binding != nil {
		owner := b.classes[binding.DeclaringClass]
		p := b.property(owner, ident.Normalize(binding.Property.Name))
		if p == nil || len(p.indices) != len(binding.Indices) {
			b.unsupported(e, "class property binding")
			return nil, nil, nil
		}
		return p, b.expr(binding.Read.Object), binding.Indices
	}
	if idx, ok := e.(*ast.IndexExpression); ok {
		if binding := b.info.RecordIndex(idx); binding != nil {
			owner := b.records[binding.Owner]
			p := b.property(owner, ident.Normalize(binding.Property.Name))
			if p == nil || len(p.indices) != len(binding.Indices) {
				b.unsupported(e, "record property binding")
				return nil, nil, nil
			}
			return p, b.receiverValue(binding.Receiver, owner), binding.Indices
		}
	}
	var indices []ast.Expression
	for {
		idx, ok := e.(*ast.IndexExpression)
		if !ok {
			break
		}
		indices = append(indices, idx.Index)
		e = idx.Left
		if !idx.CommaPos.IsValid() {
			break
		}
	}
	slices.Reverse(indices)
	var key string
	var receiver ast.Expression
	var owner ir.Type
	if m, ok := e.(*ast.MemberAccessExpression); ok {
		receiver = m.Object
		key = ident.Normalize(m.Member.Value)
		if b.info.HelperReceiver(m.Member) == nil {
			owner = b.aggregateType(receiver)
		}
	} else if id, ok := e.(*ast.Identifier); ok && b.receiver != nil {
		if _, local := b.lookup(id); !local {
			owner = b.receiverID(b.receiver)
			key = ident.Normalize(id.Value)
		}
	}
	p := b.property(owner, key)
	// A non-indexed property can itself return an object with a default
	// indexer. In that case the brackets apply to the getter's result.
	if len(indices) > 0 && (p == nil || len(p.indices) == 0) {
		receiver = e
		owner = b.aggregateType(e)
		p = b.property(owner, "")
	}
	if p == nil || len(p.indices) != len(indices) {
		return nil, nil, nil
	}
	if receiver == nil {
		return p, b.receiver, indices
	}
	if _, static := b.info.GetResolvedType(receiver).(*types.ClassOfType); static {
		return p, b.expr(receiver), indices
	}
	return p, b.receiverValue(receiver, owner), indices
}

// A value wrapper would discard the address of a setter's var
// parameter. Use its selected method, even through forwarding.
func (b *body) directPropertySetter(s *ast.AssignmentStatement) bool {
	if binding := b.info.PropertyWrite(s.Target); binding != nil && binding.Method != nil {
		b.propertyMethod(s.Target, binding)
		return true
	}
	index, ok := s.Target.(*ast.IndexExpression)
	if !ok {
		return false
	}
	binding := b.info.RecordIndex(index)
	if binding == nil || !binding.WriterByRef {
		return false
	}
	owner := b.records[binding.Owner]
	m := b.findMethod(index, owner, ident.Normalize(binding.Writer.WriteField))
	if m == nil {
		b.unsupported(index, "record property setter")
		return true
	}
	x := b.receiverValue(binding.Receiver, owner)
	args := append(slices.Clone(binding.Indices), s.Value)
	b.methodCall(index, index, x, m, args, true)
	return true
}

func (b *body) propertyAssign(s *ast.AssignmentStatement) bool {
	op, combined := compound[s.Operator]
	if !combined && b.directPropertySetter(s) {
		return true
	}
	p, x, indices := b.propertyTarget(s.Target)
	if p == nil {
		return false
	}
	args := b.indexArguments(p, b.propertyAt(s.Target, p, x), indices, s.Value)
	var value *ir.Value
	if combined {
		old := b.invoke(s.Target, b.accessorAt(s.Target, p, false), args)
		value = b.convert(s, b.operation(s, op, old, b.expr(s.Value)), p.typ)
	} else {
		value = b.assignedValue(s.Value, p.typ)
	}
	// An instance field store dereferences its receiver after the value is
	// evaluated. Locate a failure at the user's member, outside the wrapper.
	if binding := b.info.PropertyWrite(s.Target); binding != nil && binding.Property.WriteKind == types.PropAccessField {
		b.checkReceiver(binding.Read.Member, args[0], false)
	}
	b.invoke(s.Target, b.accessorAt(s.Target, p, true), append(args, value))
	return true
}
func (b *body) readProperty(site ast.Expression, x *ir.Value, p *property, indices []ast.Expression) *ir.Value {
	if len(indices) != len(p.indices) {
		return b.unsupported(site, "property index count")
	}
	args := b.indexArguments(p, b.propertyAt(site, p, x), indices)
	if len(indices) == 0 {
		b.checkReceiver(site, args[0], false)
	}
	return b.invoke(site, b.accessorAt(site, p, false), args)
}

// Forwarding reuses the original accessor. Its own names bind the already
// prepared arguments, including live addresses. The two sides can differ.
func (b *body) accessorAt(site ast.Expression, p *property, write bool) *ir.Function {
	if index, ok := site.(*ast.IndexExpression); ok {
		if binding := b.info.RecordIndex(index); binding != nil {
			owner := binding.Reader
			if write {
				owner = binding.Writer
			}
			if owner != nil && owner != binding.Property {
				next := b.property(p.owner, ident.Normalize(owner.Name))
				if next == nil || len(next.indices) != len(p.indices) {
					b.unsupported(index, "forwarded record property accessor")
				} else {
					p = next
				}
			}
		}
	}
	return b.accessor(p, write)
}

func (b *body) selfType(t ir.Type) ir.Type {
	if b.definition(t).Kind == ir.RecordType {
		return b.address(t)
	}
	return t
}

// indexArguments evaluates the receiver and indices of an accessor call.
// The caller evaluates any written value next, before invoking the accessor.
func (b *body) indexArguments(p *property, x *ir.Value, indices []ast.Expression, value ...ast.Expression) []*ir.Value {
	later := slices.Concat(indices, value)
	args := []*ir.Value{b.savedOperand(b.propertyReceiver(p, x), later...)}
	for i, e := range indices {
		if p.indices[i].ByRef {
			args = append(args, b.referenceArgument(e))
			continue
		}
		v := b.assignedValue(e, p.indexTypes[i])
		args = append(args, b.savedOperand(v, later[i+1:]...))
	}
	return args
}

// Compile accessors as ordinary typed routines. Only the receiver, evaluated
// indices and writer value cross this boundary, never the caller's locals.
func (b *body) accessor(p *property, writer bool) *ir.Function {
	fn, ret, prefix := &p.load, p.typ, "$read."
	if writer {
		fn, ret, prefix = &p.store, ir.Void, "$write."
	}
	if *fn != nil {
		return *fn
	}
	*fn = b.module.AddFunction(prefix+b.definition(p.owner).Name+"."+p.name.Value, ret)
	f := b.body(*fn, b)
	// The access site owns the receiver check. Indexed reads and writes
	// can call a nonvirtual accessor without inspecting Self.
	f.accessorName = p.name
	f.receiver = f.fn.AddParam("Self", b.propertySelfType(p))
	f.vars = make(map[string]storage)
	maps.Copy(f.vars, p.globals)
	f.bindShared(p.owner)
	var args []ast.Expression
	for i, param := range p.indices {
		t := p.indexTypes[i]
		if param.ByRef {
			t = b.address(t)
		}
		f.bindParameter(param, f.fn.AddParam(param.Name.Value, t))
		args = append(args, param.Name)
	}
	if p.index != nil {
		args = append(args, p.index)
	}
	if writer {
		f.compileWriter(p, args)
	} else {
		f.compileReader(p, args)
	}
	f.finish()
	return *fn
}
func (b *body) compileReader(p *property, args []ast.Expression) {
	var v *ir.Value
	switch {
	case p.readKey != nil:
		v = b.intrinsicCall(p.name, "browser.read", p.typ, b.receiver, b.emit.Const(ir.String, p.readKey.Value))
	case p.read != nil:
		v = b.expr(p.read)
	case p.helper != nil && p.getter != "":
		v = b.helperMethod(p.name, p.helper, ident.Normalize(p.getter), b.receiver, args)
	case p.getter != "":
		v = b.objectMember(p.name, p.name, b.receiver, ident.Normalize(p.getter), args)
	default:
		v = b.unsupported(p.name, "property reader")
	}
	v = b.convert(p.name, v, p.typ)
	if b.managed(v.Type) {
		b.acquire(v)
	}
	if b.leave(nil) {
		b.emit.Return(v)
	}
}
func (b *body) compileWriter(p *property, args []ast.Expression) {
	value := b.fn.AddParam("Value", p.typ)
	if p.writeKey != nil {
		b.intrinsicCall(p.name, "browser.write", ir.Void, b.receiver, b.emit.Const(ir.String, p.writeKey.Value), value)
		return
	}
	b.declare("Value", value)
	if p.write != nil {
		b.statement(p.write)
		return
	}
	key := ident.Normalize(p.setter)
	if p.helper != nil {
		b.helperMethod(p.name, p.helper, key, b.receiver, append(args, &ast.Identifier{Value: "Value"}))
		return
	}
	if m := b.findMethod(p.name, p.owner, key); m != nil {
		arg := &ast.Identifier{Value: "Value"}
		b.methodCall(p.name, p.name, b.receiver, m, append(args, arg), true)
		return
	}
	if next := b.property(p.owner, key); next != nil {
		b.invoke(p.name, b.accessor(next, true), []*ir.Value{b.propertyReceiver(next, b.receiver), value})
		return
	}
	addr, t := b.fieldAddress(p.name, b.receiver, key)
	b.write(addr, b.convert(p.name, value, t))
}

// Class and record constants and variables share a declaration scope.
// Their initializers see earlier entries in source order. The AST stores
// variables and constants separately, so merge them before evaluation.
func (b *body) declareFields(t ir.Type, fields, variables []*ast.FieldDecl, constants []*ast.ConstDecl) {
	var members []ast.Statement
	for _, f := range fields {
		if f.IsClassVar {
			members = append(members, f)
		} else if f.InitValue != nil {
			b.initializers[t] = append(b.initializers[t], f)
		}
	}
	for _, f := range variables {
		members = append(members, f)
	}
	for _, c := range constants {
		members = append(members, c)
	}
	if len(members) == 0 {
		return
	}
	slices.SortStableFunc(members, func(x, y ast.Statement) int { return x.Pos().Offset - y.Pos().Offset })
	var receiver *ir.Value
	if b.definition(t).Kind == ir.ClassType {
		receiver = b.emit.Emit(ir.OpClassRef, b.classRef(t))
	}
	defer b.memberScope(t, receiver)()
	for _, stmt := range members {
		switch m := stmt.(type) {
		case *ast.ConstDecl:
			b.sharedVariable(t, m.Name.Value, b.memberConstant(t, m))
		case *ast.FieldDecl:
			if b.browser != nil && m.ExternalName != "" {
				b.pageVariable(t, m.Name.Value, m.ExternalName, m.Type, m.InitValue)
			} else {
				b.sharedVariable(t, m.Name.Value, b.initial(m.Type, m.InitValue))
			}
		}
	}
}

// Explicit class constant types are retained on the checked class layout
// even when the analyzer did not annotate the individual type expression.
func (b *body) memberConstant(owner ir.Type, d *ast.ConstDecl) *ir.Value {
	if d.Type != nil && b.info.GetResolvedType(d.Type) == nil {
		for class, id := range b.classes {
			if id == owner {
				if t := class.ConstantTypes[d.Name.Value]; t != nil {
					return b.assignedValue(d.Value, b.valueType(d, t))
				}
			}
		}
	}
	return b.initial(d.Type, d.Value)
}
