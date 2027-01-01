// Package lower translates checked DWScript programs into target-neutral SSA.
// Unsupported constructs stop the entire translation at their source location.
package lower

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/ir/browser"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// UnsupportedError identifies the first construct without a lowering rule.
// Construct is independent of source spelling, names and locations.
type UnsupportedError struct {
	Construct string
	// File is the imported unit containing Pos, or empty for the main program.
	File string
	Pos  token.Position
}

func (e *UnsupportedError) Error() string {
	if e.File != "" {
		return fmt.Sprintf("%s:%s: %s not lowered", e.File, e.Pos, e.Construct)
	}
	return fmt.Sprintf("%s: %s not lowered", e.Pos, e.Construct)
}

// Lower returns a complete, verified module. Functions[0] is the parameterless
// program entry, including initialization of global storage in source order.
// Each invocation owns its graph and leaves the frontend result unchanged.
func Lower(result *frontend.Result) (*ir.Module, error) {
	return lower(result, nil, nil)
}

// JavaScript lowers a trusted standalone fixture with checked JavaScript
// bindings. It has no page boundaries or release-mode exemptions.
func JavaScript(result *frontend.Result) (*browser.Program, error) {
	bindings := browser.NewProgram()
	bindings.Standalone = true
	return lowerJavaScript(result, nil, bindings)
}

// Browser preserves the points where execution returns to a page
// between top-level pas2js regions. All regions share one lexical scope.
func Browser(result *frontend.Result, boundaries []token.Position, release bool) (*browser.Program, error) {
	page := browser.NewProgram()
	page.Release = release
	return lowerJavaScript(result, boundaries, page)
}

func lowerJavaScript(result *frontend.Result, boundaries []token.Position, page *browser.Program) (*browser.Program, error) {
	m, err := lower(result, boundaries, page)
	if err != nil {
		return nil, err
	}
	page.Module = m
	return page, nil
}

func lower(result *frontend.Result, boundaries []token.Position, page *browser.Program) (*ir.Module, error) {
	if result == nil || result.Program == nil || result.SemanticInfo == nil ||
		!result.SemanticAttempted || !result.SemanticSuccessful || result.HasFatalDiagnostics() {
		return nil, errors.New("lower: expected a successfully analyzed program")
	}
	p := &program{
		browser: page,
		info:    result.SemanticInfo,
		units:   result.UnitRegistry,
		objects: newObjects(), layouts: newLayouts(),
		addresses:       make(map[ir.Type]ir.Type),
		operatorTargets: make(map[*types.FunctionType]*ast.FunctionDecl),
		adapters:        make(map[*ir.Function]*ir.Function),
		defaults:        make(map[*ast.Parameter]*ir.Function),
		routines:        make(map[*ast.FunctionDecl]*ir.Function),
		exports:         make(map[string]map[string]storage),
		records:         make(map[*types.RecordType]ir.Type),
		arrays:          make(map[arrayLayout]ir.Type),
		enums:           make(map[*types.EnumType]ir.Type),
		collections:     make(map[collectionLayout]ir.Type),
	}
	p.prepareRuntimeMetadata(result)
	b := p.body(p.module.AddFunction("$program", ir.Void), nil)
	finalizers := b.loadUnits(result.UnitRegistry)
	if p.err != nil {
		return nil, p.err
	}
	b.prepare(result.Program.Statements)
	b.prepareBoxes(result.Program)
	if page != nil && page.Standalone {
		b.entry = result.Program
	}
	b.sections(result.Program.Statements, boundaries)
	if p.err == nil {
		p.bindMethods()
	}
	b.finish()
	b.finalizeUnits(finalizers, result.Program)
	// Page callbacks and pending promises can still reach program globals
	// after the final script tag. Their lifetime follows the host page.
	if p.browser == nil || p.browser.Standalone {
		b.releaseGlobals()
	}
	if p.err != nil {
		return nil, p.err
	}
	if err := ir.Verify(&p.module); err != nil {
		return nil, fmt.Errorf("lower: invalid graph: %w", err)
	}
	return &p.module, nil
}

