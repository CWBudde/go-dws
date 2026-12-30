package lower

import (
	"cmp"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/ir/browser"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Page variables are live aliases. In the absence of an initializer the
// declaration must leave the page's original value untouched.
func (b *body) pageVariable(owner ir.Type, name, external string, t ast.TypeExpression, value ast.Expression) {
	defer b.temporaries()()
	var typ ir.Type
	var initial *ir.Value
	if value != nil {
		initial = b.initial(t, value)
		typ = initial.Type
	} else {
		typ = b.resolved(t)
	}
	g := b.module.AddGlobal(name, typ)
	b.browser.Globals[g] = cmp.Or(external, name)
	s := storage{global: g, typ: typ}
	key := ident.Normalize(name)
	b.vars[key] = s
	if owner != ir.Invalid {
		b.shared[memberKey{key, owner}] = s
	}
	if initial != nil {
		b.emit.Effect(ir.OpStore, b.addr(s), initial)
	}
}

func (p *program) browserRelease() bool {
	return p.browser != nil && p.browser.Release
}

func (b *body) pageRoutine(fn *ir.Function, d *ast.FunctionDecl, owner ir.Type) {
	fn.Builtin = true
	b.browser.Imports[fn] = browser.Import{Name: cmp.Or(d.ExternalName, d.Name.Value), Owner: owner, Static: d.IsClassMethod, Property: d.IsExternalProperty}
}

func (p *program) pageClass(id, parent ir.Type, c *types.ClassType) {
	if p.browser == nil || (!c.IsExternal && p.browser.Classes[parent] == nil) {
		return
	}
	meta := &browser.Class{Fields: make(map[string]string), Methods: make(map[*ir.Function]string)}
	if c.IsExternal {
		meta.External = cmp.Or(c.ExternalName, c.Name)
	}
	p.browser.Classes[id] = meta
}

func (b *body) pageFields(id ir.Type, d *ast.ClassDecl) {
	c := b.browser.Classes[id]
	if c == nil {
		return
	}
	c.Anonymous = d.IsAnonymous
	for _, f := range d.Fields {
		if !f.IsClassVar {
			c.Fields[ident.Normalize(f.Name.Value)] = cmp.Or(f.ExternalName, f.Name.Value)
		}
	}
	for _, p := range d.Properties {
		if p.IsAutoProperty {
			c.Fields[ident.Normalize("F"+p.Name.Value)] = cmp.Or(p.ExternalName, p.Name.Value)
		}
	}
}

func (b *body) pageMethod(owner ir.Type, fn *ir.Function, d *ast.FunctionDecl) {
	if c := b.browser.Classes[owner]; c != nil {
		if c.External != "" || d.IsExternal {
			b.pageRoutine(fn, d, owner)
		} else if !d.IsConstructor && !d.IsClassMethod && !d.IsDestructor {
			c.Methods[fn] = cmp.Or(d.ExternalName, d.Name.Value)
		}
	}
}

// An inherited external constructor is the native super constructor. Invoke
// it once via new on the requested class, never as an instance method.
func (b *body) nativeConstructor(class ir.Type, m *method) bool {
	if b.browser.Classes[class].External != "" {
		return true
	}
	if m == nil || m.decl == nil || !m.decl.IsConstructor {
		return false
	}
	_, native := b.browser.Imports[m.fn]
	return native
}

func (b *body) pageConstruct(site ast.Expression, class ir.Type, m *method, args []ast.Expression) *ir.Value {
	var params []*ir.Value
	if m != nil && m.decl != nil {
		params = b.arguments(site, m.decl, m.fn.Params[1:], args)
	} else if len(args) != 0 {
		return b.unsupported(site, "external constructor arguments")
	}
	x := b.intrinsicCall(site, "browser.new", class, params...)
	b.initializeFields(x)
	return x
}
