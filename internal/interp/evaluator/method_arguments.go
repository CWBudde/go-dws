package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// methodArgumentReference retains the selected signature's type independently
// of the referenced storage. A later argument may resize the array before
// dispatch, but a stale reference must fail only when the method accesses it.
type methodArgumentReference struct {
	ReferenceAccessor
	argumentType types.Type
}

func (*methodArgumentReference) ValueKind() runtime.ValueKind { return runtime.KindReference }

// prepareVarMethodArguments resolves method signatures that require references
// before evaluating their arguments. Dispatch still owns execution, including
// virtual and statically bound method selection.
func (e *Evaluator) prepareVarMethodArguments(obj Value, node *ast.MethodCallExpression, ctx *ExecutionContext) (*ast.FunctionDecl, []Value, bool, error) {
	declarations := e.methodArgumentDeclarations(obj, node, ctx)
	return e.prepareMethodReferences(node.Method.Value, declarations, node.Arguments, node, ctx)
}

func (e *Evaluator) prepareMethodReferences(name string, declarations []*ast.FunctionDecl, arguments []ast.Expression, node ast.Node, ctx *ExecutionContext) (*ast.FunctionDecl, []Value, bool, error) {
	hasVar := false
	for _, declaration := range declarations {
		for _, parameter := range declaration.Parameters {
			hasVar = hasVar || parameter.ByRef
		}
	}
	if !hasVar {
		return nil, nil, false, nil
	}
	var selected *ast.FunctionDecl
	var cached []Value
	var err error
	if len(declarations) == 1 {
		selected = declarations[0]
		cached, err = e.ResolveOverloadFast(selected, arguments, ctx)
	} else {
		selected, cached, err = e.ResolveOverloadMultiple(name, declarations, arguments, ctx)
	}
	if err != nil {
		return nil, nil, true, err
	}
	prepared, err := e.PrepareUserFunctionArgs(selected, arguments, cached, ctx, node)
	if err != nil {
		return nil, nil, true, err
	}
	for index, argument := range prepared {
		if index >= len(selected.Parameters) || !selected.Parameters[index].ByRef {
			continue
		}
		reference, ok := argument.(ReferenceAccessor)
		if !ok {
			continue
		}
		argumentType, err := e.ResolveTypeFromAnnotation(selected.Parameters[index].Type, ctx)
		if err != nil {
			return nil, nil, true, err
		}
		prepared[index] = &methodArgumentReference{ReferenceAccessor: reference, argumentType: argumentType}
	}
	return selected, prepared, true, nil
}

// methodArgumentDeclarations collects the signatures visible to method dispatch.
func (e *Evaluator) methodArgumentDeclarations(obj Value, node *ast.MethodCallExpression, ctx *ExecutionContext) []*ast.FunctionDecl {
	var methods []*runtime.MethodMetadata
	name := node.Method.Value
	switch receiver := obj.(type) {
	case InterfaceInstanceValue:
		if underlying := receiver.GetUnderlyingObjectValue(); underlying != nil {
			return e.methodArgumentDeclarations(underlying, node, ctx)
		}
	case *runtime.RecordTypeValue:
		return receiver.ClassMethodOverloads[ident.Normalize(name)]
	case *runtime.RecordValue:
		return receiver.GetRecordMethodOverloads(name)
	case *runtime.ObjectInstance:
		if receiver.Class != nil {
			if _, method := e.staticallyDispatchedMethod(receiver.Class, name, len(node.Arguments), node, ctx); method != nil {
				methods = []*runtime.MethodMetadata{method}
			} else {
				methods = append(methods, receiver.Class.GetMethodOverloads(name)...)
				methods = append(methods, receiver.Class.GetClassMethodOverloads(name)...)
			}
		}
	case ClassMetaValue:
		if class := receiver.GetClassInfo(); class != nil {
			// Use the constructor set execution selects from, so preparation
			// cannot bind references for a hidden ancestor constructor.
			methods = append(methods, visibleConstructorOverloads(class, name)...)
			methods = append(methods, class.GetClassMethodOverloads(name)...)
		}
	}
	return e.boundMethodDeclarations(node, methods, ctx)
}

func (e *Evaluator) boundMethodDeclarations(node ast.Node, methods []*runtime.MethodMetadata, ctx *ExecutionContext) []*ast.FunctionDecl {
	var declarations []*ast.FunctionDecl
	for _, method := range e.boundMethodOverloads(node, methods, ctx) {
		if declaration := runtime.MethodDeclaration(method); declaration != nil {
			declarations = append(declarations, declaration)
		}
	}
	return declarations
}

// evalInheritedVarCall captures storage using the lexical parent's declarations
// before evaluating arguments. Invoke the selected body directly so a virtual
// override on Self cannot intercept the inherited call.
func (e *Evaluator) evalInheritedVarCall(self Value, node *ast.InheritedExpression, ctx *ExecutionContext) (Value, bool) {
	parent, _ := e.inheritedBaseClass(ctx)
	if parent == nil {
		return nil, false
	}
	name := node.Method.Value
	meta, classCall := self.(ClassMetaValue)
	var methods []*runtime.MethodMetadata
	if !classCall {
		methods = parent.GetMethodOverloads(name)
	}
	if len(methods) == 0 {
		methods = parent.GetClassMethodOverloads(name)
	}
	declarations := e.boundMethodDeclarations(node, methods, ctx)
	selected, args, handled, err := e.prepareMethodReferences(name, declarations, node.Arguments, node, ctx)
	if !handled {
		return nil, false
	}
	if ctx.Exception() != nil {
		return e.nilValue(), true
	}
	if err != nil {
		return e.newError(node, "%s", err.Error()), true
	}
	// Resolve metadata against the parent. Looking up the declaration on
	// Self by name and parameter types would select the override again.
	method := classMethodMetadata(parent, selected)
	if classCall {
		return e.executeClassMethodDirect(meta, method, args, node, ctx), true
	}
	return e.executeObjectMethodDirect(self, method, args, node, ctx), true
}
