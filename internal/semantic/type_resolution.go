package semantic

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Type Resolution
// ============================================================================

type notATypeError string

func (name notATypeError) Error() string { return string(name) + " is not a Type" }

// resolveTypeExpression resolves a TypeExpression directly from the AST to a Type.
// This is preferred over resolveType(getTypeExpressionName()) because it avoids
// string conversion issues with complex expressions like negative array bounds.
func (a *Analyzer) resolveTypeExpression(typeExpr ast.TypeExpression) (resolvedType types.Type, resolveErr error) {
	defer func() {
		if resolveErr == nil && resolvedType != nil {
			a.semanticInfo.SetResolvedType(typeExpr, resolvedType)
		}
	}()
	if typeExpr == nil {
		return nil, fmt.Errorf("nil type expression")
	}

	if _, ok := typeExpr.(*ast.InvalidTypeExpression); ok {
		return nil, nil
	}

	if annotation, ok := typeExpr.(*ast.TypeAnnotation); ok && annotation.InlineType != nil {
		return a.resolveTypeExpression(annotation.InlineType)
	}
	if annotation, ok := typeExpr.(*ast.ArrayTypeAnnotation); ok {
		return a.resolveTypeExpression(&ast.ArrayTypeNode{
			ElementType:        annotation.ElementType,
			IndexType:          annotation.IndexType,
			IndexDelimiter:     annotation.HighBoundSeparator,
			LowBound:           annotation.LowBound,
			HighBound:          annotation.HighBound,
			LowBoundDelimiter:  annotation.LowBoundDelimiter,
			HighBoundSeparator: annotation.HighBoundSeparator,
			Token:              annotation.Token,
		})
	}

	// Handle SetTypeNode directly to validate element type without string round-tripping
	if setNode, ok := typeExpr.(*ast.SetTypeNode); ok {
		return a.resolveSetTypeNode(setNode)
	}

	// Handle ArrayTypeNode directly to avoid string conversion issues
	if arrayNode, ok := typeExpr.(*ast.ArrayTypeNode); ok {
		return a.resolveArrayTypeNode(arrayNode)
	}

	if recordNode, ok := typeExpr.(*ast.RecordTypeNode); ok {
		return a.resolveRecordTypeNode(recordNode)
	}
	if pointerNode, ok := typeExpr.(*ast.FunctionPointerTypeNode); ok {
		return a.resolveFunctionPointerTypeNode(pointerNode)
	}

	// Handle ClassOfTypeNode directly (metaclass type resolution)
	if classOfNode, ok := typeExpr.(*ast.ClassOfTypeNode); ok {
		return a.resolveClassOfTypeNode(classOfNode)
	}

	// For other type expressions, fall back to string-based resolution
	typeName := getTypeExpressionName(typeExpr)
	resolved, err := a.resolveType(typeName)
	if err == nil && resolved != nil {
		a.warnDeprecatedResolvedType(typeExpr, resolved)
	}
	return resolved, err
}

func (a *Analyzer) resolveRecordTypeNode(recordNode *ast.RecordTypeNode) (types.Type, error) {
	// Anonymous inline records get the same visibility diagnostics as named
	// ones. A single node can be resolved more than once (for example when a
	// declaration is analyzed and its type later re-resolved), so report only
	// the first time.
	if len(recordNode.VisibilitySections) > 0 && !a.reportedInlineRecordVisibility[recordNode] {
		if a.reportedInlineRecordVisibility == nil {
			a.reportedInlineRecordVisibility = make(map[*ast.RecordTypeNode]bool)
		}
		a.reportedInlineRecordVisibility[recordNode] = true
		a.checkRecordVisibilitySections(recordNode.VisibilitySections)
	}

	recordType := types.NewRecordType("", make(map[string]types.Type))

	for _, field := range recordNode.Fields {
		fieldName := field.Name.Value
		fieldKey := ident.Normalize(fieldName)
		if _, exists := recordType.Fields[fieldKey]; exists {
			if !recordNode.Incomplete {
				return nil, fmt.Errorf("%s", errors.FormatNameAlreadyExists(fieldName, field.Token.Pos.Line, field.Token.Pos.Column))
			}
			a.addStructuredError(NewGenericError(field.Token.Pos,
				fmt.Sprintf("There is already a field with name %q", recordType.FieldNames[fieldKey])))
			continue
		}

		var fieldType types.Type
		if field.Type != nil {
			resolved, err := a.resolveTypeExpression(field.Type)
			if err != nil {
				return nil, err
			}
			fieldType = resolved
		} else if field.InitValue != nil {
			fieldType = a.analyzeExpression(field.InitValue)
		}
		if fieldType == nil {
			return nil, fmt.Errorf("field '%s' in inline record must have either a type or initializer", fieldName)
		}

		recordType.AddField(fieldName, fieldType, field.InitValue != nil)
		recordType.SetFieldVisibility(fieldName, int(field.Visibility))
	}

	indexSignatures := make([][]types.Type, len(recordNode.Properties))
	for i, prop := range recordNode.Properties {
		indexSignatures[i] = a.resolveRecordPropertyIndexParamTypes(prop.IndexParams)
	}

	for i, prop := range recordNode.Properties {
		if prop.Type == nil {
			continue
		}
		propType, err := a.resolveTypeExpression(prop.Type)
		if err != nil {
			if recordNode.Incomplete {
				a.addStructuredError(NewGenericError(prop.Token.Pos, fmt.Sprintf(
					"unknown type '%s' for property '%s' in inline record", getTypeExpressionName(prop.Type), prop.Name.Value)))
				continue
			}
			return nil, err
		}
		propKey := ident.Normalize(prop.Name.Value)
		propInfo := &types.RecordPropertyInfo{
			Name:       prop.Name.Value,
			Type:       propType,
			ReadField:  prop.ReadField,
			WriteField: prop.WriteField,
			IsDefault:  prop.IsDefault,
			IsIndexed:  len(prop.IndexParams) > 0,

			DeprecatedMessage: prop.DeprecatedMessage,
			IsDeprecated:      prop.IsDeprecated,

			IndexParamTypes: indexSignatures[i],
			IndexParamNames: propertyIndexParamNames(prop.IndexParams),
			IndexParamModes: propertyIndexParamModes(prop.IndexParams),
			IsClassProperty: prop.IsClassProperty,
		}
		switch {
		case prop.ReadField != "":
			propInfo.ReadKind = types.PropAccessField
		case prop.ReadExpr != nil:
			propInfo.ReadKind = types.PropAccessExpression
			propInfo.ReadExpr = prop.ReadExpr
		default:
			propInfo.ReadKind = types.PropAccessNone
		}
		switch {
		case prop.WriteField != "":
			propInfo.WriteKind = types.PropAccessField
		case prop.WriteStmt != nil:
			propInfo.WriteKind = types.PropAccessExpression
			propInfo.WriteExpr = prop.WriteStmt
		default:
			propInfo.WriteKind = types.PropAccessNone
		}
		recordType.Properties[propKey] = propInfo
	}

	if recordNode.Incomplete {
		a.analyzeIncompleteInlineRecordMethods(recordNode, recordType)
	}
	a.validateRecordPropertyDeclarations(recordType, recordNode.Properties, recordNode.Methods)
	if recordNode.Incomplete {
		return nil, nil
	}
	return recordType, nil
}

