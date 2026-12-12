package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Record Type Analysis
// ============================================================================

// checkRecordVisibilitySections diagnoses the visibility specifiers written in
// a record body. Records default to public, only support `private`, `public`
// and `published`, and DWScript hints when a section repeats the visibility
// that is already in effect.
func (a *Analyzer) checkRecordVisibilitySections(sections []ast.RecordVisibilitySection) {
	a.checkVisibilitySectionRedundancy(sections, visibilityInEffectInRecord, HintsLevelNormal,
		func(section ast.RecordVisibilitySection) {
			a.addStructuredError(NewGenericError(section.Pos,
				`Records do not supported "protected" visibility specifier`))
		})
}

// analyzeRecordDecl analyzes a record type declaration.
func (a *Analyzer) analyzeRecordDecl(decl *ast.RecordDecl) {
	defer func() {
		if decl != nil && decl.Name != nil {
			a.recordDeclaredType(decl, decl.Name.Value)
		}
	}()

	if decl == nil {
		return
	}

	a.checkRecordVisibilitySections(decl.VisibilitySections)

	recordName := decl.Name.Value

	// ReadTypeDecl checks the written name, which may follow TYPE on a new line.
	if a.hasType(recordName) {
		a.addStructuredError(NewGenericError(decl.Name.Pos(), fmt.Sprintf(`Name "%s" already exists`, recordName)))
		return
	}

	// Create the record type
	recordType := types.NewRecordType(recordName, make(map[string]types.Type))

	// Register the record before resolving fields so recursive field types like
	// `array of TRecord` can resolve to this in-progress type.
	a.registerTypeWithPos(recordName, recordType, decl.Token.Pos)
	a.symbols.DefineReadOnly(recordName, types.NewRecordMetaType(recordType), decl.Token.Pos)
	if symbol, found := a.symbols.Resolve(recordName); found {
		symbol.IsRecordTypeName = true
	}

	// Validate field declarations
	// Track field names to detect duplicates
	fieldNames := make(map[string]string)

	for _, field := range decl.Fields {
		fieldName := field.Name.Value
		// Normalize to lowercase for case-insensitive field access
		lowerFieldName := ident.Normalize(fieldName)

		// Check for duplicate field names (case-insensitive)
		if previous, exists := fieldNames[lowerFieldName]; exists {
			a.addStructuredError(NewGenericError(field.Token.Pos,
				fmt.Sprintf("There is already a field with name %q", previous)))
			continue
		}
		fieldNames[lowerFieldName] = fieldName

		var fieldType types.Type
		var err error

		// Check if type is provided or needs inference
		if field.Type != nil {
			// Explicit type
			typeName := getTypeExpressionName(field.Type)
			fieldType, err = a.resolveTypeExpression(field.Type)
			if err != nil {
				a.addError("unknown type '%s' for field '%s' in record '%s' at %s",
					typeName, fieldName, recordName, field.Token.Pos.String())
				continue
			}

			// Validate field initializer if present
			a.validateFieldInitializer(field, fieldName, fieldType)
		} else if field.InitValue != nil {
			// Type inference from initializer
			initType := a.analyzeExpression(field.InitValue)
			if initType == nil {
				a.addError("cannot infer type for field '%s' in record '%s' at %s",
					fieldName, recordName, field.Token.Pos.String())
				continue
			}
			a.checkInferredFieldType(field, initType)
			fieldType = initType
		} else {
			a.addError("field '%s' in record '%s' must have either a type or initializer at %s",
				fieldName, recordName, field.Token.Pos.String())
			continue
		}

		if a.recordFieldContainsRecordByValue(fieldType, recordType, make(map[*types.RecordType]bool)) {
			pos := field.Token.Pos
			if array, ok := field.Type.(*ast.ArrayTypeNode); ok && array.ElementType != nil {
				// Array element completeness is checked at the type name.
				pos = array.ElementType.Pos()
			} else if field.Type != nil {
				pos = field.Type.End()
			}
			a.addCompilerStop(NewGenericError(pos, fmt.Sprintf(`Record type "%s" is not fully defined`, recordName)))
		}

		recordType.AddField(fieldName, fieldType, field.InitValue != nil)
		recordType.SetFieldVisibility(fieldName, int(field.Visibility))
	}

	// Process constants
	for _, constant := range decl.Constants {
		constName := constant.Name.Value
		lowerConstName := ident.Normalize(constName)

		// Analyze the constant value
		constValueType := a.analyzeExpression(constant.Value)
		if constValueType == nil {
			a.addError("cannot evaluate constant '%s' in record '%s' at %s",
				constName, recordName, constant.Token.Pos.String())
			continue
		}

		// If type is specified, check compatibility
		var constType types.Type
		constTypeName := getTypeExpressionName(constant.Type)
		if constant.Type != nil && constTypeName != "" {
			ct, err := a.resolveType(constTypeName)
			if err != nil {
				a.addError("unknown type '%s' for constant '%s' in record '%s' at %s",
					constTypeName, constName, recordName, constant.Token.Pos.String())
				continue
			}
			constType = ct

			// Check if value type is compatible with declared type
			if !types.IsAssignableFrom(constType, constValueType) {
				a.addError("constant '%s' type mismatch: expected %s, got %s at %s",
					constName, constType.String(), constValueType.String(), constant.Token.Pos.String())
				continue
			}
		} else {
			constType = constValueType
		}

		// Create constant info (value evaluation will be done at runtime)
		constInfo := &types.ConstantInfo{
			Name:         constName,
			Type:         constType,
			Value:        nil, // Will be set by interpreter
			IsClassConst: constant.IsClassConst,
		}

		recordType.Constants[lowerConstName] = constInfo
	}

	// Process class variables
	for _, classVar := range decl.ClassVars {
		varName := classVar.Name.Value
		lowerVarName := ident.Normalize(varName)

		var varType types.Type
		var err error

		// Resolve class variable type
		if classVar.Type != nil {
			typeName := getTypeExpressionName(classVar.Type)
			varType, err = a.resolveTypeExpression(classVar.Type)
			if err != nil {
				a.addError("unknown type '%s' for class variable '%s' in record '%s' at %s",
					typeName, varName, recordName, classVar.Token.Pos.String())
				continue
			}
		} else if classVar.InitValue != nil {
			// Type inference from initializer
			initType := a.analyzeExpression(classVar.InitValue)
			if initType == nil {
				a.addError("cannot infer type for class variable '%s' in record '%s' at %s",
					varName, recordName, classVar.Token.Pos.String())
				continue
			}
			varType = initType
		} else {
			a.addError("class variable '%s' in record '%s' must have either a type or initializer at %s",
				varName, recordName, classVar.Token.Pos.String())
			continue
		}

		// Validate initializer if present
		if classVar.InitValue != nil && classVar.Type != nil {
			initType := a.analyzeExpression(classVar.InitValue)
			if initType != nil && !types.IsAssignableFrom(varType, initType) {
				a.addError("class variable '%s' initializer type mismatch: expected %s, got %s at %s",
					varName, varType.String(), initType.String(), classVar.Token.Pos.String())
			}
		}

		recordType.ClassVars[lowerVarName] = varType
		recordType.ClassVarNames[lowerVarName] = varName
	}

	// Process methods if any
	ambiguousMethods := false
	var inlineMethods []*ast.FunctionDecl
	for _, method := range decl.Methods {
		methodName := method.Name.Value
		lowerMethodName := ident.Normalize(methodName)

		if method.IsStatic && !method.IsClassMethod {
			pos := method.StaticPos
			if pos.Line == 0 {
				pos = method.Token.Pos
			}
			a.addError("Syntax Error: Only non-virtual class methods can be marked as static [line: %d, column: %d]",
				pos.Line, pos.Column)
		}

		// Preserve original casing for later hinting and scope binding
		if method.IsClassMethod {
			recordType.ClassMethodNames[lowerMethodName] = methodName
		} else {
			recordType.MethodNames[lowerMethodName] = methodName
		}

		// Create function type for the method
		var paramTypes []types.Type
		var strictParams []bool
		for _, param := range method.Parameters {
			paramType, err := a.resolveTypeExpression(param.Type)
			if err != nil {
				a.addError("unknown type '%s' for parameter '%s' in method '%s' at %s",
					getTypeExpressionName(param.Type), param.Name.Value, methodName, param.Token.Pos.String())
				continue
			}
			paramTypes = append(paramTypes, paramType)
			strictParams = append(strictParams, isStrictTypeAnnotation(param.Type))
		}

		var returnType types.Type
		if method.ReturnType != nil {
			rt, err := a.resolveTypeExpression(method.ReturnType)
			if err != nil {
				a.addError("unknown return type '%s' for method '%s' at %s",
					getTypeExpressionName(method.ReturnType), methodName, method.Token.Pos.String())
			} else {
				returnType = rt
			}
		}

		var funcType *types.FunctionType
		if returnType != nil {
			funcType = types.NewFunctionType(paramTypes, returnType)
		} else {
			funcType = types.NewProcedureType(paramTypes)
		}
		funcType.StrictParams = strictParams
		// Retain optional-parameter presence for call arity and overload selection.
		// Declaration-time default-expression validation remains a separate audit.
		funcType.DefaultValues = make([]interface{}, len(method.Parameters))
		for i, param := range method.Parameters {
			if param.DefaultValue != nil {
				funcType.DefaultValues[i] = param.DefaultValue
			}
		}

		overloads := recordType.GetMethodOverloads(lowerMethodName)
		if method.IsClassMethod {
			overloads = recordType.GetClassMethodOverloads(lowerMethodName)
		}
		if len(paramTypes) == len(method.Parameters) && a.ambiguousMethodOverload(method, funcType, overloads) {
			ambiguousMethods = true
			continue
		}

		// Create MethodInfo for overload tracking
		methodInfo := &types.MethodInfo{
			Signature:            funcType,
			IsForwarded:          method.Body == nil && !method.IsEmpty && !method.IsExternal,
			IsClassMethod:        method.IsClassMethod,
			HasOverloadDirective: method.IsOverload,
			Visibility:           int(method.Visibility),
		}

		if methodInfo.IsForwarded {
			a.forwardMethodOrder = append(a.forwardMethodOrder, forwardMethod{
				ownerName: recordName, info: methodInfo, name: methodName, pos: method.Name.Token.Pos,
			})
		}

		// Store in appropriate maps based on whether it's a class method (static)
		if method.IsClassMethod {
			// Store primary signature and add to overloads
			if recordType.ClassMethods[lowerMethodName] == nil {
				recordType.ClassMethods[lowerMethodName] = funcType
			}
			recordType.ClassMethodOverloads[lowerMethodName] = append(
				recordType.ClassMethodOverloads[lowerMethodName], methodInfo)
		} else {
			// Store primary signature and add to overloads
			if recordType.Methods[lowerMethodName] == nil {
				recordType.Methods[lowerMethodName] = funcType
			}
			recordType.MethodOverloads[lowerMethodName] = append(
				recordType.MethodOverloads[lowerMethodName], methodInfo)
		}

		if method.Body != nil {
			inlineMethods = append(inlineMethods, method)
		}
	}

	// Process properties if any
	for _, prop := range decl.Properties {
		indexTypes := a.resolveRecordPropertyIndexParamTypes(prop.IndexParams)
		if prop.Type == nil {
			continue
		} // The parser retained only reached index declarations.
		propName := prop.Name.Value
		lowerPropName := ident.Normalize(propName)

		// Resolve property type
		propType, err := a.resolveTypeExpression(prop.Type)
		if err != nil {
			a.addError("unknown type '%s' for property '%s' in record '%s' at %s",
				getTypeExpressionName(prop.Type), propName, recordName, prop.Token.Pos.String())
			continue
		}

		// Create record property info
		propInfo := &types.RecordPropertyInfo{
			Name:       propName,
			Type:       propType,
			ReadField:  prop.ReadField,
			WriteField: prop.WriteField,
			IsDefault:  prop.IsDefault,
			IsIndexed:  len(prop.IndexParams) > 0,

			DeprecatedMessage: prop.DeprecatedMessage,
			IsDeprecated:      prop.IsDeprecated,

			IndexParamTypes: indexTypes,
			IndexParamNames: propertyIndexParamNames(prop.IndexParams),
			IndexParamModes: propertyIndexParamModes(prop.IndexParams),
			IsClassProperty: prop.IsClassProperty,
			ExternalName:    prop.ExternalName,
		}

		// Determine read/write access kinds (field vs. expression).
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
			if _, null := prop.WriteStmt.(*ast.EmptyStatement); null {
				a.warnNullPropertyWriter(prop.WriteStmt)
			}
			propInfo.WriteKind = types.PropAccessExpression
			propInfo.WriteExpr = prop.WriteStmt
		default:
			propInfo.WriteKind = types.PropAccessNone
		}

		// Store with lowercase key for case-insensitive lookup
		recordType.Properties[lowerPropName] = propInfo
	}

	// Inline bodies need the same implicit property bindings as out-of-line
	// implementations. Install the properties before opening method scopes.
	for _, method := range inlineMethods {
		a.analyzeRecordMethodBody(method, recordType)
	}

	invalidGetter := a.validateRecordPropertyDeclarations(recordType, decl.Properties, decl.Methods)

	// DWScript checks record size at END. Keep the go-dws extension for
	// method-only records and indexed properties. A bad plain getter
	// still incurs the missing-field diagnostic after the type error.
	fieldless := len(decl.Fields)+len(decl.ClassVars)+len(decl.Constants) == 0
	invalidMethods := len(decl.Properties) == 0 && (len(decl.Methods) == 0 || ambiguousMethods)
	if decl.EndKeywordPos.Line != 0 && fieldless && (invalidMethods || invalidGetter) {
		a.addStructuredError(NewGenericError(decl.EndKeywordPos, "Record has no field members"))
	}
}

