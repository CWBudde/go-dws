// Package lower translates checked DWScript programs into target-neutral SSA.
// Unsupported constructs stop the entire translation at their source location.
package lower

import (
	"errors"
	"fmt"
	"maps"
	"strings"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// UnsupportedError identifies the first construct without a lowering rule.
// Construct is independent of source spelling, names and locations.
type UnsupportedError struct {
	Construct string
	Pos       token.Position
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("%s: %s not lowered", e.Pos, e.Construct)
}

// Lower returns a complete, verified module. Functions[0] is the parameterless
// program entry, including initialization of global storage in source order.
// Each invocation owns its graph and leaves the frontend result unchanged.
func Lower(result *frontend.Result) (*ir.Module, error) {
	if result == nil || result.Program == nil || result.SemanticInfo == nil ||
		!result.SemanticAttempted || !result.SemanticSuccessful || result.HasFatalDiagnostics() {
		return nil, errors.New("lower: expected a successfully analyzed program")
	}
	p := &program{
		info:      result.SemanticInfo,
		addresses: make(map[ir.Type]ir.Type),
		routines:  make(map[*ast.FunctionDecl]*ir.Function),
		exports:   make(map[string]map[string]storage),
	}
	b := p.body(p.module.AddFunction("$program", ir.Void), nil)
	b.loadUnits(result.UnitRegistry)
	if p.err != nil {
		return nil, p.err
	}
	// Reserve identities before lowering any bodies, including recursive calls.
	for _, stmt := range result.Program.Statements {
		if decl, ok := stmt.(*ast.FunctionDecl); ok {
			b.signature(decl)
			if p.err != nil {
				return nil, p.err
			}
		}
	}
	b.statements(result.Program.Statements)
	b.finish()
	if p.err != nil {
		return nil, p.err
	}
	if err := ir.Verify(&p.module); err != nil {
		return nil, fmt.Errorf("lower: invalid graph: %w", err)
	}
	return &p.module, nil
}

type program struct {
	err       error
	info      *ast.SemanticInfo
	addresses map[ir.Type]ir.Type
	routines  map[*ast.FunctionDecl]*ir.Function
	exports   map[string]map[string]storage
	module    ir.Module
}

// Latch the first error like ir.Builder. A failed expression can propagate
// an invalid value until its statement finishes. No failed graph escapes.
func (p *program) unsupported(node ast.Node, construct string) *ir.Value {
	if p.err == nil && node == nil {
		p.err = errors.New("lower: missing checked node")
	}
	if p.err == nil {
		if construct == "" {
			construct = strings.TrimPrefix(fmt.Sprintf("%T", node), "*ast.")
		}
		p.err = &UnsupportedError{Pos: node.Pos(), Construct: construct}
	}
	return &ir.Value{Type: ir.Invalid}
}

func (p *program) resolved(node ast.Node) ir.Type {
	switch types.GetUnderlyingType(p.info.GetResolvedType(node)).(type) {
	case *types.IntegerType:
		return ir.Int
	case *types.FloatType:
		return ir.Float
	case *types.StringType:
		return ir.String
	case *types.BooleanType:
		return ir.Bool
	case *types.VoidType:
		return ir.Void
	case *types.VariantType:
		return ir.Variant
	}
	p.unsupported(node, "unresolved or non-scalar type")
	return ir.Invalid
}

func (p *program) address(t ir.Type) ir.Type {
	if p.addresses[t] == ir.Invalid {
		p.addresses[t] = p.module.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: t})
	}
	return p.addresses[t]
}

type storage struct {
	global *ir.Global
	local  *ir.Value
	typ    ir.Type
}

type body struct {
	*program
	fn          *ir.Function
	block       *ir.Block
	emit        *ir.Builder
	vars        map[string]storage
	names       map[string][]*ast.FunctionDecl
	aliases     map[string]ir.Type
	result      *ir.Value
	loop        *loop
	depth       int
	globalScope bool
}

func (p *program) body(fn *ir.Function, enclosing *body) *body {
	b := &body{program: p, fn: fn}
	if enclosing == nil {
		b.globalScope = true
		b.vars = make(map[string]storage)
		b.names = make(map[string][]*ast.FunctionDecl)
		b.aliases = make(map[string]ir.Type)
	} else {
		b.vars = maps.Clone(enclosing.vars)
		b.names = enclosing.names
		b.aliases = maps.Clone(enclosing.aliases)
	}
	b.enter(fn.AddBlock("entry"))
	return b
}

func (b *body) enter(block *ir.Block) {
	if b.emit != nil {
		b.checkBuilder()
	}
	b.block, b.emit = block, ir.NewBuilder(block)
}

func (b *body) checkBuilder() {
	if err := b.emit.Err(); err != nil && b.err == nil {
		b.err = fmt.Errorf("lower %s: %w", b.fn.Name, err)
	}
}

func (b *body) finish() {
	if b.block.Term == nil && b.err == nil {
		b.ret(nil)
	}
	b.checkBuilder()
}

func (b *body) ret(value ast.Expression) {
	var v *ir.Value
	if value != nil {
		v = b.convert(value, b.expr(value), b.fn.Return)
	} else if b.result != nil {
		v = b.emit.Emit(ir.OpLoad, b.fn.Return, b.result)
	}
	b.emit.Return(v)
}

func (b *body) scope() func() {
	vars, aliases := b.vars, b.aliases
	b.vars, b.aliases = maps.Clone(vars), maps.Clone(aliases)
	b.depth++
	return func() {
		b.vars, b.aliases = vars, aliases
		b.depth--
	}
}

func (b *body) declare(name string, v *ir.Value) *ir.Value {
	s := storage{typ: v.Type}
	if b.depth == 0 && b.globalScope {
		s.global = b.module.AddGlobal(name, s.typ)
	} else {
		s.local = b.emit.Emit(ir.OpAlloc, b.address(s.typ))
		s.local.Name = name
	}
	b.vars[ident.Normalize(name)] = s
	addr := b.addr(s)
	b.emit.Effect(ir.OpStore, addr, v)
	return addr
}

func (b *body) addr(s storage) *ir.Value {
	if s.global != nil {
		return b.emit.Global(s.global, b.address(s.typ))
	}
	return s.local
}

func (b *body) target(node ast.Expression) (*ir.Value, ir.Type) {
	if id, ok := node.(*ast.Identifier); ok {
		if s, found := b.lookup(id); found {
			return b.addr(s), s.typ
		}
	}
	if member, ok := node.(*ast.MemberAccessExpression); ok {
		if s, found := b.unitStorage(member); found {
			return b.addr(s), s.typ
		}
	}
	return b.unsupported(node, "assignment target"), ir.Invalid
}

func (b *body) zero(t ir.Type) *ir.Value {
	switch t {
	case ir.Bool:
		return b.emit.Const(t, false)
	case ir.Int:
		return b.emit.Const(t, int64(0))
	case ir.Float:
		return b.emit.Const(t, float64(0))
	case ir.String:
		return b.emit.Const(t, "")
	default:
		return b.emit.Const(t, nil)
	}
}

func (b *body) initial(t ast.TypeExpression, value ast.Expression) *ir.Value {
	if t == nil {
		return b.expr(value)
	}
	typ := b.resolved(t)
	if value == nil {
		return b.zero(typ)
	}
	return b.convert(value, b.expr(value), typ)
}
