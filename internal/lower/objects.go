package lower

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Keep the nominal identity from analysis. Equal spellings in separate units
// are different classes. Reserve the type before walking recursive fields.
type objects struct {
	classes         map[*types.ClassType]ir.Type
	abstractClasses []*types.ClassType
	interfaces      map[*types.InterfaceType]ir.Type
	members         map[ir.Type][]*method
	owners          map[*ast.FunctionDecl]*method
}
type method struct {
	decl    *ast.FunctionDecl
	fn      *ir.Function
	adapter *ir.Function
	name    string
	owner   ir.Type
	virtual bool
}

func newObjects() objects {
	return objects{classes: make(map[*types.ClassType]ir.Type), interfaces: make(map[*types.InterfaceType]ir.Type), members: make(map[ir.Type][]*method), owners: make(map[*ast.FunctionDecl]*method)}
}
func (p *program) objectType(t ir.Type) bool {
	k := p.definition(t).Kind
	return k == ir.ClassType || k == ir.InterfaceType || k == ir.ClassRefType
}
func (p *program) classType(node ast.Node, c *types.ClassType) ir.Type {
	if id := p.classes[c]; id != ir.Invalid {
		return id
	}
	id := p.module.AddType(ir.TypeDef{Kind: ir.ClassType, Name: c.Name})
	p.classes[c] = id
	var parent ir.Type
	var fields []ir.Field
	if c.Parent != nil {
		parent = p.classType(node, c.Parent)
	}
	p.pageClass(id, parent, c)
	for _, name := range slices.Sorted(maps.Keys(c.Fields)) {
		fields = append(fields, ir.Field{Name: name, Type: p.valueType(node, c.Fields[name])})
	}
	p.module.Types[id-ir.FirstUser].Parent = parent
	p.module.Types[id-ir.FirstUser].Fields = fields
	var seen []ir.Type
	for _, iface := range c.Interfaces {
		for it := iface; it != nil; it = it.Parent {
			t := p.interfaceType(node, it)
			if !slices.Contains(seen, t) {
				seen = append(seen, t)
				p.module.Interfaces = append(p.module.Interfaces, ir.Implementation{Class: id, Interface: t, Indirect: !slices.Contains(c.Interfaces, it)})
			}
		}
	}
	return id
}

func (p *program) interfaceType(node ast.Node, it *types.InterfaceType) ir.Type {
	if id := p.interfaces[it]; id != ir.Invalid {
		return id
	}
	id := p.module.AddType(ir.TypeDef{Kind: ir.InterfaceType, Name: it.Name})
	p.interfaces[it] = id
	for t := it; t != nil; t = t.Parent {
		for _, key := range t.MethodOrder {
			sig := t.Methods[key]
			if sig == nil {
				p.unsupported(node, "interface signature")
				return id
			}
			ret := ir.Void
			if sig.ReturnType != nil {
				ret = p.valueType(node, sig.ReturnType)
			}
			fn := p.module.AddFunction(it.Name+"."+key, ret)
			fn.Abstract = true
			fn.AddParam("Self", id)
			for i, param := range sig.Parameters {
				typ := p.valueType(node, param)
				if i < len(sig.VarParams) && sig.VarParams[i] {
					typ = p.address(typ)
				}
				fn.AddParam("", typ)
			}
			p.members[id] = append(p.members[id], &method{fn: fn, name: ident.Normalize(key), owner: id, virtual: true})
		}
	}
	return id
}

// Prepare signatures before any bodies. An out-of-line method must share
// its identity (including virtual slot and defaults) with the declaration.
func (b *body) prepareTypes(stmts []ast.Statement) {
	for _, s := range stmts {
		switch d := s.(type) {
		case *ast.BlockStatement:
			if sharedScope(d) {
				b.prepare(d.Statements)
			}
		case *ast.RecordDecl:
			b.prepareRecord(d)
		case *ast.HelperDecl:
			b.prepareHelper(d)
		case *ast.ClassDecl:
			if (b.browser != nil || !d.IsExternal) && !d.IsForward {
				b.prepareClass(d)
			}
		case *ast.InterfaceDecl:
			if !d.IsExternal && !d.IsForward {
				b.registerProperties(b.resolved(d), d.Properties)
				b.aliases[ident.Normalize(d.Name.Value)] = b.resolved(d)
			}
		}
	}
}

func (b *body) prepare(stmts []ast.Statement) {
	b.prepareTypes(stmts)
	for _, s := range stmts {
		if b.err != nil {
			return
		}
		if d, ok := s.(*ast.FunctionDecl); ok {
			if b.attachHelper(d) {
				continue
			}
			if d.ClassName != nil {
				b.attachMethod(d, b.aliases[ident.Normalize(d.ClassName.Value)])
			} else {
				b.signature(d)
			}
		}
	}
}