type program struct {
	published       map[ir.Type][]pageMember
	browser         *browser.Program
	operatorTargets map[*types.FunctionType]*ast.FunctionDecl
	activeException *ir.Global
	err             error
	info            *ast.SemanticInfo
	units           *units.UnitRegistry
	addresses       map[ir.Type]ir.Type
	defaults        map[*ast.Parameter]*ir.Function
	adapters        map[*ir.Function]*ir.Function
	routines        map[*ast.FunctionDecl]*ir.Function
	exports         map[string]map[string]storage
	records         map[*types.RecordType]ir.Type
	arrays          map[arrayLayout]ir.Type
	enums           map[*types.EnumType]ir.Type
	collections     map[collectionLayout]ir.Type
	staticGlobals   []*ir.Global
	objects
	layouts
	helpers
	module ir.Module
}

// A unit routine can read ExceptObject or construct a class passed by the
// main program. Collect both before lowering any unit bodies.
func (p *program) prepareRuntimeMetadata(result *frontend.Result) {
	seen := make(map[*types.ClassType]bool)
	inspect := func(root ast.Node) {
		ast.Inspect(root, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.Identifier:
				if p.activeException == nil && ident.Equal(node.Value, "ExceptObject") {
					p.activeException = p.module.AddGlobal("$exception", ir.Exception)
				}
			case *ast.ClassDecl:
				if class, ok := p.info.GetResolvedType(node).(*types.ClassType); ok && class.IsAbstract && !seen[class] {
					p.abstractClasses = append(p.abstractClasses, class)
					seen[class] = true
				}
			}
			return true
		})
	}
	inspect(result.Program)
	if result.UnitRegistry != nil {
		names := result.UnitRegistry.ListUnits()
		slices.Sort(names)
		for _, name := range names {
			if unit, ok := result.UnitRegistry.GetUnit(name); ok && unit.Declaration != nil {
				inspect(unit.Declaration)
			}
		}
	}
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
		p.err = &UnsupportedError{File: p.unitFile(node), Pos: node.Pos(), Construct: construct}
	}
	return &ir.Value{Type: ir.Invalid}
}

func (p *program) resolved(node ast.Node) ir.Type {
	return p.valueType(node, p.info.GetResolvedType(node))
}

func (p *program) valueType(node ast.Node, typ types.Type) ir.Type {
	switch t := types.GetUnderlyingType(typ).(type) {
	case *types.ClassType:
		if p.exceptionType(t) {
			return ir.Exception
		}
		return p.classType(node, t)
	case *types.FunctionPointerType:
		return p.functionType(node, t)
	case *types.MethodPointerType:
		return p.functionType(node, &t.FunctionPointerType)
	case *types.ClassOfType:
		return p.metaType(node, t)
	case *types.InterfaceType:
		return p.interfaceType(node, t)
	case *types.ArrayType:
		return p.arrayType(node, t)
	case *types.RecordType:
		return p.recordType(node, t)
	case *types.EnumType:
		if ident.Equal(t.Name, "DateTimeZone") {
			return ir.Int
		}
		return p.enumType(t)
	case *types.SetType:
		return p.collection(ir.SetType, ir.Invalid, p.valueType(node, t.ElementType))
	case *types.AssociativeArrayType:
		return p.collection(ir.MapType, p.valueType(node, t.KeyType), p.valueType(node, t.ElementType))
	}
	return p.primitive(node, typ)
}

