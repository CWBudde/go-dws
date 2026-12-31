package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func arrayLiteralExpectedElementCount(arrayType *types.ArrayType) int {
	if arrayType == nil || !arrayType.IsStatic() {
		return -1
	}
	if arrayType.IndexType == nil {
		return arrayType.Size()
	}

	switch indexType := types.GetUnderlyingType(arrayType.IndexType).(type) {
	case *types.EnumType:
		return len(indexType.OrderedNames)
	case *types.BooleanType:
		return 2
	case *types.SubrangeType:
		return indexType.HighBound - indexType.LowBound + 1
	}

	return arrayType.Size()
}

// ============================================================================
// Literal Analysis
// ============================================================================
// This file consolidates analysis of literal expressions:
// - Array literals
// - Record literals
// - Set literals

// A dynamic host map supplies type context for anonymous records even
// inside heterogeneous arrays. Keep that context local to map literals so
// ordinary Variant expressions retain their usual inference rules.
var dynamicMapArray = types.NewDynamicArrayType(types.VARIANT)

func dynamicMapValueType(expr ast.Expression) types.Type {
	switch expr.(type) {
	case *ast.RecordLiteralExpression:
		return &types.RecordType{MapElement: types.VARIANT}
	case *ast.ArrayLiteralExpression, *ast.SetLiteral:
		return dynamicMapArray
	default:
		return types.VARIANT
	}
}

