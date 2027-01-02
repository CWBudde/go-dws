package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	ident "github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Expression Analysis
// ============================================================================

func isProcedureLikeOperandType(t types.Type) bool {
	if t == nil {
		return false
	}
	if t.Equals(types.VOID) {
		return true
	}
	_, isFuncPtr := types.GetUnderlyingType(t).(*types.FunctionPointerType)
	return isFuncPtr
}

// A failed specialization is reported at its use. Returning void lets
// assignment analysis diagnose the missing result at the template site.
func (a *Analyzer) invalidBinaryOperands(expr *ast.BinaryExpression, left, right types.Type) types.Type {
	if a.currentClass != nil && a.currentClass.SpecializationPos.IsValid() {
		err := NewGenericError(a.currentClass.SpecializationPos, fmt.Sprintf(
			`No available specialization of operator "%s" for types "%s" and "%s"`, expr.Operator, semanticTypeNameForDiagnostic(left), semanticTypeNameForDiagnostic(right)))
		err.Type = ErrorGenericOperator
		a.addStructuredError(err)
		return types.VOID
	}
	a.addOperandMismatchError(expr.Token.Pos, left, right)
	return nil
}

func (a *Analyzer) addOperandMismatchError(pos token.Position, leftType, rightType types.Type) {
	if isProcedureLikeOperandType(leftType) || isProcedureLikeOperandType(rightType) {
		a.addStructuredError(NewIncompatibleOperandsError(pos))
		return
	}
	a.addStructuredError(NewInvalidOperandsError(pos))
}

func implicitValueContextType(t types.Type) types.Type {
	if implicitType := implicitCallReturnTypeFromType(t); implicitType != nil {
		return implicitType
	}
	switch ptr := types.GetUnderlyingType(t).(type) {
	case *types.FunctionPointerType:
		if len(ptr.Parameters) == 0 {
			if ptr.ReturnType == nil {
				return types.VOID
			}
			return ptr.ReturnType
		}
	case *types.MethodPointerType:
		if len(ptr.Parameters) == 0 {
			if ptr.ReturnType == nil {
				return types.VOID
			}
			return ptr.ReturnType
		}
	}
	return nil
}

func (a *Analyzer) analyzeIdentifier(identifier *ast.Identifier) types.Type {
	return a.analyzeIdentifierWithExpectedType(identifier, nil)
}

// A bare instance method can supply a bound delegate. If only its return
// type matches, call the factory now even when it returns a method pointer.
func (a *Analyzer) instanceMethodReadType(id *ast.Identifier, method *types.FunctionType, expected types.Type) types.Type {
	if len(method.Parameters) > 0 {
		return methodPointerFromFunctionType(method)
	}
	if types.IsPointerType(expected) {
		pointer := methodPointerFromFunctionType(method)
		if a.canAssignPointer(pointer, expected) {
			a.semanticInfo.SetMethodReference(id)
			return pointer
		}
	}
	if method.ReturnType == nil {
		return types.VOID
	}
	return method.ReturnType
}

