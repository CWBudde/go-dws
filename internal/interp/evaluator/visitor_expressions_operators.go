package evaluator

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// This file contains visitor methods for operator expression AST nodes.
// Operators include binary operators (+, -, *, /, etc.) and unary operators (-, not, @).

// VisitBinaryExpression evaluates a binary expression (e.g., a + b, x == y).
func (e *Evaluator) VisitBinaryExpression(node *ast.BinaryExpression, ctx *ExecutionContext) Value {
	// Handle short-circuit operators first (special evaluation order)
	switch node.Operator {
	case "??":
		return e.evalCoalesceOp(node, ctx)
	case "and":
		return e.evalAndOp(node, ctx)
	case "or":
		return e.evalOrOp(node, ctx)
	case "implies":
		return e.evalImpliesOp(node, ctx)
	}

	// Evaluate both operands for non-short-circuit operators
	left := e.Eval(node.Left, ctx)
	if isError(left) {
		return left
	}
	if left == nil {
		return e.newError(node.Left, "left operand evaluated to nil")
	}

	if node.Operator == "in" {
		if elements, _, ok := ast.BracketElements(node.Right); ok {
			return e.evalInBracketList(left, elements, ctx)
		}
	}

	right := e.Eval(node.Right, ctx)
	if isError(right) {
		return right
	}
	if right == nil {
		return e.newError(node.Right, "right operand evaluated to nil")
	}

	// Try operator overloading first (custom operators for objects)
	if result, ok := e.tryBinaryOperator(node.Operator, left, right, node.Left, node.Right, node, ctx); ok {
		return result
	}

	// Handle 'in' operator (membership testing)
	if node.Operator == "in" {
		return e.evalInOperator(left, right, node, ctx)
	}

	// Keep the original symbol for overload resolution. Built-in ==
	// shares the coercions of =, while === requires the same payload type.
	op := node.Operator
	switch op {
	case "===":
		left, right = strictComparisonScalar(left), strictComparisonScalar(right)
		if !runtime.SameValueType(left, right) {
			return &runtime.BooleanValue{Value: false}
		}
		op = "="
	case "==":
		op = "="
	}

	// Handle operations based on operand types
	// Check for Variant FIRST (Variant operations take precedence)
	if runtime.KindOf(left) == runtime.KindVariant || runtime.KindOf(right) == runtime.KindVariant ||
		(isComparisonOperator(op) && (runtime.KindOf(left) == runtime.KindJSON || runtime.KindOf(right) == runtime.KindJSON)) {
		return e.evalVariantBinaryOp(op, left, right, node)
	}

	// Type-specific binary operations
	switch {
	case runtime.KindOf(left) == runtime.KindInteger && runtime.KindOf(right) == runtime.KindInteger:
		return e.evalIntegerBinaryOp(op, left, right, node)
	case runtime.KindOf(left) == runtime.KindBigInteger || runtime.KindOf(right) == runtime.KindBigInteger:
		return e.evalBigIntegerOp(op, left, right, node, ctx)

	case runtime.KindOf(left) == runtime.KindFloat || runtime.KindOf(right) == runtime.KindFloat:
		return e.evalFloatBinaryOp(op, left, right, node)

	case runtime.KindOf(left) == runtime.KindString && runtime.KindOf(right) == runtime.KindString:
		return e.evalStringBinaryOp(op, left, right, node)

	case runtime.KindOf(left) == runtime.KindSet && runtime.KindOf(right) == runtime.KindSet:
		return e.evalSetBinaryOp(op, left, right, node)

	// Array concatenation: array + array -> new dynamic array
	case runtime.KindOf(left) == runtime.KindArray && runtime.KindOf(right) == runtime.KindArray:
		return e.evalArrayBinaryOp(op, left, right, node)

	// Allow string concatenation with RTTI_TYPEINFO
	case (runtime.KindOf(left) == runtime.KindString && runtime.KindOf(right) == runtime.KindRTTITypeInfo) ||
		(runtime.KindOf(left) == runtime.KindRTTITypeInfo && runtime.KindOf(right) == runtime.KindString):
		if op == "+" {
			return &runtime.StringValue{Value: left.String() + right.String()}
		}
		return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())

	case runtime.KindOf(left) == runtime.KindBoolean && runtime.KindOf(right) == runtime.KindBoolean:
		return e.evalBooleanBinaryOp(op, left, right, node)

	// Enum comparisons
	case runtime.KindOf(left) == runtime.KindEnum && runtime.KindOf(right) == runtime.KindEnum:
		return e.evalEnumBinaryOp(op, left, right, node)

	// Object, interface, class, and nil comparisons (= and <>)
	case op == "=" || op == "<>":
		// An explicit class cast compares by the reference it wraps.
		left, right = unwrapTypeCast(left), unwrapTypeCast(right)
		// TDynArrayCmpEqualExpr compares an array against nil by length,
		// including an allocated array whose last item has been removed.
		if runtime.KindOf(left) == runtime.KindNil || runtime.KindOf(right) == runtime.KindNil {
			other := left
			if runtime.KindOf(left) == runtime.KindNil {
				other = right
			}
			if a, ok := other.(*runtime.ArrayValue); ok && a.ArrayType != nil && a.ArrayType.IsDynamic() {
				return &runtime.BooleanValue{Value: (len(a.Elements) == 0) == (op == "=")}
			}
		}
		// Validate type compatibility for equality operators
		// Reject primitive type mismatches
		if !areEqualityCompatible(left, right) {
			return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())
		}
		return e.evalEqualityComparison(op, left, right, node)

	default:
		return e.newError(node, "type mismatch: %s %s %s", left.Type(), op, right.Type())
	}
}

