package lower

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/ir/browser"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (b *body) pageConversion(node ast.Node, v *ir.Value, to ir.Type) *ir.Value {
	if to == ir.Variant && b.definition(v.Type).Kind == ir.RecordType {
		return b.exposeRecord(node, v)
	}
	if to == ir.Variant && v.Type != ir.Void {
		return b.intrinsicCall(node, "browser.cast", to, v)
	}
	if v.Type == ir.Variant && to != ir.Void {
		return b.intrinsicCall(node, "browser.from", to, v)
	}
	if c := b.browser.Classes[to]; c != nil && c.External != "" {
		return b.intrinsicCall(node, "browser.cast", to, v)
	}
	return nil
}

func (b *body) inlineScript(s *ast.JavaScriptStatement) {
	if b.browser == nil || len(s.Fragments) != len(s.Bindings)+1 {
		b.unsupported(s, "embedded JavaScript")
		return
	}
	defer b.temporaries()()
	block := &browser.Block{
		Fragments: s.Fragments,
		Boxed:     make([]bool, len(s.Bindings)),
		TopLevel:  b.entry != nil && slices.Contains(b.entry.Statements, ast.Statement(s)),
	}
	var args []*ir.Value
	for i, ref := range s.Bindings {
		// A routine is a first-class reference in asm, never an implicit
		// zero-argument call. Keep the closure edge in the SSA graph.
		if t := b.resolved(ref); b.definition(t).Kind == ir.FunctionType {
			args = append(args, b.functionValue(ref, ref, t))
			continue
		}
		if _, ok := ref.(*ast.SelfExpression); ok && b.receiver != nil {
			args = append(args, b.self())
			continue
		}
		v, _ := b.target(ref)
		if b.err != nil {
			return
		}
		block.Boxed[i] = slices.Contains(b.fn.Params, v)
		args = append(args, v)
	}
	fn := b.intrinsic("browser.inline."+strconv.Itoa(len(b.browser.Inline)), ir.Void, args)
	b.browser.Inline[fn] = block
	b.emit.CallAt(s.Pos(), fn, args...)
}

// Calling a property, including a computed key, binds the receiver. Calling
// the result of a preceding invocation uses the returned function directly.
func (b *body) pageCallable(call *ast.CallExpression) *ir.Value {
	switch f := ungroup(call.Function).(type) {
	case *ast.IndexExpression:
		if types.GetUnderlyingType(b.info.GetResolvedType(f.Left)) == types.VARIANT {
			return b.pageInvoke(call, b.expr(f.Left), b.expr(f.Index), call.Arguments)
		}
	case *ast.MemberAccessExpression:
		if types.GetUnderlyingType(b.info.GetResolvedType(f.Object)) == types.VARIANT {
			return b.pageInvoke(call, b.expr(f.Object), b.emit.Const(ir.String, f.Member.Value), call.Arguments)
		}
	}
	return b.pageInvoke(call, b.expr(call.Function), nil, call.Arguments)
}

// Keep the receiver until the call so a JS method can use this.
func (b *body) pageInvoke(site ast.Expression, x, key *ir.Value, args []ast.Expression) *ir.Value {
	name := "browser.invoke"
	actual := []*ir.Value{x}
	if key != nil {
		name = "browser.method"
		actual = append(actual, key)
	}
	for _, arg := range args {
		actual = append(actual, b.pageArgument(arg))
	}
	return b.intrinsicCall(site, name, ir.Variant, actual...)
}

// A dynamic JavaScript call has no typed formals. Adapt its arguments at
// this boundary while their types are known. Ordinary standalone Variant
// assignment must still use DWScript's checked conversions.
func (b *body) pageArgument(arg ast.Expression) *ir.Value {
	if !b.browser.Standalone || isNilLiteral(arg) {
		return b.assignedValue(arg, ir.Variant)
	}
	v := b.expr(arg)
	if v.Type == ir.Variant {
		return v
	}
	if x := b.pageConversion(arg, v, ir.Variant); x != nil {
		return x
	}
	return b.unsupported(arg, "JavaScript call argument")
}

