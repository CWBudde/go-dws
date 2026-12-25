// Package generics implements monomorphization of DWScript generic types.
//
// DWScript generics are specialized (monomorphized): a declaration such as
//
//	type TList<T> = class ... end;
//
// combined with a use such as `new TList<Integer>` produces a concrete class
// named "TList<Integer>" with every occurrence of the type parameter T replaced
// by Integer. This package performs that transformation on the parsed AST,
// before semantic analysis and evaluation, so that the rest of the pipeline only
// ever sees ordinary concrete classes and records.
//
// The transformation:
//   - Collects generic templates (class/record/alias declarations that carry
//     type parameters) and removes them from the program.
//   - Rewrites every generic type reference (`TList<Integer>` in a type
//     annotation, a `new` expression, or expression position) to the mangled
//     concrete name, generating the corresponding specialized declaration the
//     first time it is seen.
//   - Inserts each specialized declaration immediately before its first use, so
//     that its type arguments (which DWScript requires to be declared earlier)
//     are already registered.
package generics

import (
	"fmt"
	"reflect"
	"runtime/debug"
	"strings"

	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Monomorphize rewrites generic type usage in prog into concrete specializations.
// If the program declares no generic templates it is left unchanged.
// A duplicate template returns a *DuplicateError. Exceeding the per-program
// expansion limits returns a *LimitError. Callers must discard the partially
// rewritten program on error.
//
// It reports a panic as an error rather than letting it escape. Monomorphization
// walks every top-level statement, so it is the first pass to touch whatever
// shape the parser made of malformed input, and it runs on paths that have no
// recovery of their own (`SkipTypeCheck`, unit loading, `dwscript compile`).
// A compiler may say it does not understand a program; it may not die on one.
// Guarding here rather than at each call site is what keeps that true for a
// caller added later.
func Monomorphize(prog *ast.Program) error {
	return monomorphizeWithLimits(prog, specializationLimits{
		depth: 32, count: 1024, nameBytes: 1 << 20,
	})
}

// LimitError points to the type reference that exhausted a specialization budget.
type LimitError struct {
	Message string
	Pos     token.Position
}

func (e *LimitError) Error() string {
	return fmt.Sprintf("%s at %s", e.Message, e.Pos)
}

type specializationLimits struct {
	depth, count, nameBytes int
}

func monomorphizeWithLimits(prog *ast.Program, limits specializationLimits) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("generic specialization panic: %v\n%s", recovered, strings.TrimSpace(string(debug.Stack())))
		}
	}()

	if prog == nil {
		return nil
	}
	m := &monomorphizer{
		limits:        limits,
		templateScope: &templateScope{},
		blocks:        make(map[*ast.BlockStatement]*templateScope),
		emitted:       make(map[specializationKey]string),
	}
	m.output = m.templateScope
	ast.Walk(&templateCollector{m: m, scope: m.templateScope}, prog)
	if m.err == nil && m.hasTemplates {
		prog.Statements = m.rewriteStatements(prog.Statements)
	}
	return m.err
}

type templateInfo struct {
	decl        ast.Statement
	params      []string
	constraints []ast.GenericConstraint
}

type specializationKey struct {
	target *templateScope
	decl   ast.Statement
	name   string
}

type monomorphizer struct {
	*templateScope
	blocks       map[*ast.BlockStatement]*templateScope
	emitted      map[specializationKey]string
	output       *templateScope
	err          error
	hasTemplates bool

	limits           specializationLimits
	depth, nameBytes int
}

func (m *monomorphizer) rewriteBlock(block *ast.BlockStatement) {
	saved, output := m.templateScope, m.output
	if !sharedScope(block) {
		// Specializing a method creates fresh blocks with their own locals.
		if m.blocks[block] == nil {
			ast.Walk(&templateCollector{m: m, scope: saved}, block)
		}
		m.templateScope = m.blocks[block]
		m.output = m.templateScope
		m.output.enclosing = output
	}
	block.Statements = m.rewriteStatements(block.Statements)
	m.templateScope, m.output = saved, output
}