// VisitUnaryExpression evaluates a unary expression (e.g., -x, not b).
func (e *Evaluator) VisitUnaryExpression(node *ast.UnaryExpression, ctx *ExecutionContext) Value {
	// Evaluate the operand
	operand := e.Eval(node.Right, ctx)
	if isError(operand) {
		return operand
	}

	// Try operator overloading first (custom operators for objects)
	if result, ok := e.tryUnaryOperator(node.Operator, operand, node.Right, node, ctx); ok {
		return result
	}

	// Handle standard unary operators
	switch node.Operator {
	case "-":
		return e.evalMinusUnaryOp(operand, node)
	case "+":
		return e.evalPlusUnaryOp(operand, node)
	case "not":
		return e.evalNotUnaryOp(operand, node)
	default:
		return e.newError(node, "unknown operator: %s%s", node.Operator, operand.Type())
	}
}

// VisitAddressOfExpression evaluates an address-of expression (@funcName or @obj.method).
// Creates function/method pointers that can be called later or assigned to variables.
//
// **SYNTAX FORMS**:
//   - `@FunctionName` - Creates a function pointer to a standalone function
//   - `@object.MethodName` - Creates a method pointer bound to an object instance
//
// **FUNCTION POINTERS**:
//   - Regular function/procedure references
//   - Resolved via function registry (case-insensitive lookup)
//   - Typed references keep the overload selected by the analyzer
//   - The function pointer captures the closure environment
//
// **METHOD POINTERS** (procedure/function of object):
//   - Method references bound to a specific object instance
//   - The object is evaluated and stored in the pointer's SelfObject field
//   - When called, Self is bound to the captured object
//   - Enables callback patterns: `var callback: TNotifyEvent := @myObj.OnClick;`
//
// **TYPE INFORMATION**:
//   - Function pointers include type information (parameter types, return type)
//   - Method pointers are marked as "of object" type
//   - Used for type checking during assignment and calls
func (e *Evaluator) VisitAddressOfExpression(node *ast.AddressOfExpression, ctx *ExecutionContext) Value {
	if binding, bound := e.overloadBinding(node); bound && binding.Reference {
		return e.Eval(node.Operator, ctx)
	}
	// The operator should be an identifier (function/procedure name) or member access (for methods)
	switch operand := node.Operator.(type) {
	case *ast.Identifier:
		if info := e.SemanticInfo(); info != nil && info.IsStoredMember(operand) {
			return e.readImplicitStoredMember(operand, ctx)
		}
		// A variable holding a function pointer denotes that value, and `@f` is
		// the identity on it. The environment is consulted first so a local
		// variable shadowing a routine of the same name wins, matching how
		// VisitIdentifier and VisitCallExpression resolve names — otherwise the
		// analyzer and the evaluator would disagree under shadowing.
		if val, found := ctx.Env().Get(operand.Value); found {
			switch unwrapped := unwrapVariant(val).(type) {
			case *runtime.FunctionPointerValue:
				return unwrapped
			case *runtime.NilValue:
				return val
			}
		}

		if set := visibleLocalFunctions(ctx.Env(), operand.Value, true); set != nil && len(set.Decls) > 0 {
			return e.localRoutinePointer(set, nil, ctx)
		}

		// Match an ordinary call's lexical unit. A same-named private
		// routine from a different unit may be registered first.
		overloads := e.unqualifiedFunctions(operand, ctx)
		if len(overloads) == 0 {
			if pointer, found := e.addressOfImplicitSelfMember(node, operand, ctx); found {
				return pointer
			}
			if _, classMeta, ok := currentClassMetaValue(ctx); ok {
				if pointer, found := e.bindClassMethodPointer(classMeta, operand.Value, classMeta, ctx); found {
					return pointer
				}
			}
			// Check for builtin function
			if _, ok := builtins.DefaultRegistry.Lookup(operand.Value); ok {
				var pointerType *types.FunctionPointerType
				if sig, found := builtins.DefaultRegistry.GetSignature(operand.Value); found {
					// Create function pointer type from builtin signature
					var returnType types.Type
					if sig.ReturnType != nil && sig.ReturnType != types.VOID {
						returnType = sig.ReturnType
					}
					pointerType = types.NewFunctionPointerType(sig.ParamTypes, returnType)
					// Keep optional trailing parameters optional through the pointer.
					pointerType.MinArgs = sig.MinArgs
				}
				return &runtime.FunctionPointerValue{
					BuiltinName: operand.Value,
					PointerType: pointerType,
				}
			}
			return e.newError(node, "undefined function or procedure: %s", operand.Value)
		}

		// Untyped addresses retain the first visible declaration.
		function := overloads[0]

		// Build the function pointer type and create the value
		pointerType := e.buildFunctionPointerType(function, ctx)
		return &runtime.FunctionPointerValue{
			Function:    function,
			Closure:     ctx.Env(),
			PointerType: pointerType,
		}

	case *ast.MemberAccessExpression:
		return e.addressOfMember(node, operand, ctx)

	case *ast.GroupedExpression:
		return e.Eval(operand, ctx)

	default:
		return e.newError(node, "address-of operator requires function or method name, got %T", operand)
	}
}

