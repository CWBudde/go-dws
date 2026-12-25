package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// boundMethodOverloads preserves the signature selected in the caller's scope.
// Re-ranking by runtime argument types alone could prefer an inaccessible
// overload. Match against the receiver's methods so overrides still dispatch.
func (e *Evaluator) boundMethodOverloads(node ast.Node, methods []*runtime.MethodMetadata, ctx *ExecutionContext) []*runtime.MethodMetadata {
	if len(methods) < 2 || e.SemanticInfo() == nil {
		return methods
	}
	if method := e.boundClassMethod(node, methods, ctx); method != nil {
		return []*runtime.MethodMetadata{method}
	}
	var name *ast.Identifier
	switch call := node.(type) {
	case *ast.MethodCallExpression:
		if call != nil {
			name = call.Method
		}
	case *ast.InheritedExpression:
		if call != nil {
			name = call.Method
		}
	}
	if name == nil {
		return methods
	}
	if selected, ok := e.SemanticInfo().GetResolvedType(name).(*types.FunctionType); ok && selected != nil {
		for i, method := range methods {
			if signature := e.callableFunctionType(method, ctx); signature != nil && types.SignaturesEqual(signature, selected) {
				return methods[i : i+1]
			}
		}
	}
	return methods
}

// selectCallableOverload keeps the selected canonical binding through dispatch.
func (e *Evaluator) selectCallableOverload(className, methodName string, overloads []*runtime.MethodMetadata, args []Value, ctx *ExecutionContext) (*runtime.MethodMetadata, error) {
	return e.selectWrittenOverload(className, methodName, overloads, args, nil, ctx)
}

// selectConstructorOverload honors a checked constructor or class-method binding.
// The unchecked fallback needs the written @Routine expression to bind storage.
func (e *Evaluator) selectConstructorOverload(className, name string, overloads []*runtime.MethodMetadata, args []Value, node ast.Node, ctx *ExecutionContext) (*runtime.MethodMetadata, error) {
	if method := e.boundClassMethod(node, overloads, ctx); method != nil {
		return method, nil
	}
	var written []ast.Expression
	if call, ok := node.(*ast.NewExpression); ok && call != nil {
		written = call.Arguments
	}
	return e.selectWrittenOverload(className, name, overloads, args, written, ctx)
}

func (e *Evaluator) selectWrittenOverload(className, methodName string, overloads []*runtime.MethodMetadata, args []Value, written []ast.Expression, ctx *ExecutionContext) (*runtime.MethodMetadata, error) {
	if len(overloads) == 0 {
		return nil, fmt.Errorf("method '%s' not found in class '%s'", methodName, className)
	}
	if len(overloads) == 1 {
		return overloads[0], nil
	}
	argumentTypes := make([]types.Type, len(args))
	for i, argument := range args {
		argumentTypes[i] = e.runtimeValueType(argument)
	}
	storageTypes := preparedStorageTypes(args, argumentTypes, written)
	candidates := make([]types.Type, 0, len(overloads))
	bindings := make([]*runtime.MethodMetadata, 0, len(overloads))
	for _, method := range overloads {
		if signature := e.callableFunctionType(method, ctx); signature != nil {
			candidates = append(candidates, signature)
			bindings = append(bindings, method)
		}
	}
	if len(candidates) != 0 {
		if selected, err := types.ResolveOverloadWithStorage(candidates, argumentTypes, storageTypes); err == nil {
			return bindings[selected], nil
		}
	}
	// Preserve unchecked execution's argument-count and default-parameter fallback.
	for _, method := range overloads {
		if method != nil && method.ParamCount() == len(args) {
			return method, nil
		}
	}
	for _, method := range overloads {
		if method != nil && len(args) <= method.ParamCount() && len(args) >= method.RequiredParamCount() {
			return method, nil
		}
	}
	return overloads[0], nil
}

func (e *Evaluator) callableFunctionType(method *runtime.MethodMetadata, ctx *ExecutionContext) *types.FunctionType {
	if method == nil {
		return nil
	}
	parameters := make([]types.Type, len(method.Parameters))
	names := make([]string, len(parameters))
	defaults := make([]any, len(parameters))
	lazy := make([]bool, len(parameters))
	byRef := make([]bool, len(parameters))
	constant := make([]bool, len(parameters))
	for i, parameter := range method.Parameters {
		if parameter.Type == nil {
			if method.Declaration != nil {
				return e.extractMethodType(method.Declaration, ctx)
			}
			return nil
		}
		parameters[i], names[i], defaults[i] = parameter.Type, parameter.Name, parameter.DefaultValue
		lazy[i], byRef[i], constant[i] = parameter.IsLazy, parameter.ByRef, parameter.IsConst
	}
	result := method.ReturnType
	if result == nil {
		if method.IsFunction() && method.Declaration != nil {
			return e.extractMethodType(method.Declaration, ctx)
		}
		result = types.VOID
	}
	return types.NewFunctionTypeWithMetadata(parameters, names, defaults, lazy, byRef, constant, result)
}
