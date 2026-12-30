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
	block := &browser.Block{Fragments: s.Fragments, Boxed: make([]bool, len(s.Bindings))}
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

// A native member write is an operation on the receiver, not an address
// inside a DWScript aggregate. Materialize the receiver before the RHS.
func (b *body) pageAssign(s *ast.AssignmentStatement) bool {
	m, ok := s.Target.(*ast.MemberAccessExpression)
	if !ok || b.info.GetResolvedType(m.Object) != types.VARIANT || s.Operator != token.ASSIGN {
		return false
	}
	x := b.expr(m.Object)
	key := b.emit.Const(ir.String, m.Member.Value)
	v := b.expr(s.Value)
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

func (b *body) recordKeys(t ir.Type, s *ast.RecordDecl) {
	published := func(id *ast.Identifier) bool {
		current := len(s.VisibilitySections) == 0
		for _, section := range s.VisibilitySections {
			if section.Pos.Offset > id.Pos().Offset {
				break
			}
			current = section.Specifier == "published"
		}
		return current
	}
	var keys []pageMember
	for _, f := range s.Fields {
		if published(f.Name) {
			keys = append(keys, pageMember{f.Name, cmp.Or(f.ExternalName, f.Name.Value), false})
		}
	}
	for _, p := range s.Properties {
		if published(p.Name) && len(p.IndexParams) == 0 && (p.ReadField != "" || p.ReadExpr != nil) {
			keys = append(keys, pageMember{p.Name, cmp.Or(p.ExternalName, p.Name.Value), true})
		}
	}
	b.publishKeys(t, keys)
}

func (b *body) inlineKeys(t ir.Type, s *ast.AnonymousRecordExpression) {
	var keys []pageMember
	for _, f := range s.Fields {
		keys = append(keys, pageMember{f.Name, cmp.Or(f.ExternalName, f.Name.Value), false})
	}
	for _, p := range s.Properties {
		if len(p.IndexParams) == 0 && (p.ReadField != "" || p.ReadExpr != nil) {
			keys = append(keys, pageMember{p.Name, cmp.Or(p.ExternalName, p.Name.Value), true})
		}
	}
	b.publishKeys(t, keys)
}

func (b *body) publishKeys(t ir.Type, keys []pageMember) {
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