// addressOfMember builds the pointer denoted by `@receiver.Member`. The receiver
// may be an object instance (a bound method pointer), or a class reference (a
// class-method pointer, or one of TObject's intrinsic parameterless members).
func (e *Evaluator) addressOfMember(node *ast.AddressOfExpression, operand *ast.MemberAccessExpression, ctx *ExecutionContext) Value {
	if info := e.SemanticInfo(); info != nil && (info.IsStoredMember(node) || info.IsMethodReference(operand.Member)) {
		return e.Eval(operand, ctx)
	}
	if unit := e.builtinNamespace(operand.Object, ctx); unit != "" {
		return e.unitBuiltinPointer(unit, operand.Member, node)
	}
	objectVal := e.Eval(operand.Object, ctx)
	if isError(objectVal) {
		return objectVal
	}
	return e.addressOfReceiverMember(node, objectVal, operand.Member.Value, ctx)
}

// addressOfImplicitSelfMember resolves `@Name` against the object Self inside
// a method body, ahead of builtins of the same name. A method binds to Self, and
// a field or property already holding a routine pointer is the identity.
func (e *Evaluator) addressOfImplicitSelfMember(node *ast.AddressOfExpression, operand *ast.Identifier, ctx *ExecutionContext) (Value, bool) {
	selfRaw, ok := ctx.Env().Get("Self")
	if !ok {
		return nil, false
	}
	self, ok := selfRaw.(ObjectValue)
	if !ok {
		return nil, false
	}
	name := operand.Value
	if self.HasMethod(name) || self.GetClassMethodDecl(name) != nil {
		return e.addressOfReceiverMember(node, self, name, ctx), true
	}
	if self.GetField(name) == nil && !self.HasProperty(name) {
		return nil, false
	}
	switch value := unwrapVariant(e.Eval(operand, ctx)).(type) {
	case *runtime.FunctionPointerValue, *runtime.NilValue:
		return value, true
	}
	return nil, false
}

// addressOfReceiverMember binds methodName on an evaluated receiver.
func (e *Evaluator) addressOfReceiverMember(node *ast.AddressOfExpression, objectVal Value, methodName string, ctx *ExecutionContext) Value {

	bindDecl := func(methodDecl *runtime.MethodMetadata) Value {
		return e.createFunctionPointerFromDecl(methodDecl, objectVal, ctx)
	}

	if classMeta, ok := objectVal.(ClassMetaValue); ok {
		if methodPtr, created := e.bindClassMethodPointer(classMeta, methodName, objectVal, ctx); created {
			return methodPtr
		}
		if isIntrinsicClassMemberName(methodName) {
			return e.newIntrinsicClassMemberPointer(objectVal, methodName, node, ctx)
		}
		return e.newError(node, "undefined class method: %s.%s", classMeta.GetClassName(), methodName)
	}

	if objVal, ok := objectVal.(ObjectValue); ok {
		if methodPtr, created := objVal.CreateMethodPointer(methodName, bindDecl); created {
			return methodPtr
		}
		if methodDecl := objVal.GetMethodDecl(methodName); methodDecl != nil {
			return e.createFunctionPointerFromDecl(methodDecl, objectVal, ctx)
		}
		// A class method reached through an instance binds the class reference,
		// and owns the name ahead of an intrinsic member of the same name.
		if methodDecl := objVal.GetClassMethodDecl(methodName); methodDecl != nil {
			return e.createFunctionPointerFromDecl(methodDecl, e.classSelfForInstance(objVal, objectVal), ctx)
		}
		if isIntrinsicClassMemberName(methodName) {
			return e.newIntrinsicClassMemberPointer(objectVal, methodName, node, ctx)
		}
		return e.newError(node, "undefined method: %s.%s", objVal.ClassName(), methodName)
	}

	// Non-object type - cannot create method pointer
	return e.newError(node, "method pointer requires an object instance, got %s", objectVal.Type())
}

// unwrapTypeCast returns the reference wrapped by an explicit class cast.
func unwrapTypeCast(v Value) Value {
	if cast, ok := v.(TypeCastAccessor); ok {
		return cast.GetWrappedValue()
	}
	return v
}