//nolint:gocyclo // Existing identifier lookup chain preserves lexical and member precedence.
func (a *Analyzer) analyzeIdentifierWithExpectedType(identifier *ast.Identifier, expected types.Type) types.Type {
	// Handle built-in ExceptObject variable (holds current exception or nil)
	if identifier.Value == "ExceptObject" {
		if exceptionClass := a.getClassType("Exception"); exceptionClass != nil {
			return exceptionClass
		}
		// If Exception class doesn't exist (shouldn't happen), return nil
		a.addError("internal error: Exception class not found")
		return nil
	}

	// Built-in ClassName property
	if ident.Equal(identifier.Value, "ClassName") && a.currentClass != nil {
		declared := a.declaredMethodName(a.currentClass, identifier.Value)
		if declared == "" {
			declared = "ClassName"
		}
		a.addIdentifierCaseHint(identifier, declared)
		a.recordSymbolUsage(identifier.Value, identifier.Token.Pos)
		return types.STRING
	}

	// Built-in ClassType metaclass reference
	if ident.Equal(identifier.Value, "ClassType") && a.currentClass != nil {
		if identifier.Value != "ClassType" {
			a.addCaseMismatchHint(identifier.Value, "ClassType", identifier.Token.Pos)
		}
		a.recordSymbolUsage(identifier.Value, identifier.Token.Pos)
		return types.NewClassOfType(a.currentClass)
	}

	// A local value can shadow a type name even when it uses the canonical
	// spelling. Resolve built-in types with the other types after lookup.
	sym, ok := a.symbols.Resolve(identifier.Value)
	if pointer, stored := a.implicitStoredMember(identifier, sym); stored {
		if pointer != nil {
			a.bindStoredMember(identifier, identifier, pointer)
		}
		return pointer
	}
	// The built-in JSON class is also in the type registry. When an
	// implicit Self member shadows it, continue to member lookup below.
	if !ok && (!ident.Equal(identifier.Value, "JSON") || a.isJSONNamespace(identifier)) {
		// Class name as identifier -> metaclass reference
		if classType := a.getClassType(identifier.Value); classType != nil {
			if classType.ForwardPos.IsValid() {
				a.addStructuredError(NewInheritanceError(identifier.Pos(),
					fmt.Sprintf(`Class "%s" isn't defined completely`, classType.Name)))
			}
			a.warnDeprecatedClassUsage(classType, identifier.Token.Pos)
			if classType.Name != identifier.Value && ident.Equal(classType.Name, identifier.Value) {
				a.addCaseMismatchHint(identifier.Value, classType.Name, identifier.Token.Pos)
			}
			return &types.ClassOfType{ClassType: classType}
		}
		if interfaceType := a.getInterfaceType(identifier.Value); interfaceType != nil {
			return interfaceType
		}
		if resolvedType, err := a.resolveType(identifier.Value); err == nil && resolvedType != nil {
			if meta := types.NewRecordMetaType(resolvedType); meta != nil {
				if identity, found := a.symbols.resolveIdentity(identifier.Value, true); found {
					a.addIdentifierCaseHint(identifier, identity.Name)
					a.warnDeprecatedSymbolUsage(identity, identifier.Token.Pos)
					a.recordSymbolUsage(identity.Name, identifier.Token.Pos)
					return meta
				}
			} else {
				return resolvedType
			}
		}
	}
	if !ok {
		if a.currentClass != nil {
			if !a.inIndexBase {
				if r, found := a.implicitPropertyRequest(nil, identifier, nil); found && r.prop.IsIndexed {
					return a.resolvePropertyRead(r)
				}
			}
			if a.inClassMethod {
				if _, exists := a.currentClass.GetField(identifier.Value); exists {
					a.addStructuredError(NewObjectReferenceNeededError(identifier.Token.Pos))
					return nil
				}
				if a.currentClass.HasMethod(identifier.Value) && !a.isClassMethodInHierarchy(a.currentClass, identifier.Value) {
					a.addStructuredError(NewClassMethodOrConstructorExpectedError(identifier.Pos()))
					return nil
				}
				if prop := a.visibleClassProperty(a.currentClass, identifier.Value); prop != nil {
					if !prop.ClassReader {
						a.reportImplicitPropertyReceiverError(identifier)
						return nil
					}
					if prop.ReadKind == types.PropAccessNone {
						a.addStructuredError(NewWriteOnlyPropertyError(identifier.Token.Pos, identifier.Value))
						return nil
					}
					a.bindScalarProperty(identifier, a.currentClass, prop, nil)
					return prop.Type
				}
			}

			// A class method may be invoked by bare name from within any method of
			// the same class (instance or class method) — it needs no Self instance
			// (func_ptr_class_meth: `SayHello;` inside a class method).
			if methodType, found := a.currentClass.GetMethod(identifier.Value); found &&
				a.isClassMethodInHierarchy(a.currentClass, identifier.Value) {
				a.addIdentifierCaseHint(identifier, a.declaredMethodName(a.currentClass, identifier.Value))
				a.recordClassMethodUsage(a.currentClass, identifier.Value)
				if ref := a.methodReferenceOverload(identifier, a.currentClass, expected, a.inClassMethod); ref != nil {
					return methodPointerFromFunctionType(ref.Signature)
				}
				if method := a.bareClassOverload(identifier, a.currentClass, expected, a.inClassMethod); method != nil {
					return method.Signature.ReturnType
				}
				if len(methodType.Parameters) == 0 {
					if methodType.ReturnType == nil || methodType.ReturnType.TypeKind() == "VOID" {
						return types.VOID
					}
					return methodType.ReturnType
				}
				return methodPointerFromFunctionType(methodType)
			}

			if !a.inClassMethod {
				// Check if identifier is a field of the current class (implicit Self, instance methods only)
				if fieldType, exists := a.currentClass.GetField(identifier.Value); exists {
					if !a.checkClassFieldReference(a.getFieldOwner(a.currentClass, identifier.Value), identifier) {
						return nil
					}
					return fieldType
				}

				if propInfo := a.visibleClassProperty(a.currentClass, identifier.Value); propInfo != nil {
					a.checkPropertyVisibility(a.currentClass, propInfo, identifier)
					if a.inPropertyExpr && ident.Equal(propInfo.Name, a.currentProperty) {
						a.addStructuredError(NewGenericError(identifier.Pos(), "Property cannot be read-accessed"))
						return nil
					}
					if propInfo.ReadKind == types.PropAccessNone {
						a.addStructuredError(NewWriteOnlyPropertyError(identifier.Token.Pos, identifier.Value))
						return nil
					}
					if !a.inIndexBase && len(a.getIndexedPropertyParamTypes(propInfo, a.currentClass)) > 0 {
						a.addMoreArgumentsExpected(identifier.Token.Pos)
					}
					a.bindScalarProperty(identifier, a.currentClass, propInfo, nil)
					return propInfo.Type
				}

				// Check methods in current class
				methodType, found := a.currentClass.GetMethod(identifier.Value)
				if found {
					a.addIdentifierCaseHint(identifier, a.declaredMethodName(a.currentClass, identifier.Value))
					if !a.checkClassMethodReference(a.getMethodOwner(a.currentClass, identifier.Value), identifier) {
						return nil
					}
					if ref := a.methodReferenceOverload(identifier, a.currentClass, expected, false); ref != nil {
						return methodPointerFromFunctionType(ref.Signature)
					}
					if method := a.bareClassOverload(identifier, a.currentClass, expected, false); method != nil {
						return method.Signature.ReturnType
					}
					return a.instanceMethodReadType(identifier, methodType, expected)
				}

				// Sibling constructor invoked by bare name from inside a method
				// body (e.g. "Create;" inside another constructor).
				if a.currentClass.HasConstructor(identifier.Value) {
					a.bareClassOverload(identifier, a.currentClass, expected, false)
					a.warnConstructorOnInstance(identifier.Pos())
					return types.VOID
				}
			}
		}

		// Check if identifier is a class constant (accessible from both instance and class methods)
		if a.currentClass != nil {
			if constType := a.findClassConstantWithVisibility(a.currentClass, identifier.Value); constType != nil {
				return constType
			}
			if a.getConstantOwner(a.currentClass, identifier.Value) != nil {
				a.addStructuredError(NewVisibilityScopeError(identifier.Pos(), identifier.Value))
				return nil
			}
		}

		// Helper method invoked by bare name on the implicit Self inside a
		// helper method body. Resolved before the builtin fallbacks below so a
		// helper's own parameterless method shadows a same-named builtin — the
		// evaluator resolves in this order, and disagreeing here would type the
		// identifier differently from the value produced at runtime.
		if selfType := a.currentImplicitSelfType(); selfType != nil {
			if methodType := a.parameterlessHelperMethod(selfType, identifier); methodType != nil {
				if methodType.ReturnType == nil {
					return types.VOID
				}
				return methodType.ReturnType
			}
		}

		if a.stopBareSpecialFunction(identifier) {
			return nil
		}

		// A strictly parameterless builtin used as a bare identifier is an
		// implicit call, so it carries the function's result type. Checked from
		// the registry rather than the isBuiltinFunction list below, which does
		// not name all of them (UnixTime, UTCDateTime).
		if resultType, ok := a.parameterlessBuiltinType(identifier.Value); ok {
			a.addIdentifierCaseHint(identifier, a.builtinDeclarationName(identifier.Value))
			a.warnDeprecatedBuiltinUsage(identifier)
			a.semanticInfo.SetUnitRoutine(identifier, nil)
			return resultType
		}

		// Check if this is a built-in function used without parentheses
		if a.isBuiltinFunction(identifier.Value) {
			// Emit casing hint for built-ins when pedantic hints are enabled
			if declName := a.builtinDeclarationName(identifier.Value); declName != "" && declName != identifier.Value {
				a.addIdentifierCaseHint(identifier, declName)
			}
			// Check if builtin can be used as a function reference (for Map, Filter, etc.)
			if funcPtrType := a.builtinPointerForContext(identifier.Value, expected); funcPtrType != nil {
				// Store the function pointer type in semantic info so the evaluator knows
				// to create a FunctionPointerValue instead of auto-invoking
				if a.semanticInfo != nil {
					a.semanticInfo.SetType(identifier, &ast.TypeAnnotation{
						Token: identifier.Token,
						Name:  funcPtrType.String(),
					})
					a.semanticInfo.SetUnitRoutine(identifier, nil)
				}
				return funcPtrType
			}
			// Return Void type for built-in procedures (or appropriate type for functions)
			// For simplicity, we'll return VOID type which means "any" - the interpreter will handle it
			return types.VOID
		}

		switch ident.Normalize(identifier.Value) {
		case "from":
			// A declared variable or routine named from has already won lookup.
			if a.jsonQueries {
				a.addPunctuationStop(identifierLookaheadPos(identifier), "JSON query source expected")
			}
		case "system", "internal":
			a.addError(`Dot "." expected at %s`, identifier.End().String())
			return nil
		}

		// ReadName raises this with AddCompilerStopFmt (dwsCompiler.pas:4910).
		a.addCompilerStop(NewUnknownNameError(identifier.Token.Pos, identifier.Value))
	}

	if sym.storageUnit != "" {
		a.semanticInfo.SetUnitStorage(identifier, sym.storageUnit)
	}
	if sym.IsConst && !sym.DeclPosition.IsValid() && ident.Equal(sym.Name, "Pi") {
		// The predeclared constant is a builtin at runtime. Keep it bound
		// even if the program declares its own Pi later.
		a.semanticInfo.SetUnitRoutine(identifier, nil)
	}
	// Emit a hint when the identifier casing doesn't match its declaration.
	if sym.Name != "" && sym.Name != identifier.Value && ident.Equal(sym.Name, identifier.Value) {
		a.addIdentifierCaseHint(identifier, sym.Name)
	}
	if sym.EnumElement != nil {
		a.semanticInfo.SetEnumElementBinding(identifier, *sym.EnumElement)
	}
	a.warnDeprecatedSymbolUsage(sym, identifier.Token.Pos)
	a.recordSymbolUsage(sym.Name, identifier.Token.Pos)
	a.recordResolvedSymbolFieldUsage(sym)

	// Annotate identifiers whose declared type is a class so the evaluator can
	// resolve shadowed fields against the reference's static type (a subclass
	// redeclaring a parent field name keeps both storage slots; which one an
	// access sees depends on the static class of the reference).
	if a.semanticInfo != nil {
		if classType, ok := types.GetUnderlyingType(sym.Type).(*types.ClassType); ok && classType != nil {
			a.semanticInfo.SetType(identifier, &ast.TypeAnnotation{
				Token: identifier.Token,
				Name:  classType.Name,
			})
		}
		// Annotate Variant-typed identifiers so the evaluator applies variant
		// casts at builtin call boundaries (declared type, not dynamic type).
		if sym.Type != nil && types.GetUnderlyingType(sym.Type).TypeKind() == "VARIANT" {
			a.semanticInfo.SetType(identifier, &ast.TypeAnnotation{
				Token: identifier.Token,
				Name:  "Variant",
			})
		}
	}

	if result := a.bareRecordOverload(identifier, sym, expected); result != nil {
		return result
	}
	if result := a.bareRoutineOverload(identifier, identifier, sym, expected); result != nil {
		return result
	}
	// A bare unit routine must use the visible zero-argument overload even
	// when another loaded unit has a private routine of the same name.
	if sym.IsOverloadSet {
		for _, candidate := range sym.Overloads {
			if fn, ok := candidate.Type.(*types.FunctionType); ok && candidate.unitBody != nil && requiredParamCount(fn) == 0 {
				a.semanticInfo.SetUnitRoutine(identifier, candidate.unitBody)
				break
			}
		}
	} else if sym.unitBody != nil {
		a.semanticInfo.SetUnitRoutine(identifier, sym.unitBody)
	}

	// Handle function/procedure references
	if funcType, ok := sym.Type.(*types.FunctionType); ok {
		// Inside function's own body: name is alias for Result
		if a.currentFunction != nil && ident.Equal(a.currentFunction.Name.Value, identifier.Value) {
			a.recordSymbolUsage("Result", identifier.Token.Pos)
			if funcType.IsProcedure() {
				return nil
			}
			return funcType.ReturnType
		}
		// Outside function body: convert to function pointer type
		a.recordExternalReference(identifier, funcType)
		pointer := types.FunctionPointerFromFunctionType(funcType)
		pointer.Name = sym.Name
		return pointer
	}

	return sym.Type
}