// rewriteStatements processes a statement list: it drops generic template
// declarations, rewrites generic references in the remaining statements, and
// inserts each needed specialization immediately before its first use. It
// recurses into both declaration sections and lexical blocks.
func (m *monomorphizer) rewriteStatements(stmts []ast.Statement) []ast.Statement {
	saved := m.output.out
	m.output.out = make([]ast.Statement, 0, len(stmts))
	for _, stmt := range stmts {
		if m.err != nil {
			break
		}
		if isTemplateDecl(stmt) {
			m.checkDeclaration(stmt)
			continue // templates are replaced by their specializations
		}
		if fn, base, ok := genericMethodImpl(stmt); ok {
			// Only the owning scope collects and emits implementations.
			if tpl, found := m.templates[ident.Normalize(base)]; found {
				m.checkMethodHeader(fn, tpl.params)
				continue
			}
		}
		if block, ok := stmt.(*ast.BlockStatement); ok {
			m.rewriteBlock(block)
			if len(block.Statements) == 0 {
				continue // the block held only templates
			}
			m.output.out = append(m.output.out, block)
			continue
		}
		m.output.bindType(declName(stmt))
		m.rewrite(reflect.ValueOf(stmt))
		m.output.out = append(m.output.out, stmt)
	}
	result := m.output.out
	m.output.out = saved
	return result
}

// isTemplate reports whether name refers to a collected generic template.
func (m *monomorphizer) isTemplate(name string) bool {
	scope, _ := m.lookup(name)
	return scope != nil
}

// Charge only cache misses. Depth bounds growing dependency chains, count
// bounds independent branches, and cumulative key bytes catch arguments
// that double in size at each step well before they hit the depth bound.
func (m *monomorphizer) reserve(key specializationKey, mangled string, pos token.Position) bool {
	switch {
	case m.depth >= m.limits.depth:
		m.fail(pos, "Generic specialization depth exceeds %d", m.limits.depth)
	case len(m.emitted) >= m.limits.count:
		m.fail(pos, "Generic specialization count exceeds %d", m.limits.count)
	case len(key.name) > m.limits.nameBytes-m.nameBytes:
		m.failNameBytes(pos)
	default:
		// The semantic and runtime registries use program-wide names.
		// Keep local types private, even from an otherwise unresolved
		// reference to the same spelling outside the declaring block.
		if key.target.parent != nil {
			mangled = genericname.Local(mangled, len(m.emitted)+1)
			key.target.bindType(mangled)
		}
		m.emitted[key] = mangled
		m.nameBytes += len(key.name)
		return true
	}
	return false
}

func (m *monomorphizer) fail(pos token.Position, format string, limit int) {
	m.err = &LimitError{Message: fmt.Sprintf(format, limit), Pos: pos}
}

func (m *monomorphizer) failNameBytes(pos token.Position) {
	m.fail(pos, "Generic specialization names exceed %d bytes", m.limits.nameBytes)
}

// mangle renders the specialized name of base<args>. The arguments may repeat
// a long name many times, so their size is checked before anything is rendered.
// It is compared with the whole budget because a cached name costs nothing,
// however little of the budget is left; reserve charges the exact size later.
func (m *monomorphizer) mangle(base string, args []ast.TypeExpression, pos token.Position) (string, bool) {
	left := m.limits.nameBytes - len(base)
	for _, arg := range args {
		left = chargeNames(arg, left)
	}
	if left < 0 {
		m.failNameBytes(pos)
		return base, false
	}
	return ast.MangleGenericName(base, args), true
}