// analyzeArrayLiteral analyzes an array literal expression.
// Type inference, element validation, numeric promotion.
func (a *Analyzer) analyzeArrayLiteral(lit *ast.ArrayLiteralExpression, expectedType types.Type) (resolvedType types.Type) {
	defer func() { a.semanticInfo.SetResolvedType(lit, resolvedType) }()
	if lit == nil {
		return nil
	}

	originalExpectedType := expectedType

	var expectedArrayType *types.ArrayType
	if expectedType != nil {
		if arr, ok := types.GetUnderlyingType(expectedType).(*types.ArrayType); ok {
			expectedArrayType = arr
		} else if types.GetUnderlyingType(expectedType).TypeKind() == "VARIANT" {
			// An array value can be boxed into a Variant; infer the array's
			// own type from its elements.
			expectedType = nil
			originalExpectedType = nil
		} else {
			a.addError("array literal cannot be assigned to non-array type %s at %s",
				expectedType.String(), lit.Token.Pos.String())
			return nil
		}
	}

	// Empty literal requires explicit context
	if len(lit.Elements) == 0 {
		if expectedArrayType == nil {
			if expectedType == nil {
				// Empty array constructor without context (e.g. `var a := []`):
				// infer array of Variant.
				arrType := types.NewDynamicArrayType(types.VARIANT)
				a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
					Token: lit.Token,
					Name:  arrType.String(),
				})
				return arrType
			}
			a.addError("cannot infer type for empty array literal at %s", lit.Token.Pos.String())
			return nil
		}
		// Allow empty arrays for array of const / array of Variant (Format function)
		a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
			Token: lit.Token,
			Name:  originalExpectedType.String(),
		})
		return originalExpectedType
	}

	var inferredElementType types.Type
	hasErrors := false
	hasRanges := false
	hasIncompatibleElements := false

	for idx, elem := range lit.Elements {
		var elementExpected types.Type
		if expectedArrayType == dynamicMapArray {
			elementExpected = dynamicMapValueType(elem)
		} else if expectedArrayType != nil {
			elementExpected = expectedArrayType.ElementType
		}

		var elemType types.Type
		if rangeExpr, isRange := elem.(*ast.RangeExpression); isRange {
			// Array constructors expand ordinal ranges ([1..3] → 1,2,3).
			hasRanges = true
			elemType = a.analyzeArrayRangeElement(rangeExpr)
			if elemType == nil {
				hasErrors = true
				continue
			}
		} else {
			elemType = a.analyzeExpressionWithExpectedType(elem, elementExpected)
		}
		if elemType == nil {
			hasErrors = true
			continue
		}

		// Array construction reads a routine as a call unless the expected
		// element signature accepts its reference. Preserve the arity error,
		// then use the call's result even when arguments were missing.
		_, explicitReference := elem.(*ast.AddressOfExpression)
		if types.IsPointerType(elemType) && (!explicitReference || elementExpected != nil) &&
			(elementExpected == nil || !a.canAssign(elemType, elementExpected)) {
			if elementExpected == nil {
				a.reportImplicitCallArity(elem)
			}
			switch pointer := types.GetUnderlyingType(elemType).(type) {
			case *types.FunctionPointerType:
				elemType = pointer.ReturnType
			case *types.MethodPointerType:
				elemType = pointer.ReturnType
			}
			if elemType == nil {
				elemType = types.VOID
			}
		}
		if elemType.Equals(types.VOID) {
			previous := inferredElementType
			if previous == nil {
				previous = types.NIL
			}
			a.stopArrayLiteral(lit, idx, elemType, previous)
			return nil
		}

		if expectedArrayType != nil {
			if inferredElementType == nil {
				// An Integer remains the constructor's inferred element type even
				// when its eventual target is array of Float (array_of_proc2).
				inferredElementType = elemType
				if _, integer := elem.(*ast.IntegerLiteral); integer {
					inferredElementType = types.INTEGER
				}
			}
			// This enables heterogeneous arrays like ['string', 123, 3.14] for Format()
			// Migrated from CONST to VARIANT for proper dynamic typing
			elemTypeUnderlying := types.GetUnderlyingType(expectedArrayType.ElementType)
			if elemTypeUnderlying.TypeKind() == "VARIANT" {
				// Accept any element type for array of Variant
				continue
			}

			// TAssignArrayConstantExpr also accepts an enum destination
			// whose base type matches the constructor's integer elements.
			if expectedArrayType.IsDynamic() && elemTypeUnderlying.TypeKind() == "ENUM" && types.GetUnderlyingType(elemType) == types.INTEGER {
				continue
			}
			if !a.canAssign(elemType, expectedArrayType.ElementType) {
				// nil would otherwise defer to the other elements' type and let
				// the constructor pass the assignment check.
				_, elemIsNil := types.GetUnderlyingType(elemType).(*types.NilType)
				if a.inArrayAssignment && !elemIsNil {
					hasIncompatibleElements = true
				} else {
					a.addError("array element %d has type %s, expected %s at %s",
						idx+1, elemType.String(), expectedArrayType.ElementType.String(), elem.Pos().String())
					hasErrors = true
				}
			}
			if !hasIncompatibleElements {
				continue
			}
		}

		if inferredElementType == nil {
			inferredElementType = elemType
			continue
		}

		underlyingCurrent := types.GetUnderlyingType(elemType)
		underlyingInferred := types.GetUnderlyingType(inferredElementType)
		if currentArray, ok := underlyingCurrent.(*types.ArrayType); ok && currentArray.IsStatic() {
			if inferredArray, ok := underlyingInferred.(*types.ArrayType); ok && inferredArray.IsStatic() &&
				currentArray.Size() != inferredArray.Size() {
				// AddElementExpr rejects rows of different sizes immediately, with
				// the new row first and the previously inferred row second.
				a.stopArrayLiteral(lit, idx, elemType, inferredElementType)
				return nil
			}
		}

		if underlyingInferred.Equals(underlyingCurrent) {
			continue
		}

		// nil elements defer to any reference-typed element ([nil, TObject.Create]
		// infers array of TObject).
		if _, inferredIsNil := underlyingInferred.(*types.NilType); inferredIsNil {
			inferredElementType = elemType
			continue
		}
		if _, currentIsNil := underlyingCurrent.(*types.NilType); currentIsNil {
			continue
		}

		// If the current element fits in the inferred type, keep the inferred type.
		if a.canAssign(elemType, inferredElementType) {
			continue
		}

		// If we can widen the inferred type to the current element, do so.
		if a.canAssign(inferredElementType, elemType) {
			inferredElementType = elemType
			continue
		}

		// For class types, widen to the nearest common ancestor (e.g., TObject)
		if inferredClass, ok := underlyingInferred.(*types.ClassType); ok {
			if currentClass, ok := underlyingCurrent.(*types.ClassType); ok {
				if common := a.findCommonBaseClass(inferredClass, currentClass); common != nil {
					inferredElementType = common
					continue
				}
			}
		}

		// Attempt numeric promotion (e.g., Integer + Float -> Float)
		if promoted := types.PromoteTypes(underlyingInferred, underlyingCurrent); promoted != nil {
			inferredElementType = promoted
			continue
		}

		// Heterogeneous array constructor (e.g. [1, 'a', 3.14]): widen to
		// Variant, matching DWScript's array-of-const semantics.
		inferredElementType = types.VARIANT
	}

	if hasErrors {
		return nil
	}

	if expectedArrayType != nil && !hasIncompatibleElements {
		if expectedArrayType.IsStatic() && !hasRanges && len(lit.Elements) != arrayLiteralExpectedElementCount(expectedArrayType) {
			actualLiteralType := types.NewStaticArrayType(expectedArrayType.ElementType, 0, len(lit.Elements)-1)
			a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
				Token: lit.Token,
				Name:  actualLiteralType.String(),
			})
			return actualLiteralType
		}

		a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
			Token: lit.Token,
			Name:  originalExpectedType.String(),
		})
		return originalExpectedType
	}

	if inferredElementType == nil {
		a.addError("unable to infer element type for array literal at %s", lit.Token.Pos.String())
		return nil
	}

	elementUnderlying := types.GetUnderlyingType(inferredElementType)
	if hasRanges {
		// Ranges expand at runtime, so the literal size is not static.
		arrayType := types.NewDynamicArrayType(elementUnderlying)
		a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
			Token: lit.Token,
			Name:  arrayType.String(),
		})
		return arrayType
	}
	size := len(lit.Elements)
	arrayType := types.NewStaticArrayType(elementUnderlying, 0, size-1)

	a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
		Token: lit.Token,
		Name:  arrayType.String(),
	})

	return arrayType
}

