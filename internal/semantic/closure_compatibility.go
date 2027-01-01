package semantic

import (
	"fmt"
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// SetDWScriptCompatibility enables DWScript checks for language extensions.
func (a *Analyzer) SetDWScriptCompatibility(enabled bool) {
	a.dwscriptCompatibility = enabled
}

// SetAllowClosures permits captures and addresses of nested routines even
// under DWScript compatibility checking (coAllowClosures).
func (a *Analyzer) SetAllowClosures(enabled bool) {
	a.allowClosures = enabled
}

// declaredInRoutine distinguishes a nested routine from a top-level routine
// reached through one or more block scopes.
func (st *SymbolTable) declaredInRoutine(sym *Symbol) bool {
	for scope := st; scope != nil; scope = scope.outer {
		local, ok := scope.findLocal(sym.Name)
		if !ok {
			continue
		}
		if local != sym {
			return false
		}
		for owner := scope; owner != nil; owner = owner.outer {
			if owner.routineBoundary {
				return true
			}
		}
		return false
	}
	return false
}

func (a *Analyzer) reportLocalDelegate(pos token.Position) {
	a.addStructuredError(NewGenericError(pos, "Local procedure/function cannot be used as delegate"))
}

// WrapUpFunctionRead checks a nested routine when it is converted to a
// delegate. A normal call in its enclosing routine remains valid.
func (a *Analyzer) checkLocalDelegate(id *ast.Identifier) {
	if !a.dwscriptCompatibility || a.allowClosures || a.inLambda {
		return
	}
	sym, ok := a.symbols.Resolve(id.Value)
	if !ok || !a.symbols.declaredInRoutine(sym) {
		return
	}
	if _, routine := sym.Type.(*types.FunctionType); routine || sym.IsOverloadSet {
		a.reportLocalDelegate(id.Pos())
	} else if sym.localLambda {
		// A variable inferred from an anonymous routine keeps the routine's
		// level. The pointer read is anchored at the token after the variable.
		a.reportLocalDelegate(identifierLookaheadPos(id))
	}
}

// CheckForClosure visits the completed body, reporting each use in source
// order. Keep the evaluator's unique list of captured names independent.
func (a *Analyzer) checkLambdaCaptures(body *ast.BlockStatement, scope *SymbolTable) {
	if !a.dwscriptCompatibility || body == nil {
		return
	}
	ast.Walk(closureVisitor{analyzer: a, scope: scope, locals: make(map[string]bool)}, body)
}

// Inferred lambda bodies may only have had their return expressions analyzed.
// Track declarations in source order, including shadowing in nested blocks.
type closureVisitor struct {
	analyzer *Analyzer
	scope    *SymbolTable
	locals   map[string]bool
	label    *ast.Identifier
	captures map[string]bool
}

// JavaScript lambdas may escape. Collect actual lexical uses, including
// writes, with the same shadowing rules used for closure diagnostics.
// The receiver is bound separately by the lowerer.
func scriptCaptures(body *ast.BlockStatement, scope *SymbolTable) []string {
	v := closureVisitor{scope: scope, locals: make(map[string]bool), captures: make(map[string]bool)}
	ast.Walk(v, body)
	return slices.Sorted(maps.Keys(v.captures))
}

func (v closureVisitor) reference(name string) {
	key := ident.Normalize(name)
	if v.locals[key] || key == "result" || v.scope.IsDeclaredInCurrentScope(name) {
		return
	}
	if _, ok := v.scope.outer.Resolve(name); ok {
		v.captures[key] = true
	}
}

func (v closureVisitor) capture(name string, pos token.Position) {
	v.analyzer.addStructuredError(NewGenericError(pos, fmt.Sprintf(`Symbol "%s" cannot be captured`, name)))
}

func (v closureVisitor) implicitSelf(name string) bool {
	a := v.analyzer
	c := a.currentClass
	if c == nil || a.inClassMethod {
		return false
	}
	prop, property := c.GetProperty(name)
	return (property && !prop.ClassReader) || (c.HasMethod(name) && !a.isClassMethodInHierarchy(c, name))
}

func (v closureVisitor) check(id *ast.Identifier) {
	if _, ok := v.scope.findLocal(id.Value); ok {
		return
	}
	sym, ok := v.scope.outer.Resolve(id.Value)
	if !ok {
		if v.implicitSelf(id.Value) {
			v.capture("Self", id.Pos())
		}
		return
	}
	if _, routine := sym.Type.(*types.FunctionType); routine || sym.IsOverloadSet {
		if v.scope.outer.declaredInRoutine(sym) {
			v.analyzer.reportLocalDelegate(id.Pos())
		}
		return
	}
	if sym.ClassFieldOwner != nil || sym.recordProperty != nil {
		v.capture("Self", id.Pos())
	} else if isCaptureVariable(sym) {
		v.capture(sym.Name, id.Pos())
	}
}

func isCaptureVariable(sym *Symbol) bool {
	return !sym.IsConst && !sym.IsEnumTypeName && !sym.IsRecordTypeName && sym.EnumElement == nil &&
		!sym.lazyParameter && !sym.methodScopeMember && !sym.lookupOnly
}

func (v closureVisitor) declare(value ast.Expression, names ...*ast.Identifier) {
	if value != nil {
		ast.Walk(v, value)
	}
	for _, name := range names {
		if name != nil {
			v.locals[ident.Normalize(name.Value)] = true
		}
	}
}

func (v closureVisitor) loop(inline bool, name *ast.Identifier, body ast.Statement, bounds ...ast.Expression) ast.Visitor {
	if !inline || name == nil {
		return v
	}
	// The collection (or bounds) may refer to a name from the outer scope.
	if v.captures != nil {
		for _, expr := range bounds {
			if expr != nil {
				ast.Walk(v, expr)
			}
		}
	}
	v.locals = maps.Clone(v.locals)
	v.locals[ident.Normalize(name.Value)] = true
	if v.captures == nil {
		return v
	}
	ast.Walk(v, body)
	return nil
}

func (v closureVisitor) use(node ast.Node) {
	switch n := node.(type) {
	case *ast.SelfExpression:
		if v.captures == nil {
			v.capture("Self", n.Pos())
		}
	case *ast.Identifier:
		if n == v.label || v.locals[ident.Normalize(n.Value)] {
			return
		}
		if v.captures != nil {
			v.reference(n.Value)
		} else {
			v.check(n)
		}
	}
}

// Visit walks expression uses and keeps declaration and member labels out of the capture list.
func (v closureVisitor) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.LambdaExpression:
		if v.captures != nil {
			for _, name := range n.CapturedVars {
				v.reference(name)
			}
		}
		return nil
	case *ast.FunctionDecl:
		return nil
	case *ast.BlockStatement:
		if !n.SharesEnclosingScope {
			v.locals = maps.Clone(v.locals)
		}
	case *ast.MemberAccessExpression:
		v.label = n.Member
	case *ast.MethodCallExpression:
		v.label = n.Method
	case *ast.VarDeclStatement:
		v.declare(n.Value, n.Names...)
		return nil
	case *ast.ConstDecl:
		v.declare(n.Value, n.Name)
		return nil
	case *ast.ForStatement:
		return v.loop(n.InlineVar, n.Variable, n.Body, n.Start, n.EndValue, n.Step)
	case *ast.ForInStatement:
		return v.loop(n.InlineVar, n.Variable, n.Body, n.Collection, n.Step)
	default:
		v.use(node)
	}
	return v
}