// additionOperandType reads a named parameterless function once. Bare names
// are typed as function pointers while unit-qualified names retain a signature.
func (a *Analyzer) additionOperandType(operand ast.Expression, actual types.Type) types.Type {
	result := a.implicitCallTypePreview(operand, actual)
	if result != actual && result != types.VOID {
		a.semanticInfo.SetImplicitCall(operand)
		a.semanticInfo.SetResolvedType(operand, result)
		return result
	}
	return actual
}

// checkNilEquality handles the array and routine cases in ReadExpr after
// operator resolution. Ordinary stored references keep their existing rules.
func (a *Analyzer) checkNilEquality(pos token.Position, left, right types.Type, routine bool) bool {
	other := left
	if left == types.NIL {
		other = right
	}
	if arr, ok := types.GetUnderlyingType(other).(*types.ArrayType); ok && arr.IsDynamic() {
		return true
	}
	if !routine {
		return false
	}
	// ReadExpr chooses the reference comparison from the left type. A
	// leading nil falls through to the interface diagnostic.
	if left == types.NIL {
		a.addStructuredError(NewGenericError(pos, "Interface expected"))
		return true
	}
	switch types.GetUnderlyingType(left).(type) {
	case *types.ClassType, *types.ClassOfType, *types.InterfaceType, *types.VariantType:
	default:
		a.addStructuredError(NewInvalidOperandsError(pos))
	}
	return true
}