// ensureSpecialized generates (once) the concrete declaration for base<args> and
// returns the mangled specialized name. Newly generated declarations — and any
// nested specializations they require — are inserted in dependency order
// before the statement containing the first use.
func (m *monomorphizer) ensureSpecialized(base string, args []ast.TypeExpression, start, end token.Position) string {
	if m.err != nil {
		return base
	}
	owner, tpl := m.lookup(base)
	if owner == nil {
		// Not a generic template: leave the reference untouched.
		name, _ := m.mangle(base, args, start)
		return name
	}

	// Check every source occurrence, including uses of an existing specialization.
	if len(args) != len(tpl.params) || len(tpl.constraints) > 0 {
		if end.Column > 1 {
			end.Column--
			end.Offset--
		}
		m.emitCheck(end, &ast.GenericCheck{Expected: len(tpl.params), Arguments: args, Constraints: tpl.constraints})
	}
	if len(args) != len(tpl.params) {
		// Keep checking the surrounding declaration without creating a bogus
		// specialization or issuing an additional unknown-type diagnostic.
		return "Variant"
	}

	mangled, ok := m.mangle(base, args, start)
	if !ok {
		return base
	}
	key := specializationKey{decl: tpl.decl, name: ident.Normalize(mangled), target: m.output.destination(owner, args)}
	// Reserve before recursing so a self-reference reuses its own entry.
	if existing, ok := m.emitted[key]; ok {
		return existing
	}
	if !m.reserve(key, mangled, start) {
		return base
	}
	mangled = m.emitted[key]
	// Bind dependencies in the template's lexical scope, not the use site.
	caller, output := m.templateScope, m.output
	m.templateScope, m.output = owner, key.target
	m.depth++
	defer func() {
		m.depth--
		m.templateScope, m.output = caller, output
	}()

	subst := make(map[string]ast.TypeExpression, len(tpl.params))
	for i, p := range tpl.params {
		if i < len(args) {
			subst[ident.Normalize(p)] = args[i]
		}
	}

	budget := &nameBudget{left: m.limits.nameBytes}
	clone, ok := cloneNode(reflect.ValueOf(tpl.decl), subst, budget).Interface().(ast.Statement)
	if budget.left < 0 {
		m.failNameBytes(budget.exceededAt)
		return base
	}
	if !ok {
		return mangled
	}
	specializeDecl(clone, mangled)
	if class, ok := clone.(*ast.ClassDecl); ok {
		class.SpecializationPos = start
	}

	// Rewrite any generic references inside the freshly specialized declaration,
	// emitting their dependencies before it.
	m.rewrite(reflect.ValueOf(clone))
	m.output.out = append(m.output.out, clone)
	m.emitMethodBodies(base, mangled, args)
	return mangled
}

// emitMethodBodies clones every out-of-line implementation of the generic type
// base for the specialization named mangled, substituting the type arguments and
// re-targeting the implementation at the concrete type. Bodies are appended
// after the specialized declaration, so both are in place before the statement
// that first uses the specialization.
func (m *monomorphizer) emitMethodBodies(base, mangled string, args []ast.TypeExpression) {
	for _, impl := range m.methods[ident.Normalize(base)] {
		if m.err != nil {
			return
		}
		// The header may name its parameters differently from the declaration
		// (`procedure TTest<u>.Dummy` against `TTest<T>`), so substitution is
		// keyed on the header's own names, mapped positionally onto args.
		if len(impl.ClassTypeParams) != len(args) {
			continue // arity disagrees with the instantiation; leave it unimplemented
		}
		subst := make(map[string]ast.TypeExpression, len(args))
		for i, p := range impl.ClassTypeParams {
			subst[ident.Normalize(p)] = args[i]
		}

		budget := &nameBudget{left: m.limits.nameBytes}
		body, ok := cloneMethod(impl, m.templates[ident.Normalize(base)].decl, subst, budget).Interface().(*ast.FunctionDecl)
		if budget.left < 0 {
			m.failNameBytes(budget.exceededAt)
			return
		}
		if !ok {
			continue
		}
		if body.ClassName != nil {
			body.ClassName.Value = mangled
		}
		body.ClassTypeParams = nil
		body.ClassTypeParamPositions = nil
		body.ClassTypeParamEnd = token.Position{}
		// Emit any nested specializations the body needs ahead of it.
		m.rewrite(reflect.ValueOf(body))
		m.output.out = append(m.output.out, body)
	}
}