func (p *program) primitive(node ast.Node, typ types.Type) ir.Type {
	switch types.GetUnderlyingType(typ).(type) {
	case *types.IntegerType:
		return ir.Int
	case *types.FloatType, *types.DateTimeType:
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
	p.unsupported(node, "unresolved or unsupported type")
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
	box    *ir.Value
	typ    ir.Type
	lazy   bool
}

type body struct {
	*program
	environment
	contractState
	entry        *ast.Program
	fn           *ir.Function
	block        *ir.Block
	emit         *ir.Builder
	vars         map[string]storage
	names        map[string][]*ast.FunctionDecl
	aliases      map[string]ir.Type
	receiver     *ir.Value
	method       *method
	accessorName *ast.Identifier
	// Only the direct operand of await or an expression statement can
	// produce a promise in place of its declared result.
	promiseSite ast.Expression
	lifetime
	postScope *cleanup
	result    *ir.Value
	loop      *loop
	region    *ir.Region
	cleanup   *cleanup
	caught    *ir.Value
	helperScope
	ownedGlobals []*ir.Global
	depth        int
	globalScope  bool
}

func (p *program) body(fn *ir.Function, enclosing *body) *body {
	b := &body{program: p, fn: fn, lifetime: lifetime{slots: make(map[*ir.Value]bool)}}
	if enclosing == nil {
		b.globalScope = true
		b.vars = make(map[string]storage)
		b.names = make(map[string][]*ast.FunctionDecl)
		b.captures = make(map[*ast.FunctionDecl][]*ir.Value)
		b.aliases = make(map[string]ir.Type)
	} else {
		fn.Unit = enclosing.fn.Unit
		b.helperScope = enclosing.helperScope
		b.vars = maps.Clone(enclosing.vars)
		b.names = maps.Clone(enclosing.names)
		b.captures = maps.Clone(enclosing.captures)
		b.aliases = maps.Clone(enclosing.aliases)
	}
	b.enter(fn.AddBlock("entry"))
	return b
}

func (b *body) enter(block *ir.Block) {
	if b.emit != nil {
		b.checkBuilder()
	}
	block.Region = b.region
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
	// The transfer releases the value's temporaries. They must not remain
	// in scope for a sibling path that never evaluated the value.
	defer b.temporaries()()
	var v *ir.Value
	if value != nil {
		if b.fn.Return == ir.Variant {
			v = b.assignedValue(value, ir.Variant)
		} else {
			v = b.convert(value, b.expr(value), b.fn.Return)
		}
		if b.cleanup != nil && b.result != nil {
			b.write(b.result, v)
			v = nil
		}
	}
	if !b.leave(b.postScope) {
		return
	}
	if v == nil && b.result != nil {
		v = b.emit.Emit(ir.OpLoad, b.fn.Return, b.result)
	}
	v = b.endContracts(v)
	if b.postScope != nil {
		saved := b.cleanup
		b.cleanup = b.postScope
		ok := b.leave(nil)
		b.cleanup = saved
		if !ok {
			return
		}
	}
	b.emit.Return(v)
}

func (b *body) scope() func() {
	stop, region := b.cleanup, b.region
	vars, aliases := b.vars, b.aliases
	b.vars, b.aliases = maps.Clone(vars), maps.Clone(aliases)
	b.depth++
	return func() {
		if b.block.Term == nil && b.cleanup != stop {
			b.leave(stop)
		}
		b.cleanup, b.region = stop, region
		b.vars, b.aliases = vars, aliases
		b.depth--
	}
}

func (b *body) declare(name string, v *ir.Value) *ir.Value {
	return b.bindStorage(name, v, nil)
}

func (b *body) initialize(name string, t ast.TypeExpression, value ast.Expression) {
	done := b.temporaries()
	b.bindStorage(name, b.initial(t, value), done)
}

func (b *body) bindStorage(name string, v *ir.Value, done func()) *ir.Value {
	if (!b.globalScope || b.depth > 0) && b.boxed[ident.Normalize(name)] {
		return b.declareBox(name, v, done)
	}
	s := storage{typ: v.Type}
	if b.depth == 0 && b.globalScope {
		s.global = b.module.AddGlobal(name, s.typ)
	} else {
		s.local = b.emit.Emit(ir.OpAlloc, b.address(s.typ))
		s.local.Name = name
	}
	b.vars[ident.Normalize(name)] = s
	addr := b.addr(s)
	if b.managed(v.Type) {
		b.acquire(v)
	}
	b.emit.Effect(ir.OpStore, addr, v)
	if done != nil {
		done()
	}
	if b.managed(v.Type) || b.ownedInline(v.Type) {
		if s.global != nil {
			b.ownedGlobals = append(b.ownedGlobals, s.global)
		} else {
			b.protectSlot(addr)
		}
	}
	return addr
}

func (b *body) addr(s storage) *ir.Value {
	if s.global != nil {
		s.local = b.emit.Global(s.global, b.address(s.typ))
	}
	if s.box == nil && b.managed(s.typ) {
		b.slots[s.local] = true
	}
	return s.local
}

func (b *body) target(node ast.Expression) (*ir.Value, ir.Type) {
	if id, ok := node.(*ast.Identifier); ok {
		if s, found := b.lookup(id); found {
			return b.addr(s), s.typ
		}
	}
	if id, ok := node.(*ast.Identifier); ok && b.receiver != nil {
		return b.fieldAddress(id, b.receiver, id.Value)
	}
	if member, ok := node.(*ast.MemberAccessExpression); ok {
		if s, found := b.unitStorage(member); found {
			return b.addr(s), s.typ
		}
		return b.fieldAddress(member.Member, b.projection(member.Object), member.Member.Value)
	}
	if idx, ok := node.(*ast.IndexExpression); ok {
		x := b.projection(idx.Left)
		return b.elementAddress(idx, x, b.indexOperand(x, idx.Index))
	}
	return b.unsupported(node, "assignment target"), ir.Invalid
}

func (b *body) indexOperand(x *ir.Value, expr ast.Expression) *ir.Value {
	if d := b.receiverType(x); d.Kind == ir.MapType {
		return b.assignedValue(expr, d.Key)
	}
	v := b.expr(expr)
	if v.Type == ir.Variant {
		return b.arrayIndex(expr, v)
	}
	return v
}
func (b *body) zero(t ir.Type) *ir.Value {
	switch d := b.definition(t); d.Kind {
	case ir.SetType:
		return b.emit.Call(b.intrinsic("set.empty", t, nil))
	case ir.EnumType:
		return b.emit.Emit(ir.OpConvert, t, b.zero(ir.Int))
	case ir.RecordType:
		x := b.emit.Emit(ir.OpNew, t)
		b.initializeFields(x)
		return x
	case ir.MapType:
		return b.emit.Emit(ir.OpNew, t)
	case ir.ArrayType:
		return b.allocateArray(t, b.zero(ir.Int))
	}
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
	if inline, ok := t.(*ast.RecordTypeNode); ok {
		b.unnamedRecordMembers(typ, inline.Methods, inline.Properties)
	}
	if value == nil {
		return b.zero(typ)
	}
	return b.assignedValue(value, typ)
}

// A page resumes exactly once at each subsequent script tag. A plain
// begin/end can span tags and retain its locals. A split inside a branch,
// loop or routine could skip or repeat a suspension, so reject it at the
// delimiter instead of silently moving code across page JavaScript.
func (b *body) sections(stmts []ast.Statement, stops []token.Position) {
	for i, stmt := range stmts {
		if len(stops) == 0 {
			b.statements(stmts[i:])
			return
		}
		if b.err != nil || b.block.Term != nil {
			return
		}
		for len(stops) > 0 && stops[0].Offset <= stmt.Pos().Offset {
			b.intrinsicAt(stops[0], "browser.yield", ir.Void)
			stops = stops[1:]
		}
		// The first delimiter byte becomes a synthetic semicolon.
		n := 0
		for n < len(stops) && stops[n].Offset+1 < stmt.End().Offset {
			n++
		}
		if n == 0 {
			b.statement(stmt)
		} else if block, ok := stmt.(*ast.BlockStatement); ok {
			b.statementBlock(block, stops[:n])
			stops = stops[n:]
		} else {
			b.err = &UnsupportedError{Pos: stops[0], Construct: "pas2js boundary inside a statement"}
			return
		}
	}
	if b.err == nil && b.block.Term == nil {
		for _, stop := range stops {
			b.intrinsicAt(stop, "browser.yield", ir.Void)
		}
	}
}