func (a *Analyzer) recordFieldContainsRecordByValue(fieldType types.Type, target *types.RecordType, seen map[*types.RecordType]bool) bool {
	if fieldType == nil || target == nil {
		return false
	}

	switch t := types.GetUnderlyingType(fieldType).(type) {
	case *types.RecordType:
		if t == target || ident.Equal(t.Name, target.Name) {
			return true
		}
		if seen[t] {
			return false
		}
		seen[t] = true
		for _, nestedFieldType := range t.Fields {
			if a.recordFieldContainsRecordByValue(nestedFieldType, target, seen) {
				return true
			}
		}
	case *types.ArrayType:
		if t.IsDynamic() {
			return false
		}
		return a.recordFieldContainsRecordByValue(t.ElementType, target, seen)
	}

	return false
}

// isRecordMemberVisible reports whether a record member declared with the given
// visibility is reachable from the current analysis scope.
//
// Records have no inheritance and DWScript only allows `private`, `public` and
// `published` sections inside them (`published` is parsed as public). So a
// member is visible when it is public, or when the analyzer is currently inside
// a method body of the very record that owns it.
func (a *Analyzer) isRecordMemberVisible(recordType *types.RecordType, visibility int) bool {
	if visibility != int(ast.VisibilityPrivate) {
		return true
	}
	if a.currentRecord == nil || recordType == nil {
		return false
	}
	if a.currentRecord == recordType {
		return true
	}
	return recordType.Name != "" && ident.Equal(a.currentRecord.Name, recordType.Name)
}