// stopArrayLiteral mirrors AddElementExpr's compiler stop. The parser retains
// the scanner cursor, which need not be the start of the offending expression.
func (a *Analyzer) stopArrayLiteral(lit *ast.ArrayLiteralExpression, index int, actual, previous types.Type) {
	var pos token.Position
	if index < len(lit.ElementPositions) {
		pos = lit.ElementPositions[index]
	} else {
		pos = lit.Elements[index].Pos()
	}
	err := NewIncompatibleTypesPairError(pos,
		semanticTypeNameForDiagnostic(actual), semanticTypeNameForDiagnostic(previous))
	err.AfterChildren = true
	// Upstream raises the stop once the element is read, so the element's own
	// diagnostics precede it although they display after Pos (array_of_proc2).
	err.Cursor = lit.Elements[index].End()
	a.addCompilerStop(err)
}

// ReadArrayConstantRange checks each endpoint before comparing their types.
// The tokenizer points to the second dot, then the comma or closing bracket.
func (a *Analyzer) analyzeArrayRangeElement(expr *ast.RangeExpression) types.Type {
	pos := expr.AfterBoundPos
	if !pos.IsValid() {
		pos = expr.End()
	}
	first, startType := a.arrayRangeConstant(expr.Start, previousColumn(expr.Token.End()))
	last, endType := a.arrayRangeConstant(expr.RangeEnd, pos)
	if startType == nil || endType == nil {
		return nil
	}
	if !compatibleRangeTypes(startType, endType, false) {
		a.addStructuredError(NewRangeTypeMismatchError(pos, startType.String(), endType.String()))
		return nil
	}
	if _, ok := types.ArrayRangeSize(first, last); !ok {
		a.addStructuredError(NewGenericError(pos, "Range is too large"))
		return nil
	}
	return startType
}

