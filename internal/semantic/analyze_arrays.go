package semantic

import (
	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Array Analysis
// ============================================================================

// analyzeArrayDecl analyzes an array type declaration
func (a *Analyzer) analyzeArrayDecl(decl *ast.ArrayDecl) {
	defer func() {
		if decl != nil && decl.Name != nil {
			a.recordDeclaredType(decl, decl.Name.Value)
		}
	}()

	if decl == nil {
		return
	}

	arrayName := decl.Name.Value

	// Check if array type is already declared
	// Use lowercase for case-insensitive duplicate check
	if a.hasType(arrayName) {
		a.addError("%s", errors.FormatNameAlreadyExists(arrayName, decl.Token.Pos.Line, decl.Token.Pos.Column))
		return
	}

	// Validate array type
	arrayType := decl.ArrayType
	if arrayType == nil {
		a.addError("invalid array type declaration at %s", decl.Token.Pos.String())
		return
	}

	// Use the same ordinal-index and range checks as inline array types.
	arrType, err := a.resolveTypeExpression(arrayType)
	if err != nil {
		a.addError("unknown type '%s' at %s", getTypeExpressionName(arrayType.ElementType), decl.Token.Pos.String())
		return
	}
	if arrType == nil {
		return
	}

	// Register the array type in the arrays registry
	// Use lowercase key for case-insensitive lookup
	a.registerTypeWithPos(arrayName, arrType, decl.Token.Pos)
}

// Retain the selected property when a write falls through to ordinary index
// analysis. A nested property returning an array is not itself the target.
func (a *Analyzer) markIndexedAssignmentProperty(expr *ast.IndexExpression) {
	if a.dwscriptCompatibility && a.indexedAssignmentTarget == expr {
		a.semanticInfo.MarkResolvedIndexedProperty(expr)
	}
}

// analyzeIndexExpression analyzes an array/string indexing expression
func (a *Analyzer) analyzeIndexExpression(expr *ast.IndexExpression) types.Type {
	if expr == nil {
		return nil
	}

	if typ, handled := a.analyzeIndexedCompatibilityRead(expr); handled {
		return typ
	}

	if typ, handled := a.analyzeInterfaceIndexedProperty(expr, false, false, nil); handled {
		return typ
	}

	recordPropertyType, recordProperty, leftType, baseAnalyzed := a.analyzeRecordMetaIndex(expr)
	if recordProperty {
		a.markIndexedAssignmentProperty(expr)
		return recordPropertyType
	}

	// Special-case indexed properties: obj.Prop[index]
	if memberAccess, ok := a.indexPropertyMember(expr.Left); ok {
		if propType, handled := a.analyzeIndexedPropertyAccess(memberAccess, expr); handled {
			return propType
		}
	}

	// Multi-index properties: obj.Prop[i, j] parses as obj.Prop[i][j], so the
	// whole chain has to be resolved against one property declaration.
	if propType, handled := a.analyzeMultiIndexPropertyAccess(expr); handled {
		return propType
	}

	// Analyze the left side (what's being indexed)
	if !baseAnalyzed {
		leftType = a.analyzeIndexBase(expr.Left)
	}

	// `Test[Index]` where Test is a parameterless function indexes the call's
	// result, not the function itself. Member access unwraps the same way.
	// Applied before the nil check: an overload set has no type of its own, so
	// only the resolved parameterless overload yields an indexable type.
	leftType = a.applyImplicitCallType(expr.Left, leftType)
	if leftType == nil {
		// Error already reported
		return nil
	}

	// Allow default indexed properties on classes (obj[index] -> obj.DefaultProperty[index])
	if classType, ok := types.GetUnderlyingType(leftType).(*types.ClassType); ok {
		if defaultProp := a.getDefaultClassProperty(classType); defaultProp != nil {
			if defaultProp.IsIndexed {
				a.markIndexedAssignmentProperty(expr)
			}
			// Upstream anchors the warning for a default-property access at the
			// bracket, since the property is never named at the call site.
			if a.rejectUnusedProperty(expr, defaultProp, expr.Token.Pos, expr.Index) {
				return defaultProp.Type
			}
			if propertyHasVarIndices(defaultProp) {
				return a.analyzeVarClassPropertyArguments(expr, defaultProp, classType, []ast.Expression{expr.Index}, nil, false, nil)
			}
			a.warnDeprecatedPropertyUsage(defaultProp, expr.Token.Pos)
			expectedIndexTypes := a.getIndexedPropertyParamTypes(defaultProp, classType)
			if len(expectedIndexTypes) > 0 {
				indexType := a.analyzeExpressionWithExpectedType(expr.Index, expectedIndexTypes[0])
				if indexType != nil && !a.canAssign(indexType, expectedIndexTypes[0]) {
					a.addStructuredError(NewArrayIndexError(expr.Index.Pos(), expectedIndexTypes[0].String(), indexType.String()))
					return defaultProp.Type
				}
			} else {
				a.analyzeExpression(expr.Index)
			}
			return defaultProp.Type
		}
		a.addCompilerStop(NewNoDefaultPropertyError(expr.Token.Pos, classType.Name))
		return nil
	}

	// The metaclass reference itself has no default indexed property.
	if _, ok := types.GetUnderlyingType(leftType).(*types.ClassOfType); ok {
		a.addCompilerStop(NewNoDefaultPropertyError(expr.Token.Pos, leftType.String()))
		return nil
	}

	// A provisional unread invalid RHS can belong to an ordinary array. Read
	// its genuinely reached prefix, then retain the original parser stop.
	if a.analyzeDeferredIndexPrefix(expr) {
		return nil
	}

	// Associative array indexing: a[key] where key is assignable to KeyType,
	// yielding the element type. New keys are legal (validated on assignment),
	// so a read of a missing key returns the element's zero value at runtime.
	if assoc, isAssoc := types.GetUnderlyingType(leftType).(*types.AssociativeArrayType); isAssoc {
		keyType := a.analyzeExpression(expr.Index)
		if keyType == nil {
			return nil
		}
		if !types.GetUnderlyingType(keyType).Equals(types.VARIANT) && !a.canAssign(keyType, assoc.KeyType) {
			a.addStructuredError(NewArrayIndexError(expr.Index.Pos(), assoc.KeyType.String(), semanticTypeNameForDiagnostic(keyType)))
			return nil
		}
		return assoc.ElementType
	}

	// Check if left side is an array type
	arrayType, ok := leftType.(*types.ArrayType)
	if !ok {
		// Also check for string indexing
		if leftType.Equals(types.STRING) {
			indexType := types.GetUnderlyingType(a.analyzeExpression(expr.Index))
			if indexType != nil && !indexType.Equals(types.INTEGER) && !indexType.Equals(types.VARIANT) {
				pos := expr.MissingClosePos
				if !pos.IsValid() {
					pos = previousColumn(expr.End())
				}
				a.addStructuredError(NewGenericError(pos, "Integer expression expected"))
			}
			// Keep the character type for later uses even after an invalid index.
			return types.STRING
		}

		// JSONVariant indexing (v['key'], v[3]) yields another JSONVariant.
		if types.IsJSONVariant(leftType) {
			a.analyzeExpression(expr.Index)
			return types.JSON_VARIANT
		}

		// Allow indexing of Variant types (can contain JSON objects/arrays)
		// At runtime, the interpreter will handle JSON object property access and array indexing
		if leftType.Equals(types.VARIANT) {
			// Analyze the index expression (can be string or integer)
			a.analyzeExpression(expr.Index)
			// Result type is Variant since we don't know the JSON structure at compile time
			return types.VARIANT
		}

		// Check if this is a record type with a default property
		if recordType, isRecord := leftType.(*types.RecordType); isRecord {
			// Look for a default property (marked with IsDefault)
			var defaultProp *types.RecordPropertyInfo
			for _, propInfo := range recordType.Properties {
				if propInfo.IsDefault {
					defaultProp = propInfo
					break
				}
			}

			if defaultProp != nil {
				if defaultProp.IsIndexed {
					a.markIndexedAssignmentProperty(expr)
				}
				expectedIndexTypes := a.getIndexedRecordPropertyParamTypes(defaultProp, recordType)
				if len(expectedIndexTypes) > 0 {
					indexType := a.analyzeExpressionWithExpectedType(expr.Index, expectedIndexTypes[0])
					if indexType != nil && !a.canAssign(indexType, expectedIndexTypes[0]) {
						a.addStructuredError(NewArrayIndexError(expr.Index.Pos(), expectedIndexTypes[0].String(), indexType.String()))
						return defaultProp.Type
					}
				} else {
					a.analyzeExpression(expr.Index)
				}
				return defaultProp.Type
			}
		}

		if expr.CommaPos.Line != 0 {
			a.addStructuredError(NewTooManyIndicesError(expr.CommaPos))
			// Keep the element type while recovering so every further comma in
			// this bracket list can report its own excess index.
			a.analyzeExpression(expr.Index)
			return leftType
		}
		a.addStructuredError(NewCannotIndexTypeError(expr.Token.Pos, leftType.String()))
		return nil
	}

	// Analyze the index expression
	indexType := a.analyzeExpression(expr.Index)
	if indexType == nil {
		// Error already reported
		return nil
	}

	if isZeroArgIntToStrCall(expr.Index) {
		pos := expr.Index.Pos()
		a.addError(`There is no overloaded version of "IntToStr" that can be called with these arguments at %s`,
			pos.String())
		a.addStructuredError(NewArrayIndexError(pos, "Integer", "Any Type"))
		return nil
	}

	if arrayType.IndexType != nil {
		if types.GetUnderlyingType(indexType).Equals(types.VARIANT) {
			return arrayType.ElementType
		}
		expectedIndexType := types.GetUnderlyingType(arrayType.IndexType)
		indexUnderlying := types.GetUnderlyingType(indexType)
		if !indexUnderlying.Equals(expectedIndexType) {
			pos := expr.Index.Pos()
			a.addStructuredError(NewArrayIndexError(pos, expectedIndexType.String(), semanticTypeNameForDiagnostic(indexType)))
			return nil
		}
		return arrayType.ElementType
	}

	// Index must be an integer for ordinary arrays. Variants are allowed and
	// are validated at runtime.
	indexUnderlying := types.GetUnderlyingType(indexType)
	if !indexUnderlying.Equals(types.VARIANT) && !indexUnderlying.Equals(types.INTEGER) {
		pos := expr.Index.Pos()
		a.addStructuredError(NewArrayIndexError(pos, "Integer", semanticTypeNameForDiagnostic(indexType)))
		return nil
	}

	// Return the element type of the array
	return arrayType.ElementType
}

func isZeroArgIntToStrCall(expr ast.Expression) bool {
	callExpr, ok := expr.(*ast.CallExpression)
	if !ok {
		return false
	}
	identExpr, ok := callExpr.Function.(*ast.Identifier)
	if !ok {
		return false
	}
	return ident.Equal(identExpr.Value, "IntToStr") && len(callExpr.Arguments) == 0
}

func (a *Analyzer) constantArrayIndex(expr ast.Expression) (int64, bool) {
	if expr == nil {
		return 0, false
	}
	if value, err := a.evaluateConstant(expr); err == nil {
		switch v := value.(type) {
		case int64:
			return v, true
		case bool:
			if v {
				return 1, true
			}
			return 0, true
		case string:
			if len(v) == 1 {
				return int64([]rune(v)[0]), true
			}
		}
	}
	if value, err := a.evaluateConstantInt(expr); err == nil {
		return value, true
	}
	return 0, false
}

// analyzeIndexedPropertyAccess handles expressions like obj.Prop[index]
// by validating the index type against the property's signature and returning the property type.
func (a *Analyzer) analyzeIndexedPropertyAccess(memberAccess *ast.MemberAccessExpression, expr *ast.IndexExpression) (types.Type, bool) {
	// Determine the object type for the member access
	objectType := a.analyzeProbedReceiver(memberAccess.Object)
	if objectType == nil {
		return nil, false
	}

	objectResolved := types.GetUnderlyingType(objectType)
	isMetaclass := false
	if metaclassType, ok := objectResolved.(*types.ClassOfType); ok {
		objectResolved = metaclassType.ClassType
		isMetaclass = true
	}

	memberName := ident.Normalize(memberAccess.Member.Value)

	// Handle class instance properties
	if classType, ok := objectResolved.(*types.ClassType); ok {
		if propInfo, found := classType.GetProperty(memberName); found {
			if !propInfo.IsIndexed {
				// Not an indexed property – let general indexing rules apply to the property type
				return nil, false
			}
			if a.rejectUnusedProperty(expr, propInfo, memberAccess.Member.Token.Pos, expr.Index) {
				return propInfo.Type, true
			}
			if propertyHasVarIndices(propInfo) {
				return a.analyzeVarClassPropertyArguments(expr, propInfo, classType, []ast.Expression{expr.Index}, memberAccess, isMetaclass, nil), true
			}
			a.warnDeprecatedPropertyUsage(propInfo, memberAccess.Member.Token.Pos)

			// Reaching an indexed property through a class name is legal only when the
			// accessor needs no instance. This mirrors the rule the plain member-access
			// path applies in analyzeClassMemberAccess; without it, semantic analysis
			// accepted what the evaluator could not execute.
			if isMetaclass && !a.checkIndexedPropertyMetaclassAccess(classType, propInfo, memberAccess) {
				return nil, false
			}

			expectedIndexTypes := a.getIndexedPropertyParamTypes(propInfo, classType)
			if len(expectedIndexTypes) > 0 {
				indexType := a.analyzeExpressionWithExpectedType(expr.Index, expectedIndexTypes[0])
				if indexType != nil && !a.canAssign(indexType, expectedIndexTypes[0]) {
					a.addStructuredError(NewArrayIndexError(expr.Index.Pos(), expectedIndexTypes[0].String(), indexType.String()))
					return propInfo.Type, true
				}
			} else {
				a.analyzeExpression(expr.Index)
			}
			return propInfo.Type, true
		}
	}

	// Not an indexed property access
	return nil, false
}

// analyzeMultiIndexPropertyAccess resolves an indexed property that takes more
// than one index. `obj.Prop[i, j]` parses as the chain `obj.Prop[i][j]`, so the
// indices must be collected back together and checked against the single
// property declaration at the root of the chain. Returns handled=false when the
// expression is not such a chain, leaving the ordinary indexing rules to apply.
func (a *Analyzer) analyzeMultiIndexPropertyAccess(expr *ast.IndexExpression) (types.Type, bool) {
	// Collect the chain outermost-first, then reverse into declaration order.
	indices := []ast.Expression{expr.Index}
	root := expr.Left
	for {
		inner, ok := root.(*ast.IndexExpression)
		if !ok {
			break
		}
		// A completed interface property group is the current receiver's
		// returned value. The legacy class probe must not flatten across it
		// and analyze its original receiver again.
		if a.semanticInfo.IsResolvedIndexedProperty(inner) {
			return nil, false
		}
		indices = append(indices, inner.Index)
		root = inner.Left
	}
	if len(indices) < 2 {
		return nil, false
	}
	for i, j := 0, len(indices)-1; i < j; i, j = i+1, j-1 {
		indices[i], indices[j] = indices[j], indices[i]
	}

	memberAccess, propInfo, classType, metaclass, found := a.multiIndexedClassProperty(root, expr.CommaPos.IsValid())
	if !found {
		return nil, false
	}

	expectedIndexTypes := a.getIndexedPropertyParamTypes(propInfo, classType)
	// Only claim the chain when its length matches the declared arity; a shorter
	// or longer chain indexes into the property's own (array) result type.
	if len(expectedIndexTypes) != len(indices) {
		return nil, false
	}

	pos := expr.Token.Pos
	if memberAccess != nil {
		pos = memberAccess.Member.Token.Pos
	}
	if a.rejectUnusedProperty(expr, propInfo, pos, indices...) {
		return propInfo.Type, true
	}
	if propertyHasVarIndices(propInfo) {
		return a.analyzeVarClassPropertyArguments(expr, propInfo, classType, indices, memberAccess, metaclass, nil), true
	}
	for i, indexExpr := range indices {
		indexType := a.analyzeExpressionWithExpectedType(indexExpr, expectedIndexTypes[i])
		if indexType != nil && !a.canAssign(indexType, expectedIndexTypes[i]) {
			a.addStructuredError(NewArrayIndexError(indexExpr.Pos(), expectedIndexTypes[i].String(), indexType.String()))
			return propInfo.Type, true
		}
	}
	return propInfo.Type, true
}

// indexPropertyMember separates an object's named property from a unit export.
// In Unit.List[i] the entire qualified name is the value being indexed. Probing
// Unit alone would report an unknown variable before checking the export.
func (a *Analyzer) indexPropertyMember(expr ast.Expression) (*ast.MemberAccessExpression, bool) {
	member, ok := expr.(*ast.MemberAccessExpression)
	if !ok {
		return nil, false
	}
	if _, symbols := a.unitReceiver(member.Object); symbols != nil {
		return nil, false
	}
	return member, true
}

func (a *Analyzer) multiIndexedClassProperty(root ast.Expression, allowDefault bool) (*ast.MemberAccessExpression, *types.PropertyInfo, *types.ClassType, bool, bool) {
	memberAccess, named := a.indexPropertyMember(root)
	if !named && !allowDefault {
		return nil, nil, nil, false, false
	}
	var objectType types.Type
	if named {
		objectType = a.analyzeProbedReceiver(memberAccess.Object)
	} else {
		objectType = a.analyzeIndexBase(root)
	}
	if objectType == nil {
		return nil, nil, nil, false, false
	}
	classType, metaclass := propertyIndexClassReceiver(objectType)
	if classType == nil {
		return nil, nil, nil, false, false
	}
	var propInfo *types.PropertyInfo
	if named {
		propInfo, _ = classType.GetProperty(ident.Normalize(memberAccess.Member.Value))
	} else {
		propInfo = a.getDefaultClassProperty(classType)
	}
	if propInfo == nil || !propInfo.IsIndexed || !named && !propertyHasVarIndices(propInfo) {
		return nil, nil, nil, false, false
	}

	return memberAccess, propInfo, classType, metaclass, true
}

// getDefaultClassProperty walks the class hierarchy to find a default property, if any.
func (a *Analyzer) getDefaultClassProperty(classType *types.ClassType) *types.PropertyInfo {
	for current := classType; current != nil; current = current.Parent {
		for _, propInfo := range current.Properties {
			if propInfo.IsDefault {
				return propInfo
			}
		}
	}
	return nil
}

// getIndexedPropertyParamTypes tries to determine the index parameter types for an indexed property.
// Preference order:
//  1. Getter method parameters (all parameters are index parameters)
//  2. Setter method parameters (all but the last parameter are index parameters)
//
// If no method information is available, returns nil.
func (a *Analyzer) getIndexedPropertyParamTypes(propInfo *types.PropertyInfo, classType *types.ClassType) []types.Type {
	readSpec := ""
	if propInfo.ReadKind == types.PropAccessMethod {
		readSpec = propInfo.ReadSpec
	}
	writeSpec := ""
	if propInfo.WriteKind == types.PropAccessMethod {
		writeSpec = propInfo.WriteSpec
	}
	return indexedPropertyParamTypes(propInfo.IndexParamTypes, readSpec, writeSpec,
		func(name string) *types.FunctionType {
			if methodType, found := classType.GetMethod(name); found {
				return methodType
			}
			return nil
		})
}

// getIndexedRecordPropertyParamTypes is the record counterpart of
// getIndexedPropertyParamTypes. Record accessors are recorded as field names,
// so the fallback resolves a name that turns out to be a record method.
func (a *Analyzer) getIndexedRecordPropertyParamTypes(propInfo *types.RecordPropertyInfo, recordType *types.RecordType) []types.Type {
	return indexedPropertyParamTypes(propInfo.IndexParamTypes, propInfo.ReadField, propInfo.WriteField,
		recordType.GetMethod)
}

// indexedPropertyParamTypes derives the index parameter types of an indexed
// property, shared by the class and record property shapes.
//
// Preference order:
//  1. Declared index parameters, which are authoritative and — unlike an
//     accessor method's signature — also available for expression- and
//     field-backed accessors.
//  2. Getter method parameters (all parameters are index parameters).
//  3. Setter method parameters (all but the last parameter are index parameters).
//
// readSpec and writeSpec name the accessor methods, or are empty when the
// accessor is not a method. lookupMethod returns nil for an unknown name.
// If no information is available, returns nil.
func indexedPropertyParamTypes(declared []types.Type, readSpec, writeSpec string, lookupMethod func(string) *types.FunctionType) []types.Type {
	if len(declared) > 0 {
		return declared
	}

	if readSpec != "" {
		if methodType := lookupMethod(ident.Normalize(readSpec)); methodType != nil {
			return methodType.Parameters
		}
	}

	if writeSpec != "" {
		if methodType := lookupMethod(ident.Normalize(writeSpec)); methodType != nil {
			if len(methodType.Parameters) > 0 {
				return methodType.Parameters[:len(methodType.Parameters)-1]
			}
			return []types.Type{}
		}
	}

	return nil
}

// analyzeNewArrayExpression analyzes array instantiation with 'new' keyword
//
// Examples:
//   - new Integer[16]           // 1D array
//   - new String[10, 20]        // 2D array
//   - new Float[Length(arr)+1]  // Expression-based size
func (a *Analyzer) analyzeNewArrayExpression(expr *ast.NewArrayExpression) types.Type {
	if expr == nil {
		return nil
	}

	// Resolve the element type name
	elementTypeName := expr.ElementTypeName.Value
	elementType, err := a.resolveType(elementTypeName)
	if err != nil {
		a.addStructuredError(NewUnknownNameError(expr.ElementTypeName.Token.Pos, elementTypeName))
		return nil
	}

	a.semanticInfo.SetResolvedType(expr.ElementTypeName, elementType)

	// Validate each dimension expression is an integer
	for i, dimExpr := range expr.Dimensions {
		dimType := a.analyzeExpression(dimExpr)
		if dimType == nil {
			// Error already reported by analyzeExpression
			continue
		}

		// Dimension must be integer
		if !dimType.Equals(types.INTEGER) {
			a.addStructuredError(NewArrayDimensionTypeError(dimExpr.Pos(), i+1, dimType.String()))
		}
	}

	// Construct the result type (nested arrays for multi-dimensional)
	// For 1D: array of ElementType
	// For 2D: array of (array of ElementType)
	// For 3D: array of (array of (array of ElementType))
	resultType := elementType
	for range expr.Dimensions {
		resultType = types.NewDynamicArrayType(resultType)
	}

	return resultType
}

// checkIndexedPropertyMetaclassAccess validates reading an indexed instance property
// through a class name. Only a class-method accessor is reachable without an
// instance; a field-, expression- or instance-method-backed accessor is diagnosed
// with the same messages the non-indexed metaclass path uses. Class properties are
// always allowed. Returns false when a diagnostic was emitted.
func (a *Analyzer) checkIndexedPropertyMetaclassAccess(
	classType *types.ClassType,
	propInfo *types.PropertyInfo,
	memberAccess *ast.MemberAccessExpression,
) bool {
	if propInfo.IsClassProperty {
		return true
	}
	if a.indexedWriteTargetMember == ast.Expression(memberAccess) {
		// The target of a plain assignment is never read; checkIndexedPropertyWriteTarget
		// has already validated the setter.
		return true
	}
	pos := memberAccess.Member.Token.Pos
	switch propInfo.ReadKind {
	case types.PropAccessField, types.PropAccessMethod:
		// Resolve the class-method flag across the hierarchy: an inherited class
		// method is absent from the derived class's own ClassMethodFlags map, but
		// the evaluator's LookupClassMethod finds it.
		if propInfo.ReadSpec != "" && a.isClassMethodInHierarchy(classType, propInfo.ReadSpec) {
			return true
		}
		a.addStructuredError(NewPropertyReadShouldBeStaticMethodError(pos))
		a.addStructuredError(NewClassMethodOrConstructorExpectedError(pos))
		return false
	default:
		a.addStructuredError(NewObjectReferenceNeededError(pos))
		return false
	}
}

// indexedPropertyOfMemberAccess resolves the indexed property a member access names,
// or nil when the expression is not a member access on a class, or names no indexed
// property. It does not analyze the member access.
func (a *Analyzer) indexedPropertyOfMemberAccess(expr ast.Expression) *types.PropertyInfo {
	memberAccess, ok := a.indexPropertyMember(expr)
	if !ok {
		return nil
	}
	objectType := a.analyzeExpression(memberAccess.Object)
	if objectType == nil {
		return nil
	}
	objectResolved := types.GetUnderlyingType(objectType)
	if metaclassType, ok := objectResolved.(*types.ClassOfType); ok {
		objectResolved = metaclassType.ClassType
	}
	classType, ok := objectResolved.(*types.ClassType)
	if !ok {
		return nil
	}
	propInfo, found := classType.GetProperty(ident.Normalize(memberAccess.Member.Value))
	if !found || !propInfo.IsIndexed {
		return nil
	}
	return propInfo
}

// checkIndexedPropertyWriteTarget validates writing an indexed property, including
// through a class name, where only a class-method setter is reachable. It is the
// write counterpart of checkIndexedPropertyMetaclassAccess. Returns false when a
// diagnostic was emitted, so the caller can stop before the read-side analysis
// reports the same problem a second time.
func (a *Analyzer) checkIndexedPropertyWriteTarget(target ast.Expression, propInfo *types.PropertyInfo) bool {
	memberAccess, ok := target.(*ast.MemberAccessExpression)
	if !ok {
		return true
	}
	pos := memberAccess.Member.Token.Pos
	if propInfo.WriteKind == types.PropAccessNone {
		a.addStructuredError(NewReadOnlyPropertyError(pos, memberAccess.Member.Value))
		return false
	}

	objectType := a.analyzeExpression(memberAccess.Object)
	classOf, isMetaclass := types.GetUnderlyingType(objectType).(*types.ClassOfType)
	if !isMetaclass || propInfo.IsClassProperty || classOf.ClassType == nil {
		return true
	}
	switch propInfo.WriteKind {
	case types.PropAccessField, types.PropAccessMethod:
		if propInfo.WriteSpec != "" && a.isClassMethodInHierarchy(classOf.ClassType, propInfo.WriteSpec) {
			return true
		}
		a.addStructuredError(NewPropertyWriteShouldBeStaticMethodError(pos))
		a.addStructuredError(NewClassMethodOrConstructorExpectedError(pos))
	default:
		a.addStructuredError(NewObjectReferenceNeededError(pos))
	}
	return false
}

// analyzeIndexBase analyzes the expression an index list is applied to. It is
// the ordinary expression analysis with one exception: an indexed property named
// here *is* followed by its indices, so the arity diagnostic a bare property
// reference would draw must not fire.
func (a *Analyzer) analyzeIndexBase(expr ast.Expression) types.Type {
	if typ, ok := a.probedReceivers[expr]; ok {
		delete(a.probedReceivers, expr)
		return typ
	}
	if recovery := a.inheritedIndexRecovery; recovery != nil && recovery.expression == expr {
		return recovery.result
	}
	// Only a bare name can be the property this index list belongs to. Anything
	// larger has its own structure, and setting the flag across it would also
	// silence a property named inside it — `Box(Val)[0]` indexes Box's result,
	// so the bare `Val` in there is still short of its index.
	if _, isIdent := expr.(*ast.Identifier); !isIdent {
		return a.analyzeExpression(expr)
	}
	previous := a.inIndexBase
	a.inIndexBase = true
	defer func() { a.inIndexBase = previous }()
	return a.analyzeExpression(expr)
}
