package evaluator

import (
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// boundMethodOverloads preserves the signature selected in the caller's scope.
// Re-ranking by runtime argument types alone could prefer an inaccessible
// overload. Match against the receiver's methods so overrides still dispatch.
func (e *Evaluator) boundMethodOverloads(node ast.Node, methods []*runtime.MethodMetadata, ctx *ExecutionContext) []*runtime.MethodMetadata {
	if len(methods) < 2 {
		return methods
	}
	if e.SemanticInfo() == nil {
		return e.visibleMethodSlots(methods, ctx)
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
		return e.visibleMethodSlots(methods, ctx)
	}
	if selected, ok := e.SemanticInfo().GetResolvedType(name).(*types.FunctionType); ok && selected != nil {
		for i, method := range methods {
			if signature := e.callableFunctionType(method, ctx); signature != nil && types.SignaturesEqual(signature, selected) {
				return methods[i : i+1]
			}
		}
	}
	return e.visibleMethodSlots(methods, ctx)
}

// The list is derived-first. An override and its ancestor are one callable
// slot. Ranking both independently makes a writable argument ambiguous before
// dispatch. Distinct overloads, including value and var forms, stay visible.
func (e *Evaluator) visibleMethodSlots(methods []*runtime.MethodMetadata, ctx *ExecutionContext) []*runtime.MethodMetadata {
	copied := false
	for i := 0; i+1 < len(methods); i++ {
		child := methods[i]
		if child == nil || (!child.IsOverride && !child.IsReintroduce) || child.IsConstructor {
			continue
		}
		if !copied {
			methods = slices.Clone(methods)
			copied = true
		}
		remaining := slices.DeleteFunc(methods[i+1:], func(parent *runtime.MethodMetadata) bool {
			return e.sameOverrideSignature(child, parent, ctx) &&
				(parent.IsVirtual || parent.IsOverride || parent.IsAbstract || child.IsReintroduce)
		})
		methods = methods[:i+1+len(remaining)]
	}
	return methods
}

func (e *Evaluator) sameOverrideSignature(method, parent *runtime.MethodMetadata, ctx *ExecutionContext) bool {
	if method == nil || parent == nil || method.IsClassMethod != parent.IsClassMethod ||
		method.IsConstructor || parent.IsConstructor || method.ParamCount() != parent.ParamCount() {
		return false
	}
	if method.Owner != nil && method.Owner == parent.Owner {
		return false
	}
	childSig := e.callableFunctionType(method, ctx)
	parentSig := e.callableFunctionType(parent, ctx)
	return childSig != nil && parentSig != nil && types.SignaturesEqual(childSig, parentSig)
}

// overriddenMethod matches a bare inherited call by declaration. A
// nonvirtual redeclaration stops lookup even if an older ancestor has a
// virtual method with the same signature.
func (e *Evaluator) overriddenMethod(base runtime.IClassInfo, method *runtime.MethodMetadata, node *ast.InheritedExpression, ctx *ExecutionContext) *runtime.MethodMetadata {
	if base == nil {
		return nil
	}
	if checked := e.checkedReceiverMethod(base, method.Name, node, ctx); checked != nil {
		return checked
	}
	candidates := base.GetMethodOverloads(method.Name)
	if method.IsClassMethod {
		candidates = base.GetClassMethodOverloads(method.Name)
	}
	for _, candidate := range candidates {
		if !e.sameOverrideSignature(method, candidate, ctx) {
			continue
		}
		if candidate.IsVirtual || candidate.IsOverride || candidate.IsAbstract {
			return candidate
		}
		break
	}
	return nil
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