func (a *Analyzer) arrayRangeConstant(expr ast.Expression, pos token.Position) (int64, types.Type) {
	typ := a.analyzeRangeBound(expr)
	if typ == nil {
		return 0, nil
	}
	switch types.GetUnderlyingType(typ).TypeKind() {
	case "INTEGER", "ENUM", "SUBRANGE":
		value, err := a.evaluateConstant(expr)
		if ordinal, ok := value.(int64); ok && err == nil {
			return ordinal, typ
		}
		a.addStructuredError(NewGenericError(pos, "Constant expression expected"))
	default:
		a.addStructuredError(NewGenericError(pos, "Ordinal expression expected"))
	}
	return 0, nil
}

// analyzeRecordLiteral analyzes a record literal expression.
func (a *Analyzer) analyzeRecordLiteral(lit *ast.RecordLiteralExpression, expectedType types.Type) types.Type {
	if lit == nil {
		return nil
	}

	var recordType *types.RecordType

	// Check if this is a typed record literal (has TypeName)
	if lit.TypeName != nil {
		// Typed record literal: TPoint(x: 10; y: 20)
		// Look up the type by name
		typeName := lit.TypeName.Value
		resolvedType, err := a.resolveType(typeName)
		if err != nil {
			a.addError("unknown record type '%s' in record literal", typeName)
			return nil
		}

		var ok bool
		recordType, ok = resolvedType.(*types.RecordType)
		if !ok {
			a.addError("'%s' is not a record type, got %s", typeName, resolvedType.String())
			return nil
		}

		// If expectedType is provided, verify it matches
		if expectedType != nil {
			if expectedRecordType, ok := types.GetUnderlyingType(expectedType).(*types.RecordType); ok {
				if expectedRecordType.MapElement == nil && expectedRecordType.Name != recordType.Name {
					a.addError("record literal type '%s' does not match expected type '%s'",
						recordType.Name, expectedRecordType.Name)
					return nil
				}
			}
		}
	} else {
		// Anonymous record literal: (x: 10; y: 20)
		// Requires expectedType from context
		if expectedType == nil {
			a.addError("anonymous record literal requires type context (use explicit type annotation or typed literal)")
			return nil
		}

		var ok bool
		recordType, ok = types.GetUnderlyingType(expectedType).(*types.RecordType)
		if !ok {
			a.addError("record literal requires a record type, got %s", expectedType.String())
			return nil
		}
	}

	// Give each literal its own concrete field list. The host signature is
	// shared by all calls and only describes the element type.
	if recordType.MapElement != nil {
		fields := make(map[string]types.Type, len(lit.Fields))
		for _, field := range lit.Fields {
			if field.Name != nil {
				fields[field.Name.Value] = recordType.MapElement
			}
		}
		literal := types.NewRecordType("", fields)
		literal.MapElement = recordType.MapElement
		recordType = literal
	}

	// Track which fields have been initialized
	initializedFields := make(map[string]bool)

	// Validate each field in the literal
	for _, field := range lit.Fields {
		// Skip positional fields (not yet implemented)
		if field.Name == nil {
			a.addError("positional record field initialization not yet supported")
			continue
		}

		fieldName := field.Name.Value
		// Normalize field name to lowercase for case-insensitive comparison
		lowerFieldName := ident.Normalize(fieldName)

		// Check for duplicate field initialization
		if initializedFields[lowerFieldName] {
			a.addError("duplicate field '%s' in record literal", fieldName)
			continue
		}
		initializedFields[lowerFieldName] = true

		// Check if field exists in record type
		expectedFieldType, exists := recordType.Fields[lowerFieldName]
		if !exists {
			a.addError("field '%s' does not exist in record type '%s'", fieldName, recordType.Name)
			continue
		}

		// A record literal may only initialize fields visible from this scope.
		if !a.checkRecordMemberVisibility(recordType, lowerFieldName, fieldName, field.Name.Token.Pos) {
			continue
		}

		// Type-check the field value
		context := expectedFieldType
		if recordType.MapElement == types.VARIANT {
			context = dynamicMapValueType(field.Value)
		}
		actualType := a.analyzeExpressionWithExpectedType(field.Value, context)
		if actualType == nil {
			continue
		}

		// Check type compatibility
		if !a.canAssign(actualType, expectedFieldType) {
			msg := fmt.Sprintf("cannot assign %s to %s in field '%s'", actualType.String(), expectedFieldType.String(), fieldName)
			if recordType.MapElement != nil {
				a.addStructuredError(NewGenericError(field.Value.Pos(), msg))
			} else {
				a.addError("%s", msg)
			}
		}
	}

	// Omitted fields are not an error: DWScript allows a partial record
	// constructor and default-initializes every field the literal does not name
	// (see SetOfPass/set_in_record, where `const rA : TRecord = (A: [enumOne])`
	// leaves `B` as the empty set). The runtime supplies those defaults through
	// createRecordZeroValue -> getZeroValueForType.

	return recordType
}

