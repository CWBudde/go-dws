package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Value to Type Conversion
// ============================================================================

// GetValueType converts a runtime Value to its corresponding types.Type.
// Returns nil for values that don't have a corresponding semantic type (e.g., nil, unassigned).
//
// This is used for array literal type inference where we need to determine
// the element type from the runtime values.
//
// Mapping:
//   - IntegerValue → types.INTEGER
//   - FloatValue → types.FLOAT
//   - StringValue → types.STRING
//   - BooleanValue → types.BOOLEAN
//   - NilValue → nil (context-dependent)
//   - ArrayValue → types.ArrayType (with element type)
//   - RecordValue → types.RecordType
//   - ObjectInstance → types.Class (the object's class)
//   - VariantValue → unwrap to underlying type
//   - EnumValue → types.EnumType
//   - SetValue → types.SetType
//   - NullValue/UnassignedValue → nil
func GetValueType(val Value) types.Type {
	switch runtime.KindOf(val) {
	case runtime.KindNil, runtime.KindNull, runtime.KindUnassigned:
		return nil
	case runtime.KindVariant:
		return unwrapVariantType(val)
	default:
		return runtime.LanguageType(val)
	}
}

// unwrapVariantType unwraps a Variant value to get its actual type.
// This uses a type-safe interface check for VariantWrapper.
func unwrapVariantType(val Value) types.Type {
	// Check if the value implements the VariantWrapper interface
	// This interface is defined in runtime package to avoid circular imports
	type VariantWrapper interface {
		UnwrapVariant() Value
	}

	if wrapper, ok := val.(VariantWrapper); ok {
		// Unwrap and recursively get the type
		unwrapped := wrapper.UnwrapVariant()
		return GetValueType(unwrapped)
	}

	// Variant with unknown content - fallback to Variant type
	return types.VARIANT
}

// ============================================================================
// Function Pointer Creation Helpers
// ============================================================================

// createFunctionPointerFromDecl creates a FunctionPointerValue from a function declaration.
// This is a simple wrapper that creates a function pointer without type information.
func createFunctionPointerFromDecl(fn *ast.FunctionDecl, closure any) Value {
	return &runtime.FunctionPointerValue{
		Function: fn,
		Closure:  closure,
	}
}

// A local routine points into the activation that declared it. Top-level
// functions and methods use their unit environment instead.
func (e *Evaluator) localRoutinePointer(set *LocalFunctionSet, expected *types.FunctionPointerType, ctx *ExecutionContext) Value {
	for _, fn := range set.Decls {
		signature := e.buildFunctionPointerType(fn, ctx)
		if expected != nil && (signature == nil || !expected.Equals(signature)) {
			continue
		}
		pointer := &runtime.FunctionPointerValue{
			Function:    fn,
			Closure:     set.env,
			PointerType: signature,
		}
		e.captureClosure(pointer, set.env, ctx)
		return pointer
	}
	return nil
}

// In unchecked code the destination still distinguishes a local routine
// used as a callback from a zero-argument call that returns a callback.
func (e *Evaluator) localCallback(expr ast.Expression, expected types.Type, ctx *ExecutionContext) Value {
	id, ok := expr.(*ast.Identifier)
	if !ok || e.resolvedSemanticType(id) != nil {
		return nil
	}
	signature, ok := types.GetUnderlyingType(expected).(*types.FunctionPointerType)
	if !ok || signature == nil {
		return nil
	}
	if set := e.lookupLocalFunctions(id.Value, ctx); set != nil {
		return e.localRoutinePointer(set, signature, ctx)
	}
	// In an unchecked typed initializer a numeric overload is a routine
	// reference. Use ordinary address lookup so a shadow still wins.
	if (ident.Equal(id.Value, "Abs") || ident.Equal(id.Value, "Sqr")) && len(signature.Parameters) == 1 {
		if _, exists := ctx.Env().Get(id.Value); !exists {
			return e.VisitAddressOfExpression(&ast.AddressOfExpression{BaseNode: id.BaseNode, Operator: id}, ctx)
		}
	}
	return nil
}

