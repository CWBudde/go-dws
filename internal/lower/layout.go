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

// Array types are structural. Separate occurrences of "array of T" must
// have the same IR identity for writable parameters and nested assignments.
type arrayLayout struct {
	low, length int64
	elem        ir.Type
}

func (p *program) definition(t ir.Type) ir.TypeDef {
	if t < ir.FirstUser {
		return ir.TypeDef{}
	}
	return p.module.Types[t-ir.FirstUser]
}

func (p *program) arrayType(node ast.Node, t *types.ArrayType) ir.Type {
	layout := arrayLayout{length: -1, elem: p.valueType(node, t.ElementType)}
	if t.IsStatic() {
		if t.LowBound == nil || t.HighBound == nil || t.Size() < 0 {
			p.unsupported(node, "array bounds")
			return ir.Invalid
		}
		layout.low, layout.length = irOrdinal(*t.LowBound), int64(t.Size())
	}
	return p.arrayLayout(layout)
}

func (p *program) arrayLayout(layout arrayLayout) ir.Type {
	if id, ok := p.arrays[layout]; ok {
		return id
	}
	id := p.module.AddType(ir.TypeDef{Kind: ir.ArrayType, Low: layout.low, Len: layout.length, Elem: layout.elem})
	p.arrays[layout] = id
	return id
}

func (b *body) prepareRecord(s *ast.RecordDecl) {
	t := b.resolved(s)
	if b.browser != nil {
		b.recordKeys(t, s)
	}
	b.aliases[ident.Normalize(s.Name.Value)] = t
	b.recordMembers(t, s.Methods, s.Properties)
}

func (b *body) recordMembers(t ir.Type, methods []*ast.FunctionDecl, properties []ast.RecordPropertyDecl) {
	for _, d := range methods {
		b.addMethod(t, d)
	}
	for _, d := range properties {
		p := &property{owner: t, classProperty: d.IsClassProperty, typ: b.resolved(d.Type), name: d.Name, getter: d.ReadField, setter: d.WriteField, read: d.ReadExpr, write: d.WriteStmt, indices: d.IndexParams}
		b.registerProperty(p, d.IsDefault)
	}
}
func (b *body) recordDeclaration(s *ast.RecordDecl) {
	t := b.resolved(s)
	b.declareFields(t, s.Fields, s.ClassVars, s.Constants)
	b.recordAccessorScope(t, s.Properties)
	for _, d := range s.Methods {
		if d.Body != nil || d.IsEmpty {
			b.routine(d)
		}
	}
}

// Accessors are compiled lazily, possibly inside a caller that shadows a
// global. Keep the global storage visible at the declaration, excluding
// names that belong to the record. Parameters bind last in accessor().
func (b *body) recordAccessorScope(t ir.Type, props []ast.RecordPropertyDecl) {
	for _, decl := range props {
		if len(decl.IndexParams) == 0 || decl.ReadExpr == nil && decl.WriteStmt == nil {
			continue
		}
		p := b.property(t, ident.Normalize(decl.Name.Value))
		p.globals = make(map[string]storage)
		for _, node := range []ast.Node{decl.ReadExpr, decl.WriteStmt} {
			if node == nil {
				continue
			}
			for key := range referencedNames(node) {
				if s := b.vars[key]; s.global != nil && b.property(t, key) == nil {
					p.globals[key] = s
				}
			}
		}
		for _, field := range b.definition(t).Fields {
			delete(p.globals, ident.Normalize(field.Name))
		}
		for _, method := range b.members[t] {
			delete(p.globals, method.name)
		}
	}
}

func (p *program) recordType(node ast.Node, t *types.RecordType) ir.Type {
	if id, ok := p.records[t]; ok {
		return id
	}
	if t.MapElement != nil {
		p.unsupported(node, "record initialization")
		return ir.Invalid
	}
	// Reserve the identity first. A dynamic array field can refer to this record.
	id := p.module.AddType(ir.TypeDef{Kind: ir.RecordType, Name: t.Name})
	p.records[t] = id
	fields := make([]ir.Field, 0, len(t.Fields))
	for _, name := range slices.Sorted(maps.Keys(t.Fields)) {
		fields = append(fields, ir.Field{Name: name, Type: p.valueType(node, t.Fields[name])})
	}
	p.module.Types[id-ir.FirstUser].Fields = fields
	return id
}