// A native member write operates on the receiver directly. Materialize
// the receiver and key once, before the RHS, including for a compound write.
func (b *body) pageAssign(s *ast.AssignmentStatement) bool {
	if b.browser == nil {
		return false
	}
	var object, index ast.Expression
	var field string
	switch m := s.Target.(type) {
	case *ast.MemberAccessExpression:
		object, field = m.Object, m.Member.Value
	case *ast.IndexExpression:
		object, index = m.Left, m.Index
	default:
		return false
	}
	if types.GetUnderlyingType(b.info.GetResolvedType(object)) != types.VARIANT {
		return false
	}
	x := b.expr(object)
	var key, v *ir.Value
	if index != nil {
		key = b.expr(index)
	} else {
		key = b.emit.Const(ir.String, field)
	}
	if op, ok := compound[s.Operator]; ok {
		old := b.intrinsicCall(s, "browser.read", ir.Variant, x, key)
		v = b.operation(s, op, old, b.expr(s.Value))
	} else if s.Operator == token.ASSIGN || s.Operator == 0 {
		v = b.expr(s.Value)
	} else {
		b.unsupported(s, "dynamic member assignment")
		return true
	}
	if b.definition(v.Type).Kind == ir.RecordType {
		v = b.exposeRecord(s.Value, v)
	}
	b.intrinsicCall(s, "browser.write", ir.Void, x, key, v)
	return true
}

type pageMember struct {
	id       *ast.Identifier
	name     string
	property bool
}

func publishedAt(sections []ast.RecordVisibilitySection, id *ast.Identifier, initial bool) bool {
	for _, section := range sections {
		if section.Pos.Offset > id.Pos().Offset {
			break
		}
		initial = section.Specifier == "published"
	}
	return initial
}

func (b *body) recordKeys(t ir.Type, s *ast.RecordDecl) {
	initial := len(s.VisibilitySections) == 0
	var keys []pageMember
	for _, f := range s.Fields {
		if publishedAt(s.VisibilitySections, f.Name, initial) {
			keys = append(keys, pageMember{f.Name, cmp.Or(f.ExternalName, f.Name.Value), false})
		}
	}
	b.publishKeys(t, keys, s.Properties, s.VisibilitySections, initial)
}

func (b *body) inlineKeys(t ir.Type, s *ast.AnonymousRecordExpression) {
	// Anonymous fields are published up to the first explicit section.
	var keys []pageMember
	for _, f := range s.Fields {
		if publishedAt(s.VisibilitySections, f.Name, true) {
			keys = append(keys, pageMember{f.Name, cmp.Or(f.ExternalName, f.Name.Value), false})
		}
	}
	b.publishKeys(t, keys, s.Properties, s.VisibilitySections, true)
}

func (b *body) publishKeys(t ir.Type, keys []pageMember, props []ast.RecordPropertyDecl, sections []ast.RecordVisibilitySection, initial bool) {
	for _, p := range props {
		if publishedAt(sections, p.Name, initial) && len(p.IndexParams) == 0 && (p.ReadField != "" || p.ReadExpr != nil) {
			keys = append(keys, pageMember{p.Name, cmp.Or(p.ExternalName, p.Name.Value), true})
		}
	}
	if b.published == nil {
		b.published = make(map[ir.Type][]pageMember)
	}
	slices.SortStableFunc(keys, func(a, b pageMember) int {
		return strings.Compare(ident.Normalize(a.id.Value), ident.Normalize(b.id.Value))
	})
	b.published[t] = keys
}

// Export a value snapshot. Accessors run once, on that record, in the
// same sorted member order as the script's public field dictionary.
func (b *body) exposeRecord(site ast.Node, x *ir.Value) *ir.Value {
	out := b.intrinsicCall(site, "browser.object", ir.Variant)
	recv := b.temporary(x)
	for _, m := range b.published[x.Type] {
		var v *ir.Value
		if m.property {
			p := b.property(x.Type, ident.Normalize(m.id.Value))
			if p == nil {
				return b.unsupported(site, "published property")
			}
			v = b.readProperty(m.id, recv, p, nil)
		} else {
			slot, t := b.fieldAddress(m.id, recv, m.id.Value)
			v = b.emit.Emit(ir.OpLoad, t, slot)
		}
		if b.err != nil {
			return v
		}
		if b.definition(v.Type).Kind == ir.RecordType {
			v = b.exposeRecord(m.id, v)
		}
		b.intrinsicCall(site, "browser.write", ir.Void, out, b.emit.Const(ir.String, m.name), v)
	}
	return out
}