type memberTypeWarning struct {
	pos   token.Position
	index int
}

func (a *Analyzer) warnDeprecatedResolvedType(expr ast.TypeExpression, resolved types.Type) {
	if resolved == nil {
		return
	}

	pos := expr.Pos()
	if named, ok := expr.(*ast.TypeAnnotation); ok && named.ColonPos.IsValid() {
		pos = named.ColonPos
	}
	before := len(a.errors)
	switch t := types.GetUnderlyingType(resolved).(type) {
	case *types.ClassType:
		a.warnDeprecatedClassUsage(t, pos)
	case *types.ClassOfType:
		a.warnDeprecatedClassUsage(t.ClassType, pos)
	}
	if a.memberTypeWarnings == nil || len(a.errors) == before {
		return
	}

	// Class signatures are registered before fields and properties. Restore
	// ReadType order within each run of deprecations, never crossing another
	// diagnostic or changing a deferred body's insertion point.
	a.memberTypeWarnings = append(a.memberTypeWarnings, memberTypeWarning{pos, before})
	warnings := a.memberTypeWarnings
	for i := len(warnings) - 1; i > 0; i-- {
		left, right := &warnings[i-1], &warnings[i]
		if left.index+1 != right.index || !sourcePositionBefore(right.pos, left.pos) {
			break
		}
		a.errors[left.index], a.errors[right.index] = a.errors[right.index], a.errors[left.index]
		left.pos, right.pos = right.pos, left.pos
	}
}

// resolveType resolves a type name to a Type
// Handles basic types, class types, enum types, inline function pointer types, and inline array types
// DWScript is case-insensitive, so type names are normalized to lowercase for lookups
func (a *Analyzer) resolveType(typeName string) (types.Type, error) {
	// Handle "const" pseudo-type (used in "array of const")
	// "const" is a special DWScript keyword that means "any type" (Variant)
	if ident.Normalize(typeName) == "const" {
		return types.VARIANT, nil
	}

	// Check for inline function pointer types first
	// These are synthetic TypeAnnotations created by the parser with full signatures
	// Examples: "function(x: Integer): Integer", "procedure(msg: String)", "function(): Boolean of object"
	if strings.HasPrefix(typeName, "function(") || strings.HasPrefix(typeName, "procedure(") {
		return a.resolveInlineFunctionPointerType(typeName)
	}

	// Check for nested class types in the current class context
	if a.currentNestedTypes != nil {
		if qualified, ok := a.currentNestedTypes[ident.Normalize(typeName)]; ok {
			typeName = qualified
		}
	}
	if a.currentNestedTypes == nil && a.currentClass != nil {
		if aliases, ok := a.nestedTypeAliases[ident.Normalize(a.currentClass.Name)]; ok {
			if qualified, ok := aliases[ident.Normalize(typeName)]; ok {
				typeName = qualified
			}
		}
	}

	// Check for inline array types
	// These are synthetic TypeAnnotations created by the parser with full signatures
	// Examples: "array of Integer", "array[1..10] of String", "array of array of Integer"
	if strings.HasPrefix(typeName, "array of ") || strings.HasPrefix(typeName, "array[") {
		return a.resolveInlineArrayType(typeName)
	}

	// Check for inline set types: "set of TEnum", "set of Integer", etc.
	lowerName := ident.Normalize(typeName)
	if strings.HasPrefix(lowerName, "set of ") {
		elemName := strings.TrimSpace(typeName[len("set of "):])
		if elemName == "" {
			return nil, fmt.Errorf("unknown type: %s", typeName)
		}
		elementType, err := a.resolveType(elemName)
		if err != nil {
			return nil, fmt.Errorf("unknown element type '%s' in set type", elemName)
		}
		if !types.IsOrdinalType(elementType) {
			return nil, fmt.Errorf("set element type must be ordinal, got %s", elementType.String())
		}

		// Cache inline set types by their normalized signature
		if cached := a.getSetType(lowerName); cached != nil {
			return cached, nil
		}

		setType := types.NewSetType(elementType)
		a.registerType(lowerName, setType)
		return setType, nil
	}

	// Check for metaclass types: "class of TMyClass"
	if strings.HasPrefix(lowerName, "class of ") {
		className := strings.TrimSpace(typeName[len("class of "):])
		if className == "" {
			return nil, fmt.Errorf("unknown type: %s", typeName)
		}
		classType, err := a.resolveType(className)
		if err != nil {
			return nil, fmt.Errorf("unknown class type '%s' in metaclass declaration: %w", className, err)
		}
		concreteClassType, ok := classType.(*types.ClassType)
		if !ok {
			return nil, fmt.Errorf("'%s' is not a class type, cannot create metaclass 'class of %s'", className, className)
		}
		return types.NewClassOfType(concreteClassType), nil
	}

	// Normalize type name for case-insensitive lookup
	normalizedName := ident.Normalize(typeName)

	if dot := strings.Index(typeName, "."); dot > 0 {
		unitPrefix := ident.Normalize(typeName[:dot])
		if unitPrefix == "system" || unitPrefix == "internal" {
			return a.resolveType(typeName[dot+1:])
		}
	}

	// Try basic types first (TypeFromString handles case-insensitivity)
	basicType, err := types.TypeFromString(typeName)
	if err == nil {
		return basicType, nil
	}

	// Try user-defined types (classes, interfaces, enums, records, sets, arrays, aliases)
	if userType, found := a.lookupType(typeName); found {
		return userType, nil
	}

	// Try subrange types
	if subrangeType, found := a.subranges[normalizedName]; found {
		return subrangeType, nil
	}

	if sym, found := a.symbols.Resolve(typeName); found && sym != nil {
		return nil, notATypeError(sym.Name)
	}
	if a.isBuiltinFunction(typeName) {
		return nil, notATypeError(typeName)
	}

	return nil, fmt.Errorf("unknown type: %s", typeName)
}