// Enum constants carry the declaration's type even when the set or another
// element names an alias of it.
func sameSetElementType(left, right types.Type) bool {
	if enum, ok := types.GetUnderlyingType(left).(*types.EnumType); ok {
		return enum.Equals(types.GetUnderlyingType(right))
	}
	return left.Equals(right)
}

// analyzeSetLiteralWithContext analyzes a set literal expression with optional type context
func (a *Analyzer) analyzeSetLiteralWithContext(lit *ast.SetLiteral, expectedType types.Type) (resolvedType types.Type) {
	defer func() { a.semanticInfo.SetResolvedType(lit, resolvedType) }()
	if lit == nil {
		return nil
	}

	// When no type context is available, check if any element is non-ordinal.
	// In DWScript, array constructors use the same [] syntax as sets; literals
	// containing non-ordinal values must therefore be treated as array literals.
	var preAnalyzed []types.Type
	if expectedType == nil && len(lit.Elements) > 0 {
		// A bracket literal containing a range with no set-type context is an
		// array constructor with the range expanded ([1..3, 5] → 1,2,3,5).
		for _, elem := range lit.Elements {
			if _, isRange := elem.(*ast.RangeExpression); isRange {
				arrayLit := &ast.ArrayLiteralExpression{
					BaseNode:         lit.BaseNode,
					Elements:         lit.Elements,
					ElementPositions: lit.ElementPositions,
				}
				resultType := a.analyzeArrayLiteral(arrayLit, nil)
				if resultType != nil && a.semanticInfo != nil {
					a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
						Token: lit.Token,
						Name:  resultType.String(),
					})
				}
				return resultType
			}
		}

		preAnalyzed = make([]types.Type, len(lit.Elements))
		for i, elem := range lit.Elements {
			// Ranges are ordinal by definition; evaluate bounds later
			if _, isRange := elem.(*ast.RangeExpression); isRange {
				continue
			}

			elemType := a.analyzeExpression(elem)
			preAnalyzed[i] = elemType

			if elemType != nil && !types.IsOrdinalType(elemType) {
				arrayLit := &ast.ArrayLiteralExpression{
					BaseNode:         lit.BaseNode,
					Elements:         lit.Elements,
					ElementPositions: lit.ElementPositions,
				}
				resultType := a.analyzeArrayLiteral(arrayLit, nil)

				// Preserve the inferred array type on the original literal so the interpreter
				// evaluates it as an array rather than a set.
				if resultType != nil && a.semanticInfo != nil {
					a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
						Token: lit.Token,
						Name:  resultType.String(),
					})
				}
				return resultType
			}
		}
	}

	// If we have an expected type, it should be a SetType
	var expectedSetType *types.SetType
	if expectedType != nil {
		var ok bool
		expectedSetType, ok = expectedType.(*types.SetType)
		if !ok {
			a.addError("set literal cannot be assigned to non-set type %s at %s",
				expectedType.String(), lit.Token.Pos.String())
			return nil
		}
	}

	// Empty set literal
	if len(lit.Elements) == 0 {
		if expectedSetType != nil {
			// Annotate so the interpreter can materialize the typed empty set.
			if a.semanticInfo != nil {
				a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
					Token: lit.Token,
					Name:  expectedSetType.String(),
				})
			}
			return expectedSetType
		}
		// An empty bracket literal without context is an empty array
		// constructor (e.g. `var a := []`); infer array of Variant and
		// annotate so the interpreter evaluates it as an array.
		arrType := types.NewDynamicArrayType(types.VARIANT)
		if a.semanticInfo != nil {
			a.semanticInfo.SetType(lit, &ast.TypeAnnotation{
				Token: lit.Token,
				Name:  arrType.String(),
			})
		}
		return arrType
	}

	// Analyze all elements and check they are of the same ordinal type
	// Support all ordinal types (Integer, String/Char, Enum, Subrange)
	var elementType types.Type
	for i, elem := range lit.Elements {
		var elemType types.Type

		// Check if this is a range expression (e.g., 1..10 or 'a'..'z')
		if rangeExpr, isRange := elem.(*ast.RangeExpression); isRange {
			startType := a.analyzeRangeBound(rangeExpr.Start)
			endType := a.analyzeRangeBound(rangeExpr.RangeEnd)
			if startType == nil || endType == nil {
				continue
			}
			if !compatibleRangeTypes(startType, endType, false) {
				a.addStructuredError(NewRangeTypeMismatchError(rangeExpr.Start.Pos(), startType.String(), endType.String()))
				continue
			}

			elemType = startType
		} else {
			// Regular element (not a range)
			if preAnalyzed != nil {
				elemType = preAnalyzed[i]
				if elemType == nil {
					elemType = a.analyzeExpression(elem)
				}
			} else {
				elemType = a.analyzeExpression(elem)
			}
			if elemType == nil {
				// Error already reported
				continue
			}

			// Element must be an ordinal type
			if !types.IsOrdinalType(elemType) {
				a.addError("set element must be an ordinal value, got %s at %s",
					elemType.String(), elem.Pos().String())
				continue
			}
		}

		boundsType := elemType
		if expectedSetType != nil {
			boundsType = expectedSetType.ElementType
		}
		a.checkSetElementBounds(elem, boundsType)

		// First element determines the element type
		if elementType == nil {
			elementType = elemType
		} else {
			// All elements must be of the same ordinal type
			if !sameSetElementType(elemType, elementType) {
				a.addError("type mismatch in set literal: expected %s, got %s at %s",
					elementType.String(), elemType.String(), elem.Pos().String())
			}
		}
	}

	if elementType == nil {
		// All elements had errors
		return nil
	}

	// If we have an expected set type, verify the element type matches
	if expectedSetType != nil {
		if !sameSetElementType(elementType, expectedSetType.ElementType) {
			a.addError("type mismatch in set literal: expected set of %s, got set of %s at %s",
				expectedSetType.ElementType.String(), elementType.String(), lit.Token.Pos.String())
			return expectedSetType // Return expected type to continue analysis
		}
		return expectedSetType
	}

	// Create and return a new set type based on inferred element type
	return types.NewSetType(elementType)
}