// checkRecordMemberVisibility validates access to the record member stored under
// normalizedName, reporting a DWScript-style visibility diagnostic when the
// member is out of scope. It reports whether access is allowed.
func (a *Analyzer) checkRecordMemberVisibility(
	recordType *types.RecordType,
	normalizedName, declaredName string,
	pos lexer.Position,
) bool {
	if recordType == nil {
		return true
	}
	// An absent entry means public (see types.RecordType.FieldVisibility).
	visibility, ok := recordType.FieldVisibility[normalizedName]
	if !ok {
		return true
	}
	if a.isRecordMemberVisible(recordType, visibility) {
		return true
	}
	a.addStructuredError(NewVisibilityScopeError(pos, declaredName))
	return false
}

// analyzeRecordFieldAccess analyzes access to a record field.
func (a *Analyzer) analyzeRecordFieldAccess(obj ast.Expression, field *ast.Identifier) types.Type {
	return a.analyzeRecordFieldAccessWithExpectedType(obj, field, nil, nil)
}

//nolint:gocyclo // Existing record member resolver; helper value policy is delegated.
func (a *Analyzer) analyzeRecordFieldAccessWithExpectedType(obj ast.Expression, field *ast.Identifier, member *ast.MemberAccessExpression, expected types.Type) types.Type {
	if field == nil {
		return nil
	}

	fieldName := field.Value

	// Get the type of the object
	objType := a.analyzeExpression(obj)
	if objType == nil {
		return nil
	}
	objType = types.GetUnderlyingType(a.applyImplicitCallType(obj, objType))

	// Check if the type is a record type
	recordType, isMeta := recordReceiverType(objType)
	if recordType == nil {
		a.addError("%s has no fields", objType.String())
		return nil
	}

	// Normalize field name to lowercase for case-insensitive lookup
	lowerFieldName := ident.Normalize(fieldName)

	// Check if the field exists
	fieldType, exists := recordType.Fields[lowerFieldName]
	if exists && !isMeta {
		if declaredName := recordType.FieldNames[lowerFieldName]; declaredName != "" &&
			declaredName != fieldName && ident.Equal(declaredName, fieldName) {
			a.addIdentifierCaseHint(field, declaredName)
		}
		if !a.checkRecordMemberVisibility(recordType, lowerFieldName, fieldName, field.Token.Pos) {
			return nil
		}
		return fieldType
	}

	// Check if it's a constant
	constInfo, constExists := recordType.Constants[lowerFieldName]
	if constExists {
		if constInfo.Name != "" && constInfo.Name != fieldName && ident.Equal(constInfo.Name, fieldName) {
			a.addIdentifierCaseHint(field, constInfo.Name)
		}
		return constInfo.Type
	}

	// Check if it's a class variable
	classVarType, classVarExists := recordType.ClassVars[lowerFieldName]
	if classVarExists {
		if declaredName := recordType.ClassVarNames[lowerFieldName]; declaredName != "" &&
			declaredName != fieldName && ident.Equal(declaredName, fieldName) {
			a.addIdentifierCaseHint(field, declaredName)
		}
		return classVarType
	}

	// Check if it's an instance method of the record
	methodType, methodExists := recordType.Methods[lowerFieldName]
	if methodExists && !isMeta {
		if declaredName := recordType.MethodNames[lowerFieldName]; declaredName != "" &&
			declaredName != fieldName && ident.Equal(declaredName, fieldName) {
			a.addIdentifierCaseHint(field, declaredName)
		}
		// If method is parameterless, it will be auto-invoked by the interpreter
		// Return the method's return type, not the method type itself
		if len(methodType.Parameters) == 0 {
			if methodType.ReturnType != nil {
				return methodType.ReturnType
			}
			return types.VOID
		}
		// Method has parameters - return function type for deferred invocation
		return methodType
	}

	// Check if it's a class method (can be called on instances)
	classMethodType, classMethodExists := recordType.ClassMethods[lowerFieldName]
	if classMethodExists {
		if declaredName := recordType.ClassMethodNames[lowerFieldName]; declaredName != "" &&
			declaredName != fieldName && ident.Equal(declaredName, fieldName) {
			a.addIdentifierCaseHint(field, declaredName)
		}
		// Class methods can be accessed on instances
		// If parameterless, will be auto-invoked
		if len(classMethodType.Parameters) == 0 {
			if classMethodType.ReturnType != nil {
				return classMethodType.ReturnType
			}
			return types.VOID
		}
		// Method has parameters - return function type
		return classMethodType
	}

	// Check if it's a property of the record
	if recordType.Properties != nil {
		propInfo, propExists := recordType.Properties[lowerFieldName]
		if propExists && (!isMeta || recordPropertyIsStatic(recordType, propInfo)) {
			a.warnDeprecatedRecordPropertyUsage(propInfo, field.Token.Pos)
			if propInfo.Name != "" && propInfo.Name != fieldName && ident.Equal(propInfo.Name, fieldName) {
				a.addIdentifierCaseHint(field, propInfo.Name)
			}
			return propInfo.Type
		}
	}

	// Check if a helper provides this member
	helperMethod := a.hasHelperMethod(objType, fieldName)
	if helperMethod != nil {
		if member == nil {
			member = &ast.MemberAccessExpression{BaseNode: ast.BaseNode{Token: field.Token}, Object: obj, Member: field}
		}
		return a.analyzeBareHelperMethod(member, objType, helperMethod, expected)
	}

	helperProp := a.hasHelperProperty(objType, fieldName)
	if helperProp != nil {
		return helperProp.Type
	}

	if _, constType := a.hasHelperClassConst(objType, fieldName); constType != nil {
		return constType
	}
	if _, varType := a.hasHelperClassVar(objType, fieldName); varType != nil {
		return varType
	}

	a.addCompilerStop(NewAccessibleMemberError(field.Token.Pos, fieldName, recordType.Name))
	return nil
}