// resolveInlineFunctionPointerType parses an inline function pointer type signature.
//
// Examples:
//   - "function(x: Integer): Integer" -> FunctionPointerType with 1 param, Integer return
//   - "procedure(msg: String)" -> FunctionPointerType with 1 param, nil return
//   - "function(): Boolean" -> FunctionPointerType with 0 params, Boolean return
//   - "procedure(Sender: TObject) of object" -> MethodPointerType
//
// The signature format is created by the parser in parseTypeExpression():
//   - FunctionPointerTypeNode.String() returns the full signature
//
// This function extracts parameter types and return type by parsing the string representation.
func (a *Analyzer) resolveInlineFunctionPointerType(signature string) (types.Type, error) {
	// Check if this is a method pointer ("of object")
	ofObject := strings.HasSuffix(signature, " of object")
	if ofObject {
		signature = strings.TrimSuffix(signature, " of object")
		signature = strings.TrimSpace(signature)
	}

	// Determine if it's a function or procedure
	isFunction := strings.HasPrefix(signature, "function(")

	// Extract the part between ( and )
	openParen := strings.Index(signature, "(")
	closeParen := strings.LastIndex(signature, ")")
	if openParen == -1 || closeParen == -1 || closeParen < openParen {
		return nil, fmt.Errorf("invalid function pointer signature: %s", signature)
	}

	// Extract parameters string
	paramsStr := signature[openParen+1 : closeParen]

	// Parse parameters
	pointer, err := a.parseInlineParameters(paramsStr)
	if err != nil {
		return nil, fmt.Errorf("error parsing parameters in '%s': %w", signature, err)
	}

	// Extract return type (if function)
	var returnType types.Type
	if isFunction {
		// Look for ": ReturnType" after the closing )
		remainder := strings.TrimSpace(signature[closeParen+1:])
		if strings.HasPrefix(remainder, ":") {
			returnTypeName := strings.TrimSpace(remainder[1:])
			if returnTypeName != "" {
				returnType, err = a.resolveType(returnTypeName)
				if err != nil {
					return nil, fmt.Errorf("unknown return type '%s' in function pointer", returnTypeName)
				}
			}
		}
	}

	// Create function pointer type
	pointer.ReturnType = returnType
	if ofObject {
		return &types.MethodPointerType{FunctionPointerType: *pointer, OfObject: true}, nil
	}
	return pointer, nil
}

// parseInlineParameters parses the parameter list from an inline function pointer signature.
//
// Format: "param1: Type1; param2, param3: Type2; ..."
// Returns an unnamed signature with parameter types and passing modifiers in order.
func (a *Analyzer) parseInlineParameters(paramsStr string) (*types.FunctionPointerType, error) {
	paramsStr = strings.TrimSpace(paramsStr)
	if paramsStr == "" {
		return types.NewProcedurePointerType(nil), nil
	}

	// Detect format by checking for colon
	// Full syntax: "name: Type" or "name1, name2: Type"
	// Shorthand syntax: "Type" or "Type1, Type2" or "Type1; Type2"
	hasColon := strings.Contains(paramsStr, ":")

	if !hasColon {
		// Shorthand format: just types, no names
		return a.parseShorthandParameters(paramsStr)
	}

	// Full format with names (existing logic)
	pointer := types.NewProcedurePointerType(nil)

	// Split by semicolon to get parameter groups
	// Each group is "name1, name2, ...: TypeName"
	groups := strings.Split(paramsStr, ";")

	for _, group := range groups {
		group = strings.TrimSpace(group)
		if group == "" {
			continue
		}

		// Split by colon to separate names from type
		parts := strings.Split(group, ":")
		if len(parts) != 2 {
			return nil, fmt.Errorf("invalid parameter group: %s", group)
		}

		// Get the type name
		typeName := strings.TrimSpace(parts[1])

		// Resolve the type
		paramType, err := a.resolveType(typeName)
		if err != nil {
			return nil, fmt.Errorf("unknown parameter type '%s'", typeName)
		}

		// Count how many parameters have this type (by counting commas + 1)
		namesStr := strings.TrimSpace(parts[0])
		isConst := ident.HasPrefix(namesStr, "const ")
		byRef := ident.HasPrefix(namesStr, "var ")
		isLazy := ident.HasPrefix(namesStr, "lazy ")
		// Remove modifiers (const, var, lazy) from count
		namesStr = strings.TrimPrefix(namesStr, "const ")
		namesStr = strings.TrimPrefix(namesStr, "var ")
		namesStr = strings.TrimPrefix(namesStr, "lazy ")
		namesStr = strings.TrimSpace(namesStr)

		paramCount := strings.Count(namesStr, ",") + 1

		// Add the type for each parameter name
		for i := 0; i < paramCount; i++ {
			pointer.Parameters = append(pointer.Parameters, paramType)
			pointer.ConstParams = append(pointer.ConstParams, isConst)
			pointer.VarParams = append(pointer.VarParams, byRef)
			pointer.LazyParams = append(pointer.LazyParams, isLazy)
		}
	}

	return pointer, nil
}

// parseShorthandParameters parses shorthand parameter syntax (types only, no names).
// Format: "Type1, Type2, ..." or "Type1; Type2; ..."
// Both comma and semicolon are treated as separators.
func (a *Analyzer) parseShorthandParameters(paramsStr string) (*types.FunctionPointerType, error) {
	pointer := types.NewProcedurePointerType(nil)

	// Split by both comma and semicolon
	// Replace semicolons with commas for uniform splitting
	paramsStr = strings.ReplaceAll(paramsStr, ";", ",")

	typeNames := strings.Split(paramsStr, ",")

	for _, typeName := range typeNames {
		typeName = strings.TrimSpace(typeName)
		if typeName == "" {
			continue
		}

		isConst := ident.HasPrefix(typeName, "const ")
		byRef := ident.HasPrefix(typeName, "var ")
		isLazy := ident.HasPrefix(typeName, "lazy ")
		// Remove modifiers if present
		typeName = strings.TrimPrefix(typeName, "const ")
		typeName = strings.TrimPrefix(typeName, "var ")
		typeName = strings.TrimPrefix(typeName, "lazy ")
		typeName = strings.TrimSpace(typeName)

		// Resolve the type
		paramType, err := a.resolveType(typeName)
		if err != nil {
			return nil, fmt.Errorf("unknown parameter type '%s'", typeName)
		}

		pointer.Parameters = append(pointer.Parameters, paramType)
		pointer.ConstParams = append(pointer.ConstParams, isConst)
		pointer.VarParams = append(pointer.VarParams, byRef)
		pointer.LazyParams = append(pointer.LazyParams, isLazy)
	}

	return pointer, nil
}

