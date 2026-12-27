package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// captureClosure binds free names to this activation. The same AST may run
// repeatedly, including without semantic analysis, so keep all state per pointer.
func (e *Evaluator) captureClosure(fp *runtime.FunctionPointerValue, env *runtime.Environment, ctx *ExecutionContext) {
	v := captureVisitor{e: e, fp: fp, env: env, ctx: ctx, seen: make(map[captureSite]bool)}
	if fp.Lambda != nil {
		ast.Walk(v, fp.Lambda)
	} else if fp.Function != nil {
		v.routine(fp.Function)
	}
}

// A scope models bindings that will exist when the closure runs. A nil
// declaration list denotes a variable. Local routines are followed on use
// so an unused declaration cannot keep unrelated variables alive.
type captureScope struct {
	outer *captureScope
	names map[string][]*ast.FunctionDecl
}

// Recursive calls may forward the same argument syntax from different frames.
type captureSite struct {
	node ast.Node
	env  *runtime.Environment
}

type captureVisitor struct {
	e     *Evaluator
	fp    *runtime.FunctionPointerValue
	env   *runtime.Environment
	ctx   *ExecutionContext
	scope *captureScope
	seen  map[captureSite]bool
	label *ast.Identifier
}

func (v captureVisitor) child() captureVisitor {
	v.scope = &captureScope{outer: v.scope, names: make(map[string][]*ast.FunctionDecl)}
	return v
}

func (v captureVisitor) declare(names ...*ast.Identifier) {
	for _, name := range names {
		if name != nil {
			v.scope.names[ident.Normalize(name.Value)] = nil
		}
	}
}

func (v captureVisitor) parameters(params []*ast.Parameter, result bool) captureVisitor {
	v = v.child()
	for _, param := range params {
		v.declare(param.Name)
	}
	if result {
		v.scope.names["result"] = nil
	}
	return v
}

func (v captureVisitor) routine(fn *ast.FunctionDecl) {
	site := captureSite{fn, v.env}
	if fn.Body == nil || v.seen[site] {
		return
	}
	v.seen[site] = true
	for _, param := range fn.Parameters {
		ast.Walk(v, param.DefaultValue)
	}
	v = v.parameters(fn.Parameters, fn.ReturnType != nil)
	if fn.ReturnType != nil {
		v.declare(fn.Name)
	}
	if fn.PreConditions != nil {
		ast.Walk(v, fn.PreConditions)
	}
	ast.Walk(v, fn.Body)
	if fn.PostConditions != nil {
		ast.Walk(v, fn.PostConditions)
	}
}

// An unchecked call with only literals has a fixed target too. Use the same
// ranking as ResolveOverloadMultiple without evaluating any argument.
func (v captureVisitor) literalOverload(decls []*ast.FunctionDecl, args []ast.Expression) *ast.FunctionDecl {
	argTypes := make([]types.Type, len(args))
	for i, arg := range args {
		switch arg.(type) {
		case *ast.IntegerLiteral:
			argTypes[i] = types.INTEGER
		case *ast.FloatLiteral:
			argTypes[i] = types.FLOAT
		case *ast.StringLiteral, *ast.CharLiteral:
			argTypes[i] = types.STRING
		case *ast.BooleanLiteral:
			argTypes[i] = types.BOOLEAN
		case *ast.NilLiteral:
			argTypes[i] = types.NIL
		default:
			return nil
		}
	}
	candidates := make([]types.Type, len(decls))
	for i, decl := range decls {
		signature := v.e.extractFunctionType(decl, v.ctx)
		if signature == nil {
			return nil
		}
		candidates[i] = signature
	}
	selected, err := types.ResolveOverload(candidates, argTypes)
	if err != nil {
		return nil
	}
	return decls[selected]
}

// Follow the selected overload when it is known. For dynamic dispatch keep
// all arity-compatible candidates as their argument types may change.
func (v captureVisitor) routines(id *ast.Identifier, call *ast.CallExpression, decls []*ast.FunctionDecl) {
	if len(decls) > 1 {
		var selected *ast.FunctionDecl
		if binding, ok := v.e.overloadBinding(id); ok {
			if binding.Builtin {
				return
			}
			selected = v.e.boundRoutine(binding, decls, v.ctx)
		} else if call != nil {
			selected = v.literalOverload(decls, call.Arguments)
		}
		if selected != nil && selected.Body != nil {
			v.routine(selected)
			return
		}
	}
	for _, fn := range decls {
		if call == nil || recordMethodAcceptsArgCount(fn, len(call.Arguments)) {
			v.routine(fn)
		}
	}
}

// An explicit use is a call or @reference. A bare name can read the
// current function's Result alias instead.
func (v captureVisitor) use(id *ast.Identifier, call *ast.CallExpression, address bool) {
	name := id.Value
	key := ident.Normalize(name)
	for scope := v.scope; scope != nil; scope = scope.outer {
		if routines, ok := scope.names[key]; ok {
			v.scope = scope
			v.routines(id, call, routines)
			return
		}
	}

	// A call through a sibling routine uses its declaring frame, even when
	// the calling lambda has a parameter or local with the same spelling.
	if set := visibleLocalFunctions(v.env, name, call != nil || address); set != nil {
		v.env, v.scope = set.env, nil
		v.routines(id, call, set.Decls)
		return
	}
	if !v.fp.Capture(v.env, name) {
		if v.implicitSelf(key) {
			v.fp.Capture(v.env, "Self")
		}
		return
	}
	value, _ := v.env.Get(name)
	if arg, ok := value.(*lazyArgument); ok {
		v.lazy(arg)
	}
}