// analyzeAnonymousRecordExpression analyzes DWScript's anonymous record
// constructor expression (`record a := 1; b := 'x'; end`).
//
// Unlike an anonymous RecordLiteralExpression, this form needs no expected type:
// it is structurally typed, so the field names together with the inferred types
// of their value expressions establish an unnamed record type. Properties and
// inline methods add members to that type.
func (a *Analyzer) analyzeAnonymousRecordExpression(expr *ast.AnonymousRecordExpression) types.Type {
	if expr == nil {
		return nil
	}

	recordType := types.NewRecordType("", nil)
	memberNames := make(map[string]bool)

	for _, field := range expr.Fields {
		if field == nil || field.Name == nil {
			continue
		}

		key := ident.Normalize(field.Name.Value)
		if memberNames[key] {
			a.addError("duplicate field '%s' in record expression", field.Name.Value)
			return nil
		}
		memberNames[key] = true

		if field.Type != nil {
			typ, err := a.resolveTypeExpression(field.Type)
			if err != nil {
				a.addStructuredError(NewGenericError(field.Type.Pos(), err.Error()))
				continue
			}
			a.validateFieldInitializer(&ast.FieldDecl{BaseNode: field.BaseNode, InitValue: field.Value}, field.Name.Value, typ)
			recordType.AddField(field.Name.Value, typ, true)
			continue
		}
		fieldType := a.analyzeExpression(field.Value)
		if fieldType == nil {
			return nil
		}
		fieldType = a.applyImplicitCallType(field.Value, fieldType)

		recordType.AddField(field.Name.Value, fieldType, true)
	}
	for _, prop := range expr.Properties {
		if prop.Name == nil {
			continue
		}
		key := ident.Normalize(prop.Name.Value)
		if memberNames[key] {
			a.addStructuredError(NewGenericError(prop.Name.Token.Pos, "duplicate member in record expression: "+prop.Name.Value))
			return nil
		}
		memberNames[key] = true
		indexTypes := a.resolveRecordPropertyIndexParamTypes(prop.IndexParams)
		if prop.Type == nil {
			continue
		}
		propType, err := a.resolveTypeExpression(prop.Type)
		if err != nil {
			a.addError("unknown type for property '%s' in record expression", prop.Name.Value)
			return nil
		}
		if prop.IsAutoProperty && !recordType.HasField(prop.ReadField) {
			recordType.AddField(prop.ReadField, propType, false)
			memberNames[ident.Normalize(prop.ReadField)] = true
		}
		info := &types.RecordPropertyInfo{
			Visibility: int(prop.Visibility),
			Name:       prop.Name.Value, Type: propType,
			ReadField: prop.ReadField, WriteField: prop.WriteField,
			IsDefault: prop.IsDefault, IsIndexed: len(prop.IndexParams) > 0,
			IndexParamTypes: indexTypes,
			IndexParamNames: propertyIndexParamNames(prop.IndexParams),
			IndexParamModes: propertyIndexParamModes(prop.IndexParams),
			IsClassProperty: prop.IsClassProperty,
		}
		switch {
		case prop.ReadField != "":
			info.ReadKind = types.PropAccessField
		case prop.ReadExpr != nil:
			info.ReadKind = types.PropAccessExpression
			info.ReadExpr = prop.ReadExpr
		}
		switch {
		case prop.WriteField != "":
			info.WriteKind = types.PropAccessField
		case prop.WriteStmt != nil:
			info.WriteKind = types.PropAccessExpression
			info.WriteExpr = prop.WriteStmt
		}
		recordType.Properties[key] = info
	}
	for _, method := range expr.Methods {
		if method == nil || method.Name == nil {
			continue
		}
		key := ident.Normalize(method.Name.Value)
		if memberNames[key] {
			a.addStructuredError(NewGenericError(method.Name.Token.Pos, "duplicate member in record expression: "+method.Name.Value))
			return nil
		}
		memberNames[key] = true
		params := make([]types.Type, 0, len(method.Parameters))
		for _, param := range method.Parameters {
			paramType, err := a.resolveTypeExpression(param.Type)
			if err != nil {
				a.addError("unknown parameter type in record expression method '%s'", method.Name.Value)
				return nil
			}
			params = append(params, paramType)
		}
		var result types.Type
		if method.ReturnType != nil {
			var err error
			result, err = a.resolveTypeExpression(method.ReturnType)
			if err != nil {
				a.addError("unknown return type in record expression method '%s'", method.Name.Value)
				return nil
			}
		}
		var signature *types.FunctionType
		if result == nil {
			signature = types.NewProcedureType(params)
		} else {
			signature = types.NewFunctionType(params, result)
		}
		signature.Name, signature.IsClassMethod = method.Name.Value, method.IsClassMethod
		a.setMemberParameterMetadata(signature, method.Parameters, recordType)
		info := &types.MethodInfo{Signature: signature, IsClassMethod: method.IsClassMethod}
		if method.IsClassMethod {
			recordType.ClassMethods[key] = signature
			recordType.ClassMethodNames[key] = method.Name.Value
			recordType.ClassMethodOverloads[key] = append(recordType.ClassMethodOverloads[key], info)
		} else {
			recordType.Methods[key] = signature
			recordType.MethodNames[key] = method.Name.Value
			recordType.MethodOverloads[key] = append(recordType.MethodOverloads[key], info)
		}
	}
	for _, method := range expr.Methods {
		if method != nil && method.Body != nil {
			a.analyzeRecordMethodBody(method, recordType)
		}
	}

	a.validateRecordPropertyDeclarations(recordType, expr.Properties, expr.Methods)
	return recordType
}