// resolveInlineArrayType parses an inline array type signature.
//
// Examples:
//   - "array of Integer" -> DynamicArrayType of Integer
//   - "array[1..10] of String" -> StaticArrayType with bounds 1..10
//   - "array of array of Integer" -> Nested dynamic arrays
//   - "array[1..5] of array[1..10] of Integer" -> Nested static arrays
//
// The signature format is created by the parser in ArrayTypeNode.String():
//   - Dynamic: "array of ElementType"
//   - Static: "array[low..high] of ElementType"
func (a *Analyzer) resolveInlineArrayType(signature string) (types.Type, error) {
	var lowBound, highBound *int
	var ordinalLow, ordinalHigh int
	var hasOrdinalBounds bool
	var ofPart string

	// Check if this is a static array with bounds
	if strings.HasPrefix(signature, "array[") {
		// Extract bounds: array[low..high] of Type
		endBracket := strings.Index(signature, "]")
		if endBracket == -1 {
			return nil, fmt.Errorf("invalid array type signature: %s", signature)
		}

		boundsStr := signature[6:endBracket] // Skip "array["
		parts := strings.Split(boundsStr, "..")
		if len(parts) == 2 {
			// Numeric bounds: array[low..high]
			low := 0
			if _, err := fmt.Sscanf(parts[0], "%d", &low); err != nil {
				return nil, fmt.Errorf("invalid low bound in signature: %s", signature)
			}
			lowBound = &low

			high := 0
			if _, err := fmt.Sscanf(parts[1], "%d", &high); err != nil {
				return nil, fmt.Errorf("invalid high bound in signature: %s", signature)
			}
			highBound = &high
		} else {
			// Ordinal index type: array[TEnum] or array[Boolean]
			indexTypeName := strings.TrimSpace(boundsStr)
			indexType, err := a.resolveType(indexTypeName)
			if err != nil {
				return nil, fmt.Errorf("unknown array index type '%s': %w", indexTypeName, err)
			}

			low, high, ok := types.OrdinalBounds(indexType)
			if !ok {
				return nil, fmt.Errorf("array index type '%s' must be a bounded ordinal type", indexTypeName)
			}

			ordinalLow, ordinalHigh = low, high
			hasOrdinalBounds = true
		}

		// Extract the part after ']' which should be " of ElementType"
		ofPart = signature[endBracket+1:]
	} else if strings.HasPrefix(signature, "array of ") {
		// Dynamic array: "array of ElementType"
		// Skip "array" to get " of ElementType"
		ofPart = signature[5:] // Skip "array"
	} else {
		return nil, fmt.Errorf("invalid array type signature: %s", signature)
	}

	// Now ofPart should be " of ElementType"
	if !strings.HasPrefix(ofPart, " of ") {
		return nil, fmt.Errorf("expected ' of ' in array type signature: %s", signature)
	}

	// Extract element type name
	elementTypeName := strings.TrimSpace(ofPart[4:]) // Skip " of "

	// Preserve the special "array of const" type as a dedicated singleton.
	// This keeps open-array parameter semantics distinct from a plain
	// "array of Variant" variable declaration.
	if lowBound == nil && highBound == nil && !hasOrdinalBounds &&
		ident.Normalize(elementTypeName) == "const" {
		return types.ARRAY_OF_CONST, nil
	}

	// Recursively resolve element type (handles nested arrays)
	elementType, err := a.resolveType(elementTypeName)
	if err != nil {
		return nil, fmt.Errorf("unknown element type '%s' in array type", elementTypeName)
	}

	// Create array type
	if lowBound != nil && highBound != nil {
		return types.NewStaticArrayType(elementType, *lowBound, *highBound), nil
	}
	if hasOrdinalBounds {
		return types.NewStaticArrayType(elementType, ordinalLow, ordinalHigh), nil
	}
	return types.NewDynamicArrayType(elementType), nil
}

// resolveArrayTypeNode resolves an ArrayTypeNode directly from the AST
// (avoids string conversion issues with parentheses and negative bounds).
func (a *Analyzer) resolveArrayTypeNode(arrayNode *ast.ArrayTypeNode) (types.Type, error) {
	if arrayNode == nil {
		return nil, fmt.Errorf("nil array type node")
	}

	// Bounds precede the element type in source. Keep their diagnostics even
	// when parser recovery left the element type invalid.
	var lowBound, highBound int
	var indexType types.Type
	var associative bool
	if arrayNode.IsEnumIndexed() {
		name := getTypeExpressionName(arrayNode.IndexType)
		var err error
		indexType, err = a.resolveType(name)
		if err != nil {
			// In a dimension list a value starts a range, even if a later
			// dimension is missing. Its separator is needed before continuing.
			if arrayNode.IndexDelimiter.IsValid() {
				if _, value := a.symbols.Resolve(name); value {
					a.addPunctuationStop(arrayNode.IndexDelimiter, `".." expected`)
				}
			}
			return nil, fmt.Errorf("unknown array index type '%s': %w", name, err)
		}
		a.addCaseMismatchHint(name, indexType.String(), arrayNode.IndexType.Pos())

		// A bare, unbounded index type is an associative key only when
		// it occupies the entire bracket pair.
		var bounded bool
		lowBound, highBound, bounded = types.OrdinalBounds(indexType)
		associative = !bounded
		if associative && arrayNode.IndexDelimiter.IsValid() {
			a.addStructuredError(NewArrayBoundsError(arrayNode.IndexDelimiter, "Bound isn't of an ordinal type"))
			return nil, nil
		}
	} else if arrayNode.IsStatic() {
		var ok bool
		lowBound, highBound, indexType, ok = a.resolveOrdinalArrayBounds(arrayNode)
		if !ok {
			return nil, nil
		}
	}

	// Preserve structural element types, including anonymous records and nested
	// arrays, instead of resolving their display names as declared identifiers.
	elementType, err := a.resolveTypeExpression(arrayNode.ElementType)
	if err != nil {
		return nil, fmt.Errorf("unknown element type '%s': %w", getTypeExpressionName(arrayNode.ElementType), err)
	}
	if elementType == nil {
		return nil, nil
	}

	// Check if dynamic or static array
	if arrayNode.IsDynamic() {
		if ident.Normalize(getTypeExpressionName(arrayNode.ElementType)) == "const" {
			return types.ARRAY_OF_CONST, nil
		}
		return types.NewDynamicArrayType(elementType), nil
	}

	if associative {
		return types.NewAssociativeArrayType(indexType, elementType), nil
	}
	if indexType != nil && indexType.TypeKind() != "INTEGER" {
		return types.NewStaticArrayTypeWithIndexType(elementType, indexType, lowBound, highBound), nil
	}
	return types.NewStaticArrayType(elementType, lowBound, highBound), nil
}