// canWidenClassArray implements DWScript's directional element check for
// dynamic class arrays in argument and coalescing contexts. This does not
// change array identity or permit element conversions such as Integer to Float.
func (a *Analyzer) canWidenClassArray(from, to types.Type) bool {
	source, ok := types.GetUnderlyingType(from).(*types.ArrayType)
	if !ok || !source.IsDynamic() {
		return false
	}
	target, ok := types.GetUnderlyingType(to).(*types.ArrayType)
	if !ok || !target.IsDynamic() {
		return false
	}
	base, ok := types.GetUnderlyingType(target.ElementType).(*types.ClassType)
	return ok && a.canAssignClass(source.ElementType, base)
}

// analyzeBinaryExpression analyzes a binary expression and returns its type
func (a *Analyzer) analyzeBinaryExpression(expr *ast.BinaryExpression) types.Type {
	operator := expr.Operator

	// Special handling for coalesce operator (??)
	// Both operands must have compatible types; result type is the common type
	if operator == "??" {
		leftType := a.analyzeExpression(expr.Left)
		rightType := a.analyzeExpression(expr.Right)

		if leftType == nil || rightType == nil {
			return nil
		}

		// TBaseVariantSymbol does not accept class references, even
		// though ordinary Variant assignment here is permissive.
		if _, meta := types.GetUnderlyingType(rightType).(*types.ClassOfType); meta &&
			(leftType.TypeKind() == "VARIANT" || types.IsJSONVariant(leftType)) {
			a.addStructuredError(NewIncompatibleTypesPairError(expr.Token.Pos,
				semanticTypeNameForDiagnostic(leftType), semanticTypeNameForDiagnostic(rightType)))
			return leftType
		}
		if leftType.Equals(rightType) {
			return leftType
		}
		// The JSON connector survives coalescing only when both branches
		// support dynamic member access. Otherwise ReadExpr returns Variant.
		if types.IsJSONVariant(leftType) && !types.IsJSONVariant(rightType) && a.canAssign(rightType, types.VARIANT) {
			return types.VARIANT
		}
		if a.canAssign(rightType, leftType) {
			return leftType
		}

		// Compatible routine pointers above are values, including lazy
		// factories. A procedure used as a scalar supplies no value.
		if leftType == types.VOID || rightType == types.VOID ||
			implicitValueContextType(leftType) == types.VOID || implicitValueContextType(rightType) == types.VOID {
			a.addStructuredError(NewIncompatibleOperandsError(expr.Token.Pos))
			return nil
		}

		if a.canWidenClassArray(rightType, leftType) {
			return leftType
		}

		// Class operands may widen to their nearest common ancestor.
		if leftClass, ok := types.GetUnderlyingType(leftType).(*types.ClassType); ok {
			if rightClass, ok := types.GetUnderlyingType(rightType).(*types.ClassType); ok {
				if common := a.findCommonBaseClass(leftClass, rightClass); common != nil {
					return common
				}
			}
		}

		// Handle numeric type promotion (Integer ?? Float -> Float)
		if types.IsNumericType(leftType) && types.IsNumericType(rightType) {
			return types.PromoteTypes(leftType, rightType)
		}

		a.addStructuredError(NewIncompatibleTypesPairError(expr.Token.Pos,
			semanticTypeNameForDiagnostic(leftType), semanticTypeNameForDiagnostic(rightType)))
		// Keep the left type so subsequent checks can recover without cascades.
		return leftType
	}

	leftType := a.analyzeExpression(expr.Left)
	a.warnAmbiguousSign(expr.Token, nil)
	if operator == "in" {
		if leftType == nil {
			return nil
		}
		if elements, positions, ok := ast.BracketElements(expr.Right); ok {
			for i, elem := range elements {
				// ReadCaseConditions sees the first token after the initial
				// closing-bracket probe, then the comma before each later item.
				var pos token.Position
				if i > 0 && i < len(positions) {
					pos = previousColumn(positions[i])
				}
				a.analyzeCaseCondition(leftType, elem, pos)
			}
			return types.BOOLEAN
		}
	}
	rightType := a.analyzeExpression(expr.Right)
	if leftType == nil || rightType == nil {
		return nil
	}

	if operator == "+" {
		leftType = a.additionOperandType(expr.Left, leftType)
		rightType = a.additionOperandType(expr.Right, rightType)
	}
	nilEquality := (operator == "=" || operator == "==" || operator == "<>") && (leftType == types.NIL || rightType == types.NIL)
	var routineAgainstNil bool
	if nilEquality {
		if rightType == types.NIL {
			leftType, routineAgainstNil = a.readNilOperand(expr.Left, leftType)
		} else {
			rightType, routineAgainstNil = a.readNilOperand(expr.Right, rightType)
		}
	}

	if sig, ok := a.resolveBinaryOperator(operator, leftType, rightType); ok {
		a.bindOperatorUse(expr, sig)
		if sig.ResultType != nil {
			return sig.ResultType
		}
		return types.VOID
	}

	// Only the installed BigInteger type participates in these operators.
	// Keep it out of implicit Float promotion and normal Integer arithmetic.
	if left, right := types.GetUnderlyingType(leftType), types.GetUnderlyingType(rightType); left == types.BigInteger || right == types.BigInteger {
		if (left == types.BigInteger || left == types.INTEGER) && (right == types.BigInteger || right == types.INTEGER) {
			switch operator {
			case "+", "-", "*", "div", "mod":
				return types.BigInteger
			case "=", "==", "<>", "<", "<=", ">", ">=":
				return types.BOOLEAN
			}
		}
		return a.invalidBinaryOperands(expr, leftType, rightType)
	}

	// Handle arithmetic operators
	if operator == "+" || operator == "-" || operator == "*" || operator == "/" {
		// Check for set operations first
		leftSetType, leftIsSet := leftType.(*types.SetType)
		rightSetType, rightIsSet := rightType.(*types.SetType)

		// A bracket literal combined with a set operand takes the set's type
		// (e.g. `s - []`, `[] + s`).
		if leftIsSet && !rightIsSet && isBracketLiteral(expr.Right) {
			if t := a.analyzeExpressionWithExpectedType(expr.Right, leftSetType); t != nil {
				if st, ok := t.(*types.SetType); ok {
					rightSetType, rightIsSet, rightType = st, true, t
				}
			}
		} else if rightIsSet && !leftIsSet && isBracketLiteral(expr.Left) {
			if t := a.analyzeExpressionWithExpectedType(expr.Left, rightSetType); t != nil {
				if st, ok := t.(*types.SetType); ok {
					leftSetType, leftIsSet, leftType = st, true, t
				}
			}
		}
		_ = leftType
		_ = rightType

		if leftIsSet || rightIsSet {
			// At least one operand is a set, so this should be a set operation
			if operator == "/" {
				// Division is not a set operation
				a.addError("operator / is not supported for sets at %s", expr.Token.Pos.String())
				return nil
			}

			// Both operands must be sets
			if !leftIsSet || !rightIsSet {
				a.addError("set operator %s requires set operands, got %s and %s at %s",
					operator, leftType.String(), rightType.String(), expr.Token.Pos.String())
				return nil
			}

			// Element types must be compatible
			if !leftSetType.ElementType.Equals(rightSetType.ElementType) {
				a.addError("incompatible types in set operation: set of %s and set of %s at %s",
					leftSetType.ElementType.String(), rightSetType.ElementType.String(), expr.Token.Pos.String())
				return nil
			}

			// Return the set type (union, difference, intersection all return the same set type)
			return leftSetType
		}

		// Array concatenation: array + array -> array of common element type
		leftArrayType, leftIsArray := types.GetUnderlyingType(leftType).(*types.ArrayType)
		rightArrayType, rightIsArray := types.GetUnderlyingType(rightType).(*types.ArrayType)
		if leftIsArray || rightIsArray {
			if operator != "+" {
				return a.invalidBinaryOperands(expr, leftType, rightType)
			}
			if !leftIsArray || !rightIsArray {
				a.addStructuredError(NewIncompatibleTypesPairError(expr.Token.Pos, leftType.String(), rightType.String()))
				return nil
			}

			resultElementType := a.findCommonType(leftArrayType.ElementType, rightArrayType.ElementType)
			if resultElementType == nil {
				// Concatenating with an array of Variant yields array of Variant
				// (a Variant element can hold any value).
				if leftArrayType.ElementType == types.VARIANT || rightArrayType.ElementType == types.VARIANT {
					resultElementType = types.VARIANT
				}
			}
			if resultElementType == nil {
				a.addStructuredError(NewIncompatibleTypesPairError(expr.Token.Pos, leftType.String(), rightType.String()))
				return nil
			}

			return types.NewDynamicArrayType(resultElementType)
		}

		// Check if either operand is Variant
		leftIsVariant := leftType == types.VARIANT
		rightIsVariant := rightType == types.VARIANT

		// Special case: + can also concatenate strings
		if operator == "+" && (leftType.Equals(types.STRING) || rightType.Equals(types.STRING)) {
			// Allow Variant in string concatenation
			if !leftIsVariant && !rightIsVariant {
				// String concatenation
				if !leftType.Equals(types.STRING) || !rightType.Equals(types.STRING) {
					return a.invalidBinaryOperands(expr, leftType, rightType)
				}
			}
			// If Variant is involved, return Variant; otherwise return STRING
			if leftIsVariant || rightIsVariant {
				return types.VARIANT
			}
			return types.STRING
		}

		// Numeric arithmetic (allow Variant in numeric operations)
		if (leftIsVariant && rightType.Equals(types.STRING)) || (rightIsVariant && leftType.Equals(types.STRING)) {
			return a.invalidBinaryOperands(expr, leftType, rightType)
		}

		if !leftIsVariant && !rightIsVariant {
			if !types.IsNumericType(leftType) || !types.IsNumericType(rightType) {
				return a.invalidBinaryOperands(expr, leftType, rightType)
			}
		}

		// Type promotion: Integer + Float -> Float (return Variant if either operand is Variant)
		if leftIsVariant || rightIsVariant {
			return types.VARIANT
		}
		// Slash always produces a Float, even for two Integer operands.
		if operator == "/" {
			return types.FLOAT
		}
		return types.PromoteTypes(leftType, rightType)
	}

	// Handle integer division (div is integer-only; allow Variant)
	if operator == "div" {
		leftIsVariant := leftType == types.VARIANT
		rightIsVariant := rightType == types.VARIANT

		if !leftIsVariant && !rightIsVariant {
			if !leftType.Equals(types.INTEGER) || !rightType.Equals(types.INTEGER) {
				return a.invalidBinaryOperands(expr, leftType, rightType)
			}
		}

		// If Variant is involved, return Variant; otherwise return INTEGER
		if leftIsVariant || rightIsVariant {
			return types.VARIANT
		}
		return types.INTEGER
	}

	// Handle modulo (DWScript permits mod on floats via fmod; allow Variant)
	if operator == "mod" {
		leftIsVariant := leftType == types.VARIANT
		rightIsVariant := rightType == types.VARIANT

		if !leftIsVariant && !rightIsVariant {
			if !types.IsNumericType(leftType) || !types.IsNumericType(rightType) {
				return a.invalidBinaryOperands(expr, leftType, rightType)
			}
		}

		// If Variant is involved, return Variant; otherwise promote (Float if
		// either operand is Float, else Integer).
		if leftIsVariant || rightIsVariant {
			return types.VARIANT
		}
		return types.PromoteTypes(leftType, rightType)
	}

	// Handle bitwise shift operators
	if operator == "shl" || operator == "shr" || operator == "sar" {
		if !leftType.Equals(types.INTEGER) || !rightType.Equals(types.INTEGER) {
			return a.invalidBinaryOperands(expr, leftType, rightType)
		}
		return types.INTEGER
	}

	// Resolve user-defined == before falling back to ordinary equality.
	if operator == "==" {
		operator = "="
	}
	if operator == "===" {
		// TSystemOperators registers only matching scalar or metaclass
		// operands. A pair of Variants gets a second check at runtime.
		kind := strictEqualityKind(leftType)
		if kind == "" || kind != strictEqualityKind(rightType) {
			a.addStructuredError(NewInvalidOperandsError(expr.Token.Pos))
		}
		return types.BOOLEAN
	}

	// Handle comparison operators
	if operator == "=" || operator == "<>" || operator == "<" || operator == ">" || operator == "<=" || operator == ">=" {
		if leftType == types.VOID || rightType == types.VOID {
			diagnostic := NewInvalidOperandsError(expr.Token.Pos)
			diagnostic.AfterChildren = true
			a.addStructuredError(diagnostic)
			return types.BOOLEAN
		}
		if nilEquality && a.checkNilEquality(expr.Token.Pos, leftType, rightType, routineAgainstNil) {
			return types.BOOLEAN
		}
		// Set comparisons: = / <> (equality), <= (subset), >= (superset).
		// DWScript does not define proper subset/superset (< and >) for sets.
		leftSetType, leftIsSetCmp := types.GetUnderlyingType(leftType).(*types.SetType)
		rightSetType, rightIsSetCmp := types.GetUnderlyingType(rightType).(*types.SetType)
		if leftIsSetCmp || rightIsSetCmp {
			if !leftIsSetCmp || !rightIsSetCmp {
				return a.invalidBinaryOperands(expr, leftType, rightType)
			}
			if !leftSetType.ElementType.Equals(rightSetType.ElementType) {
				a.addError("incompatible types in set comparison: set of %s and set of %s at %s",
					leftSetType.ElementType.String(), rightSetType.ElementType.String(), expr.Token.Pos.String())
				return nil
			}
			switch operator {
			case "=", "<>", "<=", ">=":
				return types.BOOLEAN
			default:
				return a.invalidBinaryOperands(expr, leftType, rightType)
			}
		}

		// Variant (and JSONVariant) can be compared with any type; the actual
		// comparison uses runtime variant coercion.
		leftIsVariant := leftType == types.VARIANT || types.IsJSONVariant(leftType)
		rightIsVariant := rightType == types.VARIANT || types.IsJSONVariant(rightType)

		if (operator == "=" || operator == "<>") && !leftIsVariant && !rightIsVariant && leftType != types.NIL && rightType != types.NIL {
			category := func(typ types.Type) string {
				switch types.GetUnderlyingType(typ).(type) {
				case *types.ClassType:
					return "Object"
				case *types.ClassOfType:
					return "Class reference"
				case *types.InterfaceType:
					return "Interface"
				default:
					return ""
				}
			}
			lc, rc := category(leftType), category(rightType)
			// Object-to-metaclass assignment is allowed, but equality compares
			// references of the same kind.
			mixedClassRefs := lc == "Object" && rc == "Class reference" || lc == "Class reference" && rc == "Object"
			if lc != rc && (mixedClassRefs || !a.canAssign(leftType, rightType) && !a.canAssign(rightType, leftType)) {
				if lc == "" {
					lc = rc
				}
				a.addError("%s expected at %s", lc, expr.Token.Pos.String())
				return types.BOOLEAN
			}
		}

		// For equality, types must be comparable
		if operator == "=" || operator == "<>" {
			// Interface equality compares the underlying object identity, even
			// when neither interface can be assigned to the other.
			_, leftIsInterface := types.GetUnderlyingType(leftType).(*types.InterfaceType)
			_, rightIsInterface := types.GetUnderlyingType(rightType).(*types.InterfaceType)
			if leftIsInterface && rightIsInterface {
				return types.BOOLEAN
			}
			// If either operand is Variant, allow the comparison
			if !leftIsVariant && !rightIsVariant {
				// Remaining pointer comparisons diagnose missing arguments
				// before rejecting incomparable operands.
				if a.reportOperandImplicitCallArity(expr.Token.Pos, leftType, rightType) {
					a.addStructuredError(NewInvalidOperandsError(expr.Token.Pos))
					return nil
				}
				if !types.IsComparableType(leftType) || !types.IsComparableType(rightType) {
					a.addError("operator %s requires comparable types at %s",
						operator, expr.Token.Pos.String())
					return nil
				}
				// Types must be compatible
				if !leftType.Equals(rightType) && !a.canAssign(leftType, rightType) && !a.canAssign(rightType, leftType) {
					a.addError("cannot compare %s with %s at %s",
						leftType.String(), rightType.String(), expr.Token.Pos.String())
					return nil
				}
			}
		} else {
			// For ordering, types must be orderable (Variant allowed)
			if !leftIsVariant && !rightIsVariant {
				if !types.IsOrderedType(leftType) || !types.IsOrderedType(rightType) {
					a.addOperandMismatchError(expr.Token.Pos, leftType, rightType)
					for _, operand := range []types.Type{leftType, rightType} {
						switch types.GetUnderlyingType(operand).(type) {
						case *types.ClassType, *types.ClassOfType, *types.InterfaceType:
							return types.BOOLEAN
						}
					}
					return nil
				}
				// Types must match (or be compatible)
				if !leftType.Equals(rightType) && !a.canAssign(leftType, rightType) && !a.canAssign(rightType, leftType) {
					a.addError("cannot compare %s with %s at %s",
						leftType.String(), rightType.String(), expr.Token.Pos.String())
					return nil
				}
			}
		}
		return types.BOOLEAN
	}

	// Handle the logical implication operator (a implies b ≡ (not a) or b).
	// Purely Boolean (no bitwise/enum forms); each operand must be Boolean or a
	// Variant (which coerces to Boolean at runtime). A non-Boolean, non-Variant
	// operand is rejected even when the other side is Variant, so an invalid
	// program does not type-check only to fail at runtime.
	if operator == "implies" {
		if implicitType := implicitValueContextType(leftType); implicitType != nil {
			leftType = implicitType
		}
		if implicitType := implicitValueContextType(rightType); implicitType != nil {
			rightType = implicitType
		}
		leftOK := leftType == types.VARIANT || leftType.Equals(types.BOOLEAN)
		rightOK := rightType == types.VARIANT || rightType.Equals(types.BOOLEAN)
		if leftOK && rightOK {
			return types.BOOLEAN
		}
		a.addError("operator 'implies' requires Boolean operands, got %s and %s at %s",
			leftType.String(), rightType.String(), expr.Token.Pos.String())
		return nil
	}

	// Handle logical/bitwise operators (and, or, xor)
	// These operators work on Boolean (logical), Integer (bitwise), and Enum types
	if operator == "and" || operator == "or" || operator == "xor" {
		// and/or consume values, including the results of parameterless callbacks.
		if operator == "and" || operator == "or" {
			if implicitType := implicitValueContextType(leftType); implicitType != nil {
				leftType = implicitType
			}
			if implicitType := implicitValueContextType(rightType); implicitType != nil {
				rightType = implicitType
			}
		}

		// Variant allowed in logical/bitwise operations
		leftIsVariant := leftType == types.VARIANT
		rightIsVariant := rightType == types.VARIANT

		// If Variant is involved, allow the operation and return Variant
		if leftIsVariant || rightIsVariant {
			return types.VARIANT
		}

		// Both operands must be Boolean or both must be Integer
		if leftType.Equals(types.BOOLEAN) && rightType.Equals(types.BOOLEAN) {
			return types.BOOLEAN
		}
		if leftType.Equals(types.INTEGER) && rightType.Equals(types.INTEGER) {
			return types.INTEGER
		}

		// Boolean operations on enum types (especially flags enums)
		leftEnum, leftIsEnum := leftType.(*types.EnumType)
		rightEnum, rightIsEnum := rightType.(*types.EnumType)
		if leftIsEnum && rightIsEnum {
			// Both operands must be the same enum type
			if leftEnum.Equals(rightEnum) {
				// Return the enum type
				return leftEnum
			}
			a.addError("operator %s requires operands of the same enum type, got %s and %s at %s",
				operator, leftType.String(), rightType.String(), expr.Token.Pos.String())
			return nil
		}

		return a.invalidBinaryOperands(expr, leftType, rightType)
	}

	// Handle 'in' operator for set/string/array membership
	if operator == "in" {
		// Right operand can be:
		// 1. Set type - for set membership
		// 2. String type - for character/substring membership
		// 3. Array type - for array element membership

		// Check for set type
		if rightSetType, isSet := rightType.(*types.SetType); isSet {
			// Left operand must be an ordinal type matching the set's element type
			if !types.IsOrdinalType(leftType) {
				a.addError("'in' operator requires ordinal value as left operand, got %s at %s",
					leftType.String(), expr.Token.Pos.String())
				return nil
			}

			// Element types must match (resolve underlying types for comparison)
			leftResolved := types.GetUnderlyingType(leftType)
			rightResolved := types.GetUnderlyingType(rightSetType.ElementType)

			if !leftResolved.Equals(rightResolved) {
				a.addError("type mismatch in 'in' operator: %s is not compatible with set of %s at %s",
					leftType.String(), rightSetType.ElementType.String(), expr.Token.Pos.String())
				return nil
			}

			// 'in' operator returns Boolean
			return types.BOOLEAN
		}

		// Associative array - key membership: `key in a`
		if assoc, isAssoc := types.GetUnderlyingType(rightType).(*types.AssociativeArrayType); isAssoc {
			if !leftType.Equals(types.VARIANT) && !a.canAssign(leftType, assoc.KeyType) {
				a.addStructuredError(NewIncompatibleTypesPairError(expr.Token.Pos, leftType.String(), assoc.KeyType.String()))
				return nil
			}
			return types.BOOLEAN
		}

		// Check for string type - allows character/substring membership
		if rightType == types.STRING {
			// Left operand should be String (character or substring)
			if leftType != types.STRING {
				a.addError("'in' operator with String requires String as left operand, got %s at %s",
					leftType.String(), expr.Token.Pos.String())
				return nil
			}
			// 'in' operator returns Boolean
			return types.BOOLEAN
		}

		// Check for array type - allows element membership
		if rightArrayType, isArray := rightType.(*types.ArrayType); isArray {
			elementType := rightArrayType.ElementType
			// A bare routine in a procedural array search denotes the
			// routine itself, even when it takes no arguments.
			if id, ok := expr.Left.(*ast.Identifier); ok && types.IsPointerType(elementType) && types.IsPointerType(leftType) {
				a.semanticInfo.SetType(id, &ast.TypeAnnotation{Token: id.Token, Name: leftType.String()})
				a.semanticInfo.SetResolvedType(id, leftType)
			}
			if elementType != nil && !elementType.Equals(types.VARIANT) && !leftType.Equals(types.VARIANT) {
				if !a.canAssign(leftType, elementType) {
					a.addStructuredError(NewIncompatibleTypesPairError(expr.Token.Pos, leftType.String(), elementType.String()))
					return nil
				}
			}

			// 'in' operator returns Boolean
			return types.BOOLEAN
		}

		// ReadExprIn recovers with False when the right operand is not a
		// data expression. Keep its Boolean type for subsequent statements.
		if a.isComputedInOperand(expr.Right) {
			a.addStructuredError(NewGenericError(expr.Token.Pos, "Object expected"))
			return types.BOOLEAN
		}
		a.addStructuredError(NewIncompatibleOperandsError(expr.Token.Pos))
		return nil
	}

	a.addError("unknown binary operator: %s at %s", operator, expr.Token.Pos.String())
	return nil
}