// rewrite walks the tree at v, rewriting generic type references in place and
// replacing GenericTypeRef expression nodes with plain identifiers carrying the
// mangled name.
func (m *monomorphizer) rewrite(v reflect.Value) {
	if m.err != nil {
		return
	}
	switch v.Kind() {
	case reflect.Interface:
		m.rewriteInterface(v)
	case reflect.Pointer:
		m.rewritePtr(v)
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			f := v.Field(i)
			if !f.CanInterface() {
				continue // unexported field (e.g. SemanticInfo internals)
			}
			m.rewrite(f)
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			m.rewrite(v.Index(i))
		}
	case reflect.Map:
		for _, key := range v.MapKeys() {
			m.rewrite(v.MapIndex(key))
		}
	}
}

// rewriteInterface handles an interface-typed slot, replacing a GenericTypeRef
// with a plain identifier and otherwise recursing into the concrete value.
func (m *monomorphizer) rewriteInterface(v reflect.Value) {
	if v.IsNil() {
		return
	}
	concrete := v.Elem()
	if gtr, ok := concrete.Interface().(*ast.GenericTypeRef); ok {
		m.rewrite(reflect.ValueOf(gtr.TypeArgs))
		mangled := m.ensureSpecialized(gtr.Base.Value, gtr.TypeArgs, gtr.Base.Pos(), gtr.Base.End())
		if v.CanSet() {
			v.Set(reflect.ValueOf(identForMangled(gtr, mangled)))
		}
		return
	}
	m.rewrite(concrete)
}

// rewritePtr handles a pointer-typed slot, rewriting generic type references on
// TypeAnnotation and NewExpression nodes in place after recursing into children.
func (m *monomorphizer) rewritePtr(v reflect.Value) {
	if v.IsNil() {
		return
	}
	switch node := v.Interface().(type) {
	case *ast.UnitDeclaration:
		return
	case *ast.BlockStatement:
		m.rewriteBlock(node)
	case *ast.TypeAnnotation:
		m.rewrite(v.Elem()) // rewrite children (InlineType, nested TypeArgs) first
		if len(node.TypeArgs) > 0 && m.isTemplate(node.Name) {
			node.Name = m.ensureSpecialized(node.Name, node.TypeArgs, node.Pos(), node.End())
			node.TypeArgs = nil
		}
	case *ast.NewExpression:
		m.rewrite(v.Elem())
		if node.ClassName == nil {
			return
		}
		if owner, tpl := m.lookup(node.ClassName.Value); owner != nil {
			if len(node.TypeArgs) == 0 {
				node.MissingTypeArgs = true
				return
			}
			node.InvalidTypeArgs = len(node.TypeArgs) != len(tpl.params)
			node.ClassName.Value = m.ensureSpecialized(node.ClassName.Value, node.TypeArgs, node.ClassName.Pos(), node.ClassName.End())
			node.TypeArgs = nil
		}
	case *ast.Identifier:
		// An identifier carries TypeArgs only where a generic instantiation has
		// no TypeAnnotation to hold it — a class declaration's parent/interface
		// list, e.g. `class (ITest<Integer>)`.
		m.rewrite(v.Elem())
		if len(node.TypeArgs) > 0 && m.isTemplate(node.Value) {
			node.Value = m.ensureSpecialized(node.Value, node.TypeArgs, node.Pos(), node.End())
			node.TypeArgs = nil
		}
	default:
		m.rewrite(v.Elem())
	}
}

// identForMangled builds an identifier that stands in for a GenericTypeRef after
// specialization, carrying the mangled concrete name.
func identForMangled(gtr *ast.GenericTypeRef, mangled string) *ast.Identifier {
	tok := gtr.Token
	if gtr.Base != nil {
		tok = gtr.Base.Token
	}
	return &ast.Identifier{
		BaseNode: ast.BaseNode{Token: tok},
		Value:    mangled,
	}
}