func (a *Analyzer) resolveOrdinalArrayBounds(node *ast.ArrayTypeNode) (int, int, types.Type, bool) {
	lowExpr, highExpr := node.LowBound, node.HighBound
	separator := node.HighBoundSeparator
	separatorEnd := previousColumn(highExpr.Pos())
	if separator.Line != 0 {
		separatorEnd = separator
		separatorEnd.Column++
		separatorEnd.Offset++
	}
	if a.rejectPrimitiveArrayBoundType(lowExpr, separatorEnd) {
		return 0, 0, nil, false
	}
	lowValue, lowType, ok := a.resolveOrdinalArrayBound(lowExpr, node.LowBoundDelimiter)
	if !ok {
		return 0, 0, nil, false
	}

	highValue, highType, ok := a.resolveOrdinalArrayBound(highExpr, separatorEnd)
	if !ok {
		return 0, 0, nil, false
	}

	if lowType == nil || highType == nil {
		return 0, 0, nil, false
	}

	if !lowType.Equals(highType) {
		a.addStructuredError(NewArrayBoundsError(separatorEnd, "Array bounds are of different types"))
		return 0, 0, nil, false
	}

	if lowValue > highValue {
		a.addStructuredError(NewArrayBoundsError(separatorEnd, "Lower bound is greater than upper bound"))
		return 0, 0, nil, false
	}

	return lowValue, highValue, lowType, true
}

// rejectPrimitiveArrayBoundType handles unbounded primitive type names used
// where a lower bound value is required. DWScript reports the range separator
// where it expected a closing bracket; class expressions use normal analysis.
func (a *Analyzer) rejectPrimitiveArrayBoundType(lowExpr ast.Expression, pos token.Position) bool {
	name, ok := lowExpr.(*ast.Identifier)
	if !ok {
		return false
	}
	if _, value := a.symbols.Resolve(name.Value); value {
		return false
	}
	typ, err := a.resolveType(name.Value)
	if err != nil || typ == nil {
		return false
	}
	if typ.TypeKind() != "STRING" && typ.TypeKind() != "FLOAT" {
		return false
	}
	a.addStructuredError(NewArrayBoundsError(pos, "Bound isn't of an ordinal type"))
	a.addStructuredError(NewArrayBoundsError(pos, `"]" expected`))
	return true
}

func (a *Analyzer) resolveOrdinalArrayBound(expr ast.Expression, pos token.Position) (int, types.Type, bool) {
	if expr == nil {
		return 0, nil, false
	}
	if _, invalid := expr.(*ast.InvalidExpression); invalid {
		return 0, nil, false
	}

	if !pos.IsValid() {
		pos = previousColumn(expr.Pos())
	}
	boundType := a.analyzeExpression(expr)
	if pointer, ok := types.GetUnderlyingType(boundType).(*types.FunctionPointerType); ok && (pointer.IsProcedure() || pointer.ReturnType.TypeKind() == "VOID") {
		a.addStructuredError(NewTypeExpectedError(expr.Pos(), "Function"))
		a.addStructuredError(NewArrayBoundsError(pos, "Bound isn't of an ordinal type"))
		return 0, nil, false
	}
	if boundType == nil || !types.IsOrdinalType(boundType) || types.GetUnderlyingType(boundType).TypeKind() == "STRING" {
		a.addStructuredError(NewArrayBoundsError(pos, "Bound isn't of an ordinal type"))
		return 0, nil, false
	}

	value, err := a.evaluateConstant(expr)
	if err != nil {
		a.addStructuredError(NewArrayBoundsError(pos, "Bound isn't a constant expression"))
		return 0, nil, false
	}
	switch v := value.(type) {
	case int:
		return v, boundType, true
	case bool:
		if v {
			return 1, boundType, true
		}
		return 0, boundType, true
	}

	a.addStructuredError(NewArrayBoundsError(pos, "Bound isn't a constant expression"))
	return 0, nil, false
}

// resolveSetTypeNode resolves a SetTypeNode directly from the AST.
// Validates that the element type is ordinal (enum, subrange, integer/char/boolean).
func (a *Analyzer) resolveSetTypeNode(setNode *ast.SetTypeNode) (types.Type, error) {
	if setNode == nil {
		return nil, fmt.Errorf("nil set type node")
	}

	elementType, err := a.resolveTypeExpression(setNode.ElementType)
	if err != nil {
		return nil, fmt.Errorf("unknown set element type '%s': %w",
			getTypeExpressionName(setNode.ElementType), err)
	}

	if !types.IsOrdinalType(elementType) {
		return nil, fmt.Errorf("set element type must be ordinal, got %s", elementType.String())
	}

	setType := types.NewSetType(elementType)

	// Cache inline set types by their string representation for consistent reuse
	normalizedName := ident.Normalize(setNode.String())
	if !a.hasType(normalizedName) {
		a.registerType(normalizedName, setType)
	}

	return setType, nil
}

// resolveOperatorType resolves type annotations used in operator declarations.
func (a *Analyzer) resolveOperatorType(typeName string) (types.Type, error) {
	name := normalizeOperatorOperandTypeName(typeName)
	if name == "" {
		return types.VOID, nil
	}

	if t, err := a.resolveType(name); err == nil {
		return t, nil
	}

	lower := ident.Normalize(name)
	if strings.HasPrefix(lower, "array of ") {
		elemName := strings.TrimSpace(name[len("array of "):])
		elemType, err := a.resolveOperatorType(elemName)
		if err != nil {
			return nil, err
		}
		return types.NewDynamicArrayType(elemType), nil
	}

	return nil, fmt.Errorf("unknown type: %s", name)
}

// normalizeOperatorOperandTypeName sanitizes operator operand type strings so they can be
// resolved by the regular type resolver. Class operator declarations often include parameter
// names and modifiers (e.g. "const items: array of const"), so we strip those decorations and
// collapse whitespace before attempting to resolve the type name.
func normalizeOperatorOperandTypeName(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	if idx := strings.Index(trimmed, ":"); idx != -1 {
		trimmed = trimmed[idx+1:]
	}

	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return ""
	}

	// Collapse repeated whitespace to simplify further checks.
	trimmed = strings.Join(strings.Fields(trimmed), " ")

	lower := ident.Normalize(trimmed)
	modifiers := []string{
		"constref ",
		"const ",
		"var ",
		"out ",
		"reference ",
		"lazy ",
	}

	for _, mod := range modifiers {
		if strings.HasPrefix(lower, mod) && len(trimmed) > len(mod) {
			trimmed = strings.TrimSpace(trimmed[len(mod):])
			lower = ident.Normalize(trimmed)
		}
	}

	return trimmed
}