// resolveRecordPropertyIndexParamTypes resolves the declared index parameter
// types of a record property (`property Items[i : Integer] : String`).
//
// Unknown named types retain ReadType's Variant recovery signature after emitting
// their ordinary diagnostic. Other unresolved annotations never produce a partial list.
func (a *Analyzer) resolveRecordPropertyIndexParamTypes(params []*ast.Parameter) []types.Type {
	if len(params) == 0 {
		return nil
	}
	resolved := make([]types.Type, 0, len(params))
	// Grouped names share a single type read, and therefore one diagnostic.
	cache := make(map[ast.TypeExpression]types.Type)
	for _, param := range params {
		if param == nil || param.Type == nil {
			return nil
		}
		paramType, found := cache[param.Type]
		if !found {
			paramType = a.resolveRecordPropertyIndexParamType(param)
			cache[param.Type] = paramType
		}
		if paramType == nil {
			return nil
		}
		resolved = append(resolved, paramType)
	}
	return resolved
}

func (a *Analyzer) resolveRecordPropertyIndexParamType(param *ast.Parameter) types.Type {
	paramType, err := a.resolveTypeExpression(param.Type)
	if err == nil {
		return paramType
	}
	if annotation, ok := param.Type.(*ast.TypeAnnotation); ok && annotation.InlineType == nil && len(annotation.TypeArgs) == 0 {
		a.addStructuredError(NewUnknownNameError(annotation.End(), annotation.Name))
		a.semanticInfo.SetResolvedType(annotation, types.VARIANT)
		return types.VARIANT // ReadType keeps compiling after an unknown named type.
	}
	a.addStructuredError(NewGenericError(param.Type.Pos(), fmt.Sprintf("unknown type '%s' for record property index parameter '%s'", getTypeExpressionName(param.Type), param.Name.Value)))
	return nil
}