func classMethods(d *ast.ClassDecl) []*ast.FunctionDecl {
	methods := slices.Clone(d.Methods)
	for _, decl := range []*ast.FunctionDecl{d.Constructor, d.Destructor} {
		if decl != nil && !slices.Contains(methods, decl) {
			methods = append(methods, decl)
		}
	}
	return methods
}
func (b *body) prepareClass(d *ast.ClassDecl) {
	id := b.resolved(d)
	if b.browser != nil {
		b.pageFields(id, d)
	}
	b.aliases[ident.Normalize(b.definition(id).Name)] = id
	b.prepare(d.NestedTypes)
	b.registerProperties(id, d.Properties)
	for _, decl := range classMethods(d) {
		if b.err != nil {
			return
		}
		b.addMethod(id, decl)
	}
}
func (b *body) addMethod(owner ir.Type, d *ast.FunctionDecl) {
	ret := ir.Void
	if d.ReturnType != nil && !d.IsConstructor {
		ret = b.resolved(d.ReturnType)
	}
	fn := b.module.AddFunction(b.definition(owner).Name+"."+d.Name.Value, ret)
	fn.RecordMethod = b.definition(owner).Kind == ir.RecordType
	fn.Abstract = d.IsAbstract
	fn.AddParam("Self", b.methodSelfType(owner, d))
	b.parameters(fn, d)
	if b.browser != nil {
		b.pageMethod(owner, fn, d)
	}
	m := &method{decl: d, fn: fn, owner: owner, name: ident.Normalize(d.Name.Value), virtual: d.IsVirtual || d.IsOverride || d.IsAbstract}
	b.members[owner] = append(b.members[owner], m)
	b.owners[d] = m
	b.routines[d] = fn
	if d.IsDestructor && !d.IsAbstract {
		b.module.Types[owner-ir.FirstUser].Destructor = fn
	}
}

// A shorthand implementation can omit the formal list when its declaration
// is unambiguous. Prefer an exact arity match to a shorthand candidate.
func (b *body) attachMethod(d *ast.FunctionDecl, id ir.Type) {
	var exact, shorthand []*method
	for _, m := range b.members[id] {
		if m.decl == nil || m.decl.Body != nil || !ident.Equal(m.name, d.Name.Value) {
			continue
		}
		if len(d.Parameters) == 0 && len(m.decl.Parameters) != 0 {
			shorthand = append(shorthand, m)
		} else if b.sameParameters(d, m) {
			exact = append(exact, m)
		}
	}
	if len(exact) == 0 {
		exact = shorthand
	}
	if len(exact) != 1 {
		b.unsupported(d, "method implementation")
		return
	}
	b.owners[d] = exact[0]
	b.routines[d] = exact[0].fn
}

// Match aliases by their checked parameter type, retaining the original
// declaration for default arguments and virtual dispatch.
func (b *body) sameParameters(d *ast.FunctionDecl, m *method) bool {
	if len(d.Parameters) != len(m.decl.Parameters) {
		return false
	}
	for i, param := range d.Parameters {
		declared := m.decl.Parameters[i]
		if param.ByRef != declared.ByRef || param.IsLazy != declared.IsLazy {
			return false
		}
		if ident.Equal(param.Type.String(), declared.Type.String()) {
			continue
		}
		t := b.info.GetResolvedType(param.Type)
		if t == nil || b.valueType(param.Type, t) != b.resolved(declared.Type) {
			return false
		}
	}
	return true
}

func (b *body) classDeclaration(d *ast.ClassDecl) {
	if d.IsForward || d.IsExternal {
		return
	}
	if len(d.TypeParams) > 0 || d.Invariants != nil {
		b.unsupported(d, "class declaration")
		return
	}
	t := b.resolved(d)
	b.statements(d.NestedTypes)
	b.declareFields(t, d.Fields, nil, d.Constants)
	if len(b.initializers[t]) != 0 || slices.ContainsFunc(b.definition(t).Fields, func(f ir.Field) bool {
		return b.definition(f.Type).Kind == ir.RecordType
	}) {
		b.initializerMethod(t)
	}
	for _, decl := range classMethods(d) {
		if decl.Body != nil || decl.IsEmpty {
			b.routine(decl)
		}
	}
}

func sameMethod(x, y *method) bool {
	return x.name == y.name && x.fn.Return == y.fn.Return &&
		slices.EqualFunc(x.fn.Params[1:], y.fn.Params[1:], func(a, b *ir.Value) bool { return a.Type == b.Type })
}

// Walk up from the runtime class. A reintroduced method starts a new
// virtual slot, so discard overrides below it when resolving an older slot.
// Interface and generated signatures just use the closest matching method.
func (p *program) implementation(class ir.Type, sig *method) *method {
	var target *method
	for t := class; t != ir.Invalid; t = p.definition(t).Parent {
		for _, m := range p.members[t] {
			if !sameMethod(sig, m) || !p.matchReceiver(sig, m) {
				continue
			}
			if sig.decl == nil {
				return m
			}
			if target == nil {
				target = m
			}
			if m == sig {
				return target
			}
			if m.decl == nil || !m.decl.IsOverride {
				target = nil
			}
		}
	}
	return nil
}

// A dispatch signature identifies one overload. Bind each override against
// every static view, so a call through a base or interface reaches it.
func (p *program) bindMethods() {
	for i, d := range p.module.Types {
		if d.Kind != ir.ClassType {
			continue
		}
		class := ir.FirstUser + ir.Type(i)
		for t := class; t != ir.Invalid; t = p.definition(t).Parent {
			p.bindView(class, t)
		}
		for j, def := range p.module.Types {
			iface := ir.FirstUser + ir.Type(j)
			if def.Kind == ir.InterfaceType && p.module.Implements(class, iface) {
				p.bindView(class, iface)
			}
		}
	}
}
func (p *program) bindView(class, view ir.Type) {
	for _, sig := range p.members[view] {
		if !sig.virtual {
			continue
		}
		m := p.implementation(class, sig)
		if m != nil && !m.fn.Abstract {
			p.module.Dispatch = append(p.module.Dispatch, ir.Method{Class: class, Signature: sig.fn, Target: m.fn})
		}
	}
}