// ============================================================================
// Type Hierarchy Helpers
// ============================================================================

// hasCircularInheritance checks if a class has circular inheritance
func (a *Analyzer) hasCircularInheritance(class *types.ClassType) bool {
	seen := make(map[string]bool)
	current := class

	for current != nil {
		if seen[current.Name] {
			return true
		}
		seen[current.Name] = true
		current = current.Parent
	}

	return false
}

// isDescendantOf checks if a class is a descendant of another class
func (a *Analyzer) isDescendantOf(class, ancestor *types.ClassType) bool {
	if class == nil || ancestor == nil {
		return false
	}

	// Walk up the inheritance chain
	current := class.Parent
	for current != nil {
		if current.Name == ancestor.Name {
			return true
		}
		current = current.Parent
	}

	return false
}

// ============================================================================
// Method Resolution Helpers
// ============================================================================

// findMatchingOverloadInParent finds a method overload in the parent class hierarchy
// that matches the given signature
func (a *Analyzer) findMatchingOverloadInParent(methodName string, signature *types.FunctionType, parent *types.ClassType) *types.MethodInfo {
	if parent == nil {
		return nil
	}

	// Check overloads in parent
	overloads := parent.GetMethodOverloads(methodName)
	for _, overload := range overloads {
		if a.methodSignaturesMatch(signature, overload.Signature) {
			return overload
		}
	}

	// Recursively search in grandparent
	return a.findMatchingOverloadInParent(methodName, signature, parent.Parent)
}

// hasMethodWithName checks if a method with the given name exists in parent hierarchy
// Returns true if ANY overload exists, regardless of signature
func (a *Analyzer) hasMethodWithName(methodName string, parent *types.ClassType) bool {
	if parent == nil {
		return false
	}

	// Check if any overloads exist
	if len(parent.GetMethodOverloads(methodName)) > 0 {
		return true
	}

	// Recursively check grandparent
	return a.hasMethodWithName(methodName, parent.Parent)
}

// findMatchingConstructorInParent finds a constructor overload in the parent class hierarchy
// that matches the given signature
// Note: For constructors, we only compare parameters, not return types, because derived class
// constructors return the derived class type while parent constructors return the parent type
func (a *Analyzer) findMatchingConstructorInParent(constructorName string, signature *types.FunctionType, parent *types.ClassType) *types.MethodInfo {
	if parent == nil {
		return nil
	}

	// Check constructor overloads in parent. Compiler-synthesized implicit
	// constructors are skipped: an override must match a real declaration
	// (e.g. a grandparent's virtual parameterless constructor).
	overloads := parent.GetConstructorOverloads(constructorName)
	for _, overload := range overloads {
		if overload.IsSynthesized {
			continue
		}
		// For constructors, only compare parameters (not return type)
		if a.parametersMatch(signature, overload.Signature) {
			return overload
		}
	}

	// Recursively search in grandparent
	return a.findMatchingConstructorInParent(constructorName, signature, parent.Parent)
}

// hasConstructorWithName checks if a constructor with the given name exists in parent hierarchy
// Returns true if ANY overload exists, regardless of signature
func (a *Analyzer) hasConstructorWithName(constructorName string, parent *types.ClassType) bool {
	if parent == nil {
		return false
	}

	// Check if any constructor overloads exist
	if len(parent.GetConstructorOverloads(constructorName)) > 0 {
		return true
	}

	// Recursively check grandparent
	return a.hasConstructorWithName(constructorName, parent.Parent)
}

// isClassMethodInHierarchy reports whether the named method resolves to a class
// method anywhere in the class's inheritance chain. It is used to validate access
// through a metaclass value, where inherited class methods are not present in the
// derived class's own ClassMethodFlags map.
func (a *Analyzer) isClassMethodInHierarchy(classType *types.ClassType, methodName string) bool {
	overloads := a.getMethodOverloadsInHierarchy(methodName, classType)
	for _, overload := range overloads {
		if overload != nil && overload.IsClassMethod {
			return true
		}
	}
	return false
}

// getMethodOverloadsInHierarchy collects visible method and constructor
// candidates from the receiver outward. A plain method ends the overload
// chain after contributing its own signature. An override can implicitly
// continue an inherited overload set.
func (a *Analyzer) getMethodOverloadsInHierarchy(methodName string, classType *types.ClassType) []*types.MethodInfo {
	if classType == nil {
		return nil
	}

	var result []*types.MethodInfo

	// Check if this is a constructor call (case-insensitive), stored separately in ConstructorOverloads
	var constructorOverloads []*types.MethodInfo
	for ctorName, overloads := range classType.ConstructorOverloads {
		if ident.Equal(ctorName, methodName) {
			constructorOverloads = append(constructorOverloads, overloads...)
		}
	}
	if len(constructorOverloads) > 0 {
		result = append(result, constructorOverloads...)

		// Add implicit parameterless constructor if not already present
		// (DWScript allows calling constructors with no arguments)
		hasParameterlessConstructor := false
		for _, ctor := range constructorOverloads {
			if len(ctor.Signature.Parameters) == 0 {
				hasParameterlessConstructor = true
				break
			}
		}
		if !hasParameterlessConstructor {
			// Add implicit parameterless constructor that returns the class type
			implicitConstructor := &types.MethodInfo{
				Signature:     types.NewFunctionType([]types.Type{}, classType),
				IsConstructor: true,
				IsSynthesized: true,
			}
			result = append(result, implicitConstructor)
		}
		// A constructor name can also be shared by overloaded class methods
		// (e.g. "constructor Create(i: Integer); overload;" next to
		// "class procedure Create(b: Boolean); overload;"), so fall through and
		// merge regular method overloads into the candidate set.
	}

	// Collect overloads from current class (regular methods)
	overloads := classType.GetMethodOverloads(methodName)
	result = append(result, overloads...)

	hideParentMethods := len(overloads) == 1 && !overloads[0].HasOverloadDirective && !overloads[0].IsOverride

	// Constructors participate in the hiding check too: inherited constructor
	// copies already live in the child's ConstructorOverloads, so the parent's
	// originals must not be duplicated (they differ only in return type).
	// A subclass constructor declared WITHOUT the overload directive hides the
	// parent's entire same-named constructor set (Delphi/DWScript hiding rule).
	hideParentConstructors := false
	if len(constructorOverloads) > 0 {
		hideParentConstructors = true
		for _, ctor := range constructorOverloads {
			if ctor.HasOverloadDirective {
				hideParentConstructors = false
				break
			}
		}
	}

	if classType.Parent != nil {
		parentOverloads := a.getMethodOverloadsInHierarchy(methodName, classType.Parent)
		for _, parentOverload := range parentOverloads {
			if (hideParentConstructors && parentOverload.IsConstructor) || (hideParentMethods && !parentOverload.IsConstructor) {
				continue
			}
			hidden := false
			for _, currentOverload := range result {
				if a.parametersMatch(currentOverload.Signature, parentOverload.Signature) {
					hidden = true
					break
				}
			}
			if !hidden {
				result = append(result, parentOverload)
			}
		}
	}

	return result
}