func (e *Evaluator) localCallbackForSlot(slot variableSlot, id *ast.Identifier, ctx *ExecutionContext) Value {
	if e.resolvedSemanticType(id) != nil {
		return nil
	}
	set := e.lookupLocalFunctions(id.Value, ctx)
	if set == nil {
		return nil
	}
	current, _ := slot.get()
	if ref, ok := current.(ReferenceAccessor); ok {
		value, err := ref.Dereference()
		if err != nil {
			if raised, handled := e.raiseBoundExceededError(err, ctx); handled {
				return raised
			}
			return e.newError(slot.id, "%s", err.Error())
		}
		current = value
	}
	if pointer, ok := current.(*runtime.FunctionPointerValue); ok && pointer.PointerType != nil {
		return e.localRoutinePointer(set, pointer.PointerType, ctx)
	}
	return nil
}

// Inspect the type of a destination without evaluating its receiver, index
// or property getters. The ordinary assignment path evaluates those once.
func (e *Evaluator) storedTargetType(expr ast.Expression, ctx *ExecutionContext) types.Type {
	if slot, ok := e.variableSlot(expr, ctx); ok {
		value, _ := slot.get()
		return runtime.LanguageType(value)
	}
	switch target := expr.(type) {
	case *ast.IndexExpression:
		switch t := types.GetUnderlyingType(e.storedTargetType(target.Left, ctx)).(type) {
		case *types.ArrayType:
			return t.ElementType
		case *types.AssociativeArrayType:
			return t.ElementType
		}
	case *ast.MemberAccessExpression:
		name := target.Member.Value
		if slot, ok := e.variableSlot(target.Object, ctx); ok {
			receiver, _ := slot.get()
			if obj, ok := receiver.(*runtime.ObjectInstance); ok && obj.Class != nil {
				if field := runtime.LookupFieldInHierarchy(obj.Class.GetMetadata(), ident.Normalize(name)); field != nil {
					return field.Type
				}
			}
		}
		switch t := types.GetUnderlyingType(e.storedTargetType(target.Object, ctx)).(type) {
		case *types.RecordType:
			return t.GetFieldType(name)
		case *types.ClassType:
			field, _ := t.GetField(name)
			return field
		}
	}
	return nil
}

// buildFunctionPointerType resolves a function's declared signature without parsing display text.
func (e *Evaluator) buildFunctionPointerType(fn *ast.FunctionDecl, ctx *ExecutionContext) *types.FunctionPointerType {
	paramTypes := make([]types.Type, len(fn.Parameters))
	for i, parameter := range fn.Parameters {
		resolved, err := e.ResolveTypeFromAnnotation(parameter.Type, ctx)
		if err != nil || resolved == nil {
			return nil
		}
		paramTypes[i] = resolved
	}
	var returnType types.Type
	if fn.ReturnType != nil {
		resolved, err := e.ResolveTypeFromAnnotation(fn.ReturnType, ctx)
		if err != nil || resolved == nil {
			return nil
		}
		returnType = resolved
	}
	return pointerSignature(fn.Parameters, paramTypes, returnType)
}

func pointerSignature(params []*ast.Parameter, paramTypes []types.Type, returnType types.Type) *types.FunctionPointerType {
	signature := types.NewFunctionPointerType(paramTypes, returnType)
	for i, param := range params {
		if !param.ByRef && !param.IsConst && !param.IsLazy {
			continue
		}
		if signature.VarParams == nil {
			signature.VarParams = make([]bool, len(params))
			signature.ConstParams = make([]bool, len(params))
			signature.LazyParams = make([]bool, len(params))
		}
		signature.VarParams[i] = param.ByRef
		signature.ConstParams[i] = param.IsConst
		signature.LazyParams[i] = param.IsLazy
	}
	return signature
}

// createFunctionPointerFromDecl creates a FunctionPointerValue from a method declaration.
// The methodDecl parameter is any to support both ClassMetaValue and ObjectValue callback signatures.
func (e *Evaluator) createFunctionPointerFromDecl(methodDecl any, selfObject Value, ctx *ExecutionContext) Value {
	var fn *ast.FunctionDecl
	var callable *runtime.MethodMetadata
	switch method := methodDecl.(type) {
	case *runtime.MethodMetadata:
		callable = method
		fn = runtime.MethodDeclaration(method)
	case *ast.FunctionDecl:
		fn = method
	}
	if fn == nil {
		return e.newError(nil, "internal error: expected callable declaration, got %T", methodDecl)
	}

	pointerType := e.buildFunctionPointerType(fn, ctx)
	if callable != nil {
		fn = nil
	}
	return &runtime.FunctionPointerValue{
		Callable:    callable,
		Function:    fn,
		Closure:     ctx.Env(),
		SelfObject:  selfObject,
		PointerType: pointerType,
	}
}