// Unary and binary operators produce computed values, except when folded
// into constants, which DWScript treats as data expressions.
func (a *Analyzer) isComputedInOperand(expr ast.Expression) bool {
	switch operand := expr.(type) {
	case *ast.GroupedExpression:
		return a.isComputedInOperand(operand.Expression)
	case *ast.BinaryExpression, *ast.UnaryExpression:
		return !a.isConstantScalar(operand)
	}
	return false
}

// expressionStart finds the first token of an operand, including the receiver
// in a member access or call whose own position points to the operator.
func expressionStart(expr ast.Expression) token.Position {
	switch e := expr.(type) {
	case *ast.BinaryExpression:
		return expressionStart(e.Left)
	case *ast.IsExpression:
		return expressionStart(e.Left)
	case *ast.AsExpression:
		return expressionStart(e.Left)
	case *ast.ImplementsExpression:
		return expressionStart(e.Left)
	case *ast.MemberAccessExpression:
		return expressionStart(e.Object)
	case *ast.IndexExpression:
		return expressionStart(e.Left)
	case *ast.CallExpression:
		return expressionStart(e.Function)
	case *ast.MethodCallExpression:
		return expressionStart(e.Object)
	}
	if expr == nil {
		return token.Position{}
	}
	return expr.Pos()
}