// methodSignaturesMatch compares two function signatures
func (a *Analyzer) methodSignaturesMatch(sig1, sig2 *types.FunctionType) bool {
	// Check parameter count
	if len(sig1.Parameters) != len(sig2.Parameters) {
		return false
	}

	// Check parameter types
	for i := range sig1.Parameters {
		if !sig1.Parameters[i].Equals(sig2.Parameters[i]) {
			return false
		}
	}

	// Check return type
	if !sig1.ReturnType.Equals(sig2.ReturnType) {
		return false
	}

	return true
}

// parametersMatch checks if two function signatures have the same parameters (ignoring return type).
// Used to detect ambiguous overloads where parameters match but return types differ.
func (a *Analyzer) parametersMatch(sig1, sig2 *types.FunctionType) bool {
	// Check parameter count
	if len(sig1.Parameters) != len(sig2.Parameters) {
		return false
	}

	// Check parameter types
	for i := range sig1.Parameters {
		if !sig1.Parameters[i].Equals(sig2.Parameters[i]) {
			return false
		}
	}

	return true
}

// ============================================================================
// Abstract Method Helpers
// ============================================================================

// getUnimplementedAbstractMethods returns a list of abstract methods from the inheritance chain
// that are not implemented in the given class or its ancestors.
func (a *Analyzer) getUnimplementedAbstractMethods(classType *types.ClassType) []string {
	unimplemented := []string{}

	if classType == nil {
		return unimplemented
	}

	// Collect abstract methods from this class and its parent chain.
	abstractMethods := a.collectAbstractMethods(classType)

	// Check which ones are not implemented in this class
	for methodName := range abstractMethods {
		lowerMethodName := ident.Normalize(methodName)
		methodOwner := a.getMethodOwner(classType, lowerMethodName)
		hasOwnMethod := methodOwner != nil && methodOwner == classType

		if !hasOwnMethod {
			// Method not defined in this class at all - inherited but not implemented
			unimplemented = append(unimplemented, methodName)
		} else {
			// Method is defined in this class
			if isReintroduce, exists := classType.ReintroduceMethods[lowerMethodName]; exists && isReintroduce {
				// Reintroduced method doesn't implement the parent abstract method
				unimplemented = append(unimplemented, methodName)
			} else if isAbstract, exists := classType.AbstractMethods[lowerMethodName]; exists && isAbstract {
				// Still abstract in this class - not implemented
				unimplemented = append(unimplemented, methodName)
			}
		}
	}

	// Constructors have separate overload sets. A concrete override only
	// satisfies the abstract constructor with the same parameter list.
	for owner := classType; owner != nil; owner = owner.Parent {
		for name, constructors := range owner.ConstructorOverloads {
			for _, ctor := range constructors {
				if ctor.IsAbstract && !a.hasConstructorOverride(classType, owner, name, ctor.Signature) {
					unimplemented = append(unimplemented, name)
					break
				}
			}
		}
	}
	return unimplemented
}

func (a *Analyzer) hasConstructorOverride(class, owner *types.ClassType, name string, signature *types.FunctionType) bool {
	for ; class != owner; class = class.Parent {
		for _, ctor := range class.GetConstructorOverloads(name) {
			if ctor.IsOverride && a.parametersMatch(signature, ctor.Signature) {
				return !ctor.IsAbstract
			}
		}
	}
	return false
}

// collectAbstractMethods recursively collects abstract methods that remain unimplemented
// at the given point in the inheritance chain.
func (a *Analyzer) collectAbstractMethods(classType *types.ClassType) map[string]bool {
	abstractMethods := make(map[string]bool)

	if classType == nil {
		return abstractMethods
	}

	for methodName := range a.collectAbstractMethods(classType.Parent) {
		abstractMethods[methodName] = true
	}

	for methodName := range classType.MethodOverloads {
		if isReintroduce, exists := classType.ReintroduceMethods[methodName]; exists && isReintroduce {
			continue
		}
		if isAbstract, exists := classType.AbstractMethods[methodName]; exists && isAbstract {
			abstractMethods[methodName] = true
			continue
		}
		delete(abstractMethods, methodName)
	}

	return abstractMethods
}

// ============================================================================
// Scope Helpers
// ============================================================================

// addParentFieldsToScope recursively adds parent class fields to current scope
func (a *Analyzer) addParentFieldsToScope(parent *types.ClassType) {
	if parent == nil {
		return
	}

	// Add parent's fields
	for fieldName, fieldType := range parent.Fields {
		// Don't override if already defined (shadowing)
		if !a.symbols.IsDeclaredInCurrentScope(fieldName) {
			// FieldVisibility uses normalized keys, but Fields uses original case
			normalizedFieldName := ident.Normalize(fieldName)
			visibility, ok := parent.FieldVisibility[normalizedFieldName]
			if ok && visibility == int(ast.VisibilityPrivate) {
				continue
			}
			a.symbols.DefineClassField(fieldName, fieldType, parent)
		}
	}

	// Recursively add grandparent fields
	if parent.Parent != nil {
		a.addParentFieldsToScope(parent.Parent)
	}
}

// addParentClassVarsToScope recursively adds parent class variables to current scope
func (a *Analyzer) addParentClassVarsToScope(parent *types.ClassType) {
	if parent == nil {
		return
	}

	// Add parent's class variables
	for classVarName, classVarType := range parent.ClassVars {
		// Don't override if already defined (shadowing)
		if !a.symbols.IsDeclaredInCurrentScope(classVarName) {
			// Use zero position for synthesized parent class variable bindings,
			// and the declared casing so uses don't trip the case-mismatch hint.
			a.symbols.Define(parent.DeclaredClassVarName(classVarName), classVarType, token.Position{})
		}
	}

	// Recursively add grandparent class variables
	if parent.Parent != nil {
		a.addParentClassVarsToScope(parent.Parent)
	}
}