// A lazy argument is an unevaluated expression from the caller. Its names,
// including any implicit receiver, resolve in that caller's activation.
func (v captureVisitor) lazy(arg *lazyArgument) {
	site := captureSite{arg.expr, arg.env}
	if v.seen[site] {
		return
	}
	v.seen[site] = true
	v.env, v.scope, v.label = arg.env, nil, nil
	defer v.ctx.SetEnv(v.ctx.Env())
	v.ctx.SetEnv(arg.env)
	ast.Walk(v, arg.expr)
}

func (v captureVisitor) implicitSelf(name string) bool {
	self, ok := v.env.Get("Self")
	if !ok {
		return false
	}
	if rec, ok := self.(*runtime.RecordValue); ok {
		return rec.HasRecordMethod(name) || rec.HasRecordProperty(name)
	}
	return name == "classname" || name == "classtype" || v.e.identifierIsInstanceMember(name, v.ctx)
}

// Visit uses the generated child walk for ordinary expressions (including
// assignment targets). Declarations and loops need execution order, and member
// labels must never be treated as variable reads.
func (v captureVisitor) Visit(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.Identifier:
		if n != v.label {
			v.use(n, nil, false)
		}
	case *ast.CallExpression:
		if id, ok := n.Function.(*ast.Identifier); ok {
			v.use(id, n, false)
			v.label = id
		}
		return v
	case *ast.AddressOfExpression:
		if id, ok := n.Operator.(*ast.Identifier); ok {
			v.use(id, nil, true)
			return nil
		}
		return v
	case *ast.SelfExpression:
		v.fp.Capture(v.env, "Self")
	case *ast.InheritedExpression:
		v.fp.Capture(v.env, "Self")
		v.label = n.Method
		return v
	case *ast.MemberAccessExpression:
		v.label = n.Member
		return v
	case *ast.MethodCallExpression:
		v.label = n.Method
		return v
	case *ast.FieldInitializer:
		ast.Walk(v, n.Value)
	case *ast.FieldDecl:
		ast.Walk(v, n.InitValue)
	case *ast.RecordLiteralExpression:
		v.label = n.TypeName
		return v
	case ast.TypeExpression, *ast.Parameter, *ast.TypeDeclaration:
		return nil
	default:
		return v.visitScope(node)
	}
	return nil
}

func (v captureVisitor) visitScope(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.BlockStatement:
		if !n.SharesEnclosingScope {
			return v.child()
		}
		return v
	case *ast.VarDeclStatement:
		ast.Walk(v, n.Value)
		v.declare(n.Names...)
	case *ast.ConstDecl:
		ast.Walk(v, n.Value)
		v.declare(n.Name)
	case *ast.FunctionDecl:
		key := ident.Normalize(n.Name.Value)
		v.scope.names[key] = append(v.scope.names[key], n)
	case *ast.LambdaExpression:
		// Nested closures may first be created after the enclosing call exits.
		return v.parameters(n.Parameters, v.lambdaResult(n))
	case *ast.WithStatement:
		v = v.child()
		for _, decl := range n.Declarations {
			ast.Walk(v, decl)
		}
		ast.Walk(v, n.Body)
	case *ast.ExceptionHandler:
		v = v.child()
		v.declare(n.Variable)
		ast.Walk(v, n.Statement)
	default:
		return v.visitControlFlow(node)
	}
	return nil
}

// A branch can be a bare declaration. It cannot hide a free name on another
// path or after a conditional that might never execute. Visit case labels
// before their statements, as the evaluator does.
func (v captureVisitor) visitControlFlow(node ast.Node) ast.Visitor {
	switch n := node.(type) {
	case *ast.IfStatement:
		ast.Walk(v, n.Condition)
		ast.Walk(v.child(), n.Consequence)
		if n.Alternative != nil {
			ast.Walk(v.child(), n.Alternative)
		}
	case *ast.CaseStatement:
		ast.Walk(v, n.Expression)
		for _, branch := range n.Cases {
			for _, value := range branch.Values {
				ast.Walk(v, value)
			}
			ast.Walk(v.child(), branch.Statement)
		}
		if n.Else != nil {
			ast.Walk(v.child(), n.Else)
		}
	case *ast.WhileStatement:
		ast.Walk(v, n.Condition)
		ast.Walk(v.child(), n.Body)
	case *ast.ForStatement:
		ast.Walk(v, n.Start)
		v = v.child()
		v.declare(n.Variable)
		ast.Walk(v, n.EndValue)
		ast.Walk(v, n.Step)
		ast.Walk(v, n.Body)
	case *ast.ForInStatement:
		ast.Walk(v, n.Collection)
		ast.Walk(v, n.Step)
		v = v.child()
		if n.InlineVar {
			v.declare(n.Variable)
		} else {
			ast.Walk(v, n.Variable)
		}
		ast.Walk(v, n.Body)
	default:
		return v
	}
	return nil
}

// Match executeLambdaDirect, including contextually inferred return types.
func (v captureVisitor) lambdaResult(n *ast.LambdaExpression) bool {
	sig, ok := types.GetUnderlyingType(v.e.resolvedSemanticType(n)).(*types.FunctionPointerType)
	return n.ReturnType != nil || n.IsShorthand || ok && sig != nil && sig.ReturnType != nil
}