func strictEqualityKind(t types.Type) string {
	kind := types.GetUnderlyingType(t).TypeKind()
	switch kind {
	case "INTEGER", "FLOAT", "BOOLEAN", "STRING", "CLASSOF", "VARIANT":
		return kind
	case "ENUM", "SUBRANGE":
		return "INTEGER"
	case "JSON_VARIANT":
		return "VARIANT"
	default:
		return ""
	}
}

// DWScript warns at the operator for an infix pair, but at the first
// operand token after consuming a prefix pair.
func (a *Analyzer) warnAmbiguousSign(op token.Token, prefixOperand ast.Expression) {
	if op.Type != token.INC && op.Type != token.DEC {
		return
	}
	pos := op.Pos
	if prefixOperand != nil {
		pos = expressionStart(prefixOperand)
	}
	a.addWarning(`Operator "%s" is ambiguous [line: %d, column: %d]`, op.Literal, pos.Line, pos.Column)
}

// analyzeUnaryExpression analyzes a unary expression and returns its type
func (a *Analyzer) analyzeUnaryExpression(expr *ast.UnaryExpression) types.Type {
	a.warnAmbiguousSign(expr.Token, expr.Right)
	// Analyze operand
	operandType := a.analyzeExpression(expr.Right)
	if operandType == nil {
		// Error already reported
		return nil
	}

	operator := expr.Operator

	if a.filterScript && expr.Token.Type == token.AWAIT {
		if a.inLambda || a.currentFunction == nil || !a.currentFunction.IsAsync {
			a.addStructuredError(NewGenericError(expr.Pos(), "Await requires an async routine"))
		}
		return types.VARIANT
	}

	if sig, ok := a.resolveUnaryOperator(operator, operandType); ok {
		a.bindOperatorUse(expr, sig)
		if sig.ResultType != nil {
			return sig.ResultType
		}
		return types.VOID
	}

	// Handle negation
	if operator == "-" || operator == "+" {
		// Variant allowed in unary numeric operations
		if operandType == types.VARIANT {
			return types.VARIANT
		}

		if !types.IsNumericType(operandType) && types.GetUnderlyingType(operandType) != types.BigInteger {
			a.addStructuredError(NewGenericError(expressionStart(expr.Right), "Numerical operand expected"))
			return nil
		}
		return operandType
	}

	// Handle logical/bitwise not (Boolean, Integer, Variant)
	if operator == "not" {
		if operandType.Equals(types.BOOLEAN) {
			return types.BOOLEAN
		}
		if operandType.Equals(types.INTEGER) {
			return types.INTEGER
		}
		if operandType.Equals(types.VARIANT) {
			return types.VARIANT
		}
		if types.IsJSONVariant(operandType) {
			return types.BOOLEAN
		}
		a.addStructuredError(NewGenericError(expr.Token.Pos, "Boolean or integer operand expected"))
		return nil
	}

	a.addError("unknown unary operator: %s at %s", operator, expr.Token.Pos.String())
	return nil
}