// ============================================================================
// Field/Method Owner Lookups
// ============================================================================

// getFieldOwner returns the class that declares a field, walking up the inheritance chain
func (a *Analyzer) getFieldOwner(class *types.ClassType, fieldName string) *types.ClassType {
	if class == nil {
		return nil
	}

	// Check if this class declares the field (case-insensitive)
	// Fields map uses original case keys, so iterate and compare
	for storedName := range class.Fields {
		if ident.Equal(storedName, fieldName) {
			return class
		}
	}

	// Check parent classes
	return a.getFieldOwner(class.Parent, fieldName)
}

// getClassVarOwner returns the class that declares a class variable, walking up the inheritance chain
func (a *Analyzer) getClassVarOwner(class *types.ClassType, classVarName string) *types.ClassType {
	if class == nil {
		return nil
	}

	// Check if this class declares the class variable (case-insensitive)
	lowerClassVarName := ident.Normalize(classVarName)
	if _, found := class.ClassVars[lowerClassVarName]; found {
		return class
	}

	// Check parent classes
	return a.getClassVarOwner(class.Parent, classVarName)
}

// getMethodOwner returns the class that declares a method, walking up the inheritance chain
func (a *Analyzer) getMethodOwner(class *types.ClassType, methodName string) *types.ClassType {
	if class == nil {
		return nil
	}

	// Check method overloads (normalized for case-insensitivity)
	methodKey := ident.Normalize(methodName)
	if _, found := class.MethodOverloads[methodKey]; found {
		return class
	}

	// Check parent classes
	return a.getMethodOwner(class.Parent, methodName)
}

// getConstantOwner returns the class that declares a constant, walking up the inheritance chain
func (a *Analyzer) getConstantOwner(class *types.ClassType, constantName string) *types.ClassType {
	if class == nil {
		return nil
	}

	// Check if this class declares the constant. Constants are keyed by their
	// declared spelling, so compare case-insensitively.
	for existingName := range class.Constants {
		if ident.Equal(existingName, constantName) {
			return class
		}
	}

	// Check parent classes
	return a.getConstantOwner(class.Parent, constantName)
}

// findClassConstantWithVisibility searches for a class constant by name (case-insensitive)
// in the given class and its parent hierarchy, checking visibility permissions.
// Returns the constant's type if found and accessible, nil otherwise.
// The caller reports an inaccessible name in the context of the lookup.
func (a *Analyzer) findClassConstantWithVisibility(startClass *types.ClassType, name string) types.Type {
	for class := startClass; class != nil; class = class.Parent {
		for constName, constType := range class.ConstantTypes {
			if !ident.Equal(constName, name) {
				continue
			}
			if visibility, ok := class.ConstantVisibility[constName]; ok && !a.checkVisibility(class, visibility, constName, "constant") {
				return nil
			}
			return constType
		}
	}
	return nil
}

// resolveClassOfTypeNode resolves a ClassOfTypeNode to a ClassOfType.
//
// A metaclass type "class of TMyClass" is a type that holds a reference to
// a class type itself, not an instance (metaclass type resolution).
func (a *Analyzer) resolveClassOfTypeNode(classOfNode *ast.ClassOfTypeNode) (types.Type, error) {
	if classOfNode == nil {
		return nil, fmt.Errorf("nil class of type node")
	}

	// Resolve the underlying class type
	classTypeName := getTypeExpressionName(classOfNode.ClassType)
	classType, err := a.resolveType(classTypeName)
	if err != nil {
		return nil, fmt.Errorf("unknown class type '%s' in metaclass declaration: %w", classTypeName, err)
	}

	// Verify that it's actually a class type. The name may be an alias for one
	// (`type TMyControl = TObject;`), which is still a legal metaclass operand,
	// so resolve through the alias rather than rejecting it.
	concreteClassType, ok := types.GetUnderlyingType(classType).(*types.ClassType)
	if !ok {
		return nil, fmt.Errorf("'%s' is not a class type, cannot create metaclass 'class of %s'", classTypeName, classTypeName)
	}

	// Create and return the metaclass type
	return &types.ClassOfType{
		ClassType: concreteClassType,
	}, nil
}

// analyzeIncompleteInlineRecordMethods preserves reached body diagnostics using
// local declaration metadata. The incomplete type is never returned or registered.
func (a *Analyzer) analyzeIncompleteInlineRecordMethods(node *ast.RecordTypeNode, record *types.RecordType) {
	for _, method := range node.Methods {
		signature := a.incompleteInlineRecordMethodSignature(method)
		if signature == nil {
			continue
		}
		key := ident.Normalize(method.Name.Value)
		info := &types.MethodInfo{Signature: signature, IsClassMethod: method.IsClassMethod, HasOverloadDirective: method.IsOverload, Visibility: int(method.Visibility)}
		if method.IsClassMethod {
			if record.ClassMethods[key] == nil {
				record.ClassMethods[key] = signature
			}
			record.ClassMethodNames[key] = method.Name.Value
			record.ClassMethodOverloads[key] = append(record.ClassMethodOverloads[key], info)
		} else {
			if record.Methods[key] == nil {
				record.Methods[key] = signature
			}
			record.MethodNames[key] = method.Name.Value
			record.MethodOverloads[key] = append(record.MethodOverloads[key], info)
		}
	}
	for _, method := range node.Methods {
		if method.Body != nil {
			a.analyzeRecordMethodBody(method, record)
		}
	}
}

func (a *Analyzer) incompleteInlineRecordMethodSignature(method *ast.FunctionDecl) *types.FunctionType {
	params := make([]types.Type, len(method.Parameters))
	for i, param := range method.Parameters {
		var err error
		params[i], err = a.resolveTypeExpression(param.Type)
		if err != nil || params[i] == nil {
			return nil
		}
	}
	var result types.Type
	if method.ReturnType != nil {
		var err error
		result, err = a.resolveTypeExpression(method.ReturnType)
		if err != nil || result == nil {
			return nil
		}
	}
	signature := types.NewFunctionType(params, result)
	signature.VarParams = make([]bool, len(params))
	signature.ConstParams = make([]bool, len(params))
	signature.StrictParams = make([]bool, len(params))
	signature.DefaultValues = make([]interface{}, len(params))
	for i, param := range method.Parameters {
		signature.VarParams[i] = param.ByRef
		signature.ConstParams[i] = param.IsConst
		signature.StrictParams[i] = isStrictTypeAnnotation(param.Type)
		if param.DefaultValue != nil {
			signature.DefaultValues[i] = param.DefaultValue
		}
	}
	return signature
}