// checkSetElementBounds reports DWScript's "Element is out of set bounds" for a
// set element whose ordinal is known at compile time and falls outside the set's
// element type. A cast is the usual way to produce one (`[TMyEnum(3)]`).
//
// Elements that are not compile-time constants are left alone: DWScript checks
// those at run time, where an out-of-range ordinal is simply never a member.
func (a *Analyzer) checkSetElementBounds(elem ast.Expression, boundsType types.Type) {
	if elem == nil || boundsType == nil {
		return
	}

	low, high, ok := types.OrdinalBounds(boundsType)
	if !ok {
		return
	}

	if rangeExpr, isRange := elem.(*ast.RangeExpression); isRange {
		a.checkSetElementBounds(rangeExpr.Start, boundsType)
		a.checkSetElementBounds(rangeExpr.RangeEnd, boundsType)
		return
	}

	ordinal, err := a.evaluateConstantInt(elem)
	if err != nil {
		return
	}

	if ordinal < low || ordinal > high {
		a.addError("Element is out of set bounds at %s", elem.Pos().String())
	}
}

// analyzeRecordConstant mirrors ReadConstRecord. Lookup precedes reading the
// value, and only an unknown field stops the entire declaration.
func (a *Analyzer) analyzeRecordConstant(lit *ast.RecordLiteralExpression, record *types.RecordType) map[string]any {
	a.semanticInfo.SetResolvedType(lit, record)
	seen := make(map[string]bool)
	values := make(map[string]any)
	for _, field := range lit.Fields {
		name := field.Name.Value
		key := ident.Normalize(name)
		expected, found := record.Fields[key]
		if !found {
			a.addCompilerStop(NewAccessibleMemberError(field.Name.Pos(), name, record.Name))
		}
		a.checkRecordMemberVisibility(record, key, name, field.Name.Pos())
		if seen[key] {
			a.addStructuredError(NewGenericError(field.Name.Pos(), "Field has already been set"))
		}
		seen[key] = true
		if nested, ok := field.Value.(*ast.RecordLiteralExpression); ok {
			if child, ok := types.GetUnderlyingType(expected).(*types.RecordType); ok && nested.TypeName == nil {
				values[name] = a.analyzeRecordConstant(nested, child)
				continue
			}
		}
		actual := a.analyzeExpressionWithExpectedType(field.Value, expected)
		if actual == nil {
			continue
		}
		pos := field.ValueCheckPos
		if !pos.IsValid() {
			pos = field.Value.End()
		}
		value, err := a.evaluateConstant(field.Value)
		switch {
		case err != nil:
			a.addStructuredError(NewGenericError(pos, "Constant expression expected"))
		case !a.canAssign(actual, expected):
			a.addStructuredError(NewGenericError(pos, fmt.Sprintf("Invalid const type %q expected %q",
				semanticTypeNameForDiagnostic(actual), semanticTypeNameForDiagnostic(expected))))
		default:
			values[name] = value
		}
	}
	return values
}