// Inline array and record updates project through their storage. A dynamic
// array is a reference, so capture its value before evaluating the index.
func (b *body) projection(expr ast.Expression) *ir.Value {
	t := b.aggregateType(expr)
	if _, meta := b.info.GetResolvedType(expr).(*types.RecordMetaType); meta {
		return b.temporary(b.zero(t))
	}
	if t == ir.Invalid {
		t = b.resolved(expr)
	}
	d := b.definition(t)
	if d.Kind == ir.RecordType || (d.Kind == ir.ArrayType && d.Len >= 0) {
		// Getter and routine results are values. Treating a property as
		// an address would lower its brackets as an array projection.
		if b.info.IsImplicitCall(expr) || b.info.PropertyRead(expr) != nil {
			return b.expr(expr)
		}
		if index, ok := expr.(*ast.IndexExpression); ok && b.info.RecordIndex(index) != nil {
			return b.expr(expr)
		}
		if m, ok := expr.(*ast.MemberAccessExpression); ok {
			if _, array := b.info.GetResolvedType(m.Object).(*types.ArrayType); array {
				return b.expr(expr)
			}
		}
		switch expr.(type) {
		case *ast.Identifier, *ast.MemberAccessExpression, *ast.IndexExpression:
			ptr, _ := b.target(expr)
			return ptr
		}
	}
	return b.expr(expr)
}

func (p *program) receiverID(x *ir.Value) ir.Type {
	if d := p.definition(x.Type); d.Kind == ir.AddressType || d.Kind == ir.ClassRefType {
		return d.Elem
	}
	return x.Type
}
func (b *body) self() *ir.Value {
	if t := b.receiverID(b.receiver); b.definition(b.receiver.Type).Kind == ir.AddressType {
		return b.emit.Emit(ir.OpLoad, t, b.receiver)
	}
	return b.receiver
}
func (p *program) receiverType(x *ir.Value) ir.TypeDef {
	d := p.definition(x.Type)
	if d.Kind == ir.AddressType {
		return p.definition(d.Elem)
	}
	return d
}

func (b *body) elementAddress(site ast.Node, x, i *ir.Value) (*ir.Value, ir.Type) {
	pos := site.Pos()
	if idx, ok := site.(*ast.IndexExpression); ok {
		pos = idx.End()
		if pos.Column > 1 {
			pos.Column--
		}
	}
	return b.elementAddressAt(site, x, i, pos)
}

func (b *body) elementAddressAt(site ast.Node, x, i *ir.Value, pos token.Position) (*ir.Value, ir.Type) {
	d := b.receiverType(x)
	if d.Kind == ir.MapType {
		key := b.convert(site, i, d.Key)
		return b.emit.EmitAt(site.Pos(), ir.OpIndex, b.address(d.Elem), x, key), d.Elem
	}
	if i.Type == ir.Bool || b.definition(i.Type).Kind == ir.EnumType {
		i = b.convert(site, i, ir.Int)
	}
	if d.Kind != ir.ArrayType || i.Type != ir.Int {
		return b.unsupported(site, "array index"), ir.Invalid
	}
	return b.emit.EmitAt(pos, ir.OpIndex, b.address(d.Elem), x, i), d.Elem
}

func (b *body) fieldAddress(site ast.Node, x *ir.Value, name string) (*ir.Value, ir.Type) {
	if s, ok := b.sharedField(b.receiverID(x), ident.Normalize(name)); ok {
		return b.addr(s), s.typ
	}
	for i, f := range b.receiverType(x).Fields {
		if ident.Equal(f.Name, name) {
			return b.emit.FieldAt(site.Pos(), x, i, b.address(f.Type)), f.Type
		}
	}
	if parent := b.receiverType(x).Parent; parent != ir.Invalid {
		return b.fieldAddress(site, b.convert(site, x, parent), name)
	}
	return b.unsupported(site, "field"), ir.Invalid
}
