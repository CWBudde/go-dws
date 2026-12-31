package semantic

import (
	"fmt"
	"strconv"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	pkgident "github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Property Semantic Analysis
// ============================================================================

// reportPropertyAssignmentMismatch treats a field-backed writer like a field
// assignment. Method-backed writers retain their setter-argument diagnostic.
func (a *Analyzer) reportPropertyAssignmentMismatch(value ast.Expression, prop *types.PropertyInfo, got types.Type, accessorPos, assignmentPos token.Position) {
	if isJSONReferenceBoxingMismatch(got, prop.Type) {
		a.reportAssignmentTypeMismatch(assignmentPos, assignmentPos, got, prop.Type)
		return
	}
	if prop.WriteKind == types.PropAccessField && value != nil {
		if a.reportClassInterfaceAssignmentMismatch(assignmentPos, got, prop.Type) {
			return
		}
		a.addStructuredError(NewCannotAssignTypesError(a.assignmentTargetMismatchPos(value, assignmentPos, value.Pos(), prop.Type, got),
			semanticTypeNameForDiagnostic(got), semanticTypeNameForDiagnostic(prop.Type)))
		return
	}
	a.addStructuredError(NewPropertyValueTypeMismatchError(accessorPos, prop.Type.String(), got.String()))
}

// pluralizeParam returns "parameter" or "parameters" based on count.
func pluralizeParam(count int) string {
	if count == 1 {
		return "parameter"
	}
	return "parameters"
}

func formatInt(v int) string {
	return strconv.Itoa(v)
}

// propertyIndexParamNames returns the declared index parameter names in order.
func propertyIndexParamNames(params []*ast.Parameter) []string {
	if len(params) == 0 {
		return nil
	}
	names := make([]string, 0, len(params))
	for _, param := range params {
		if param == nil || param.Name == nil {
			continue
		}
		names = append(names, param.Name.Value)
	}
	return names
}

// classMemberAtVisibility follows TMembersSymbolTable.FindSymbol. A hidden
// declaration cannot mask a visible ancestor. An ordinary member at the
// selected level prevents lookup from continuing to an unrelated property.
func classMemberAtVisibility(class *types.ClassType, name string, minimum int) (*types.PropertyInfo, string) {
	key := pkgident.Normalize(name)
	for owner := class; owner != nil; owner = owner.Parent {
		if prop := findPropertyCaseInsensitive(owner.Properties, name); prop != nil && prop.Visibility >= minimum {
			return prop, ""
		}
		if other := propertyShadow(owner, key, minimum); other != "" {
			return nil, other
		}
		if minimum == int(ast.VisibilityPrivate) {
			minimum = int(ast.VisibilityProtected)
		}
	}
	return nil, ""
}

func propertyShadow(owner *types.ClassType, key string, minimum int) string {
	if visibility, ok := owner.FieldVisibility[key]; ok && visibility >= minimum {
		return owner.FieldDeclNames[key]
	}
	if visibility, ok := owner.ClassVarVisibility[key]; ok && visibility >= minimum {
		return owner.ClassVarDeclNames[key]
	}
	for _, overloads := range [][]*types.MethodInfo{owner.MethodOverloads[key], owner.ConstructorOverloads[key]} {
		for _, method := range overloads {
			if method.Visibility >= minimum && owner.MethodDeclNames[key] != "" {
				return owner.MethodDeclNames[key]
			}
		}
	}
	for declared := range owner.Constants {
		if pkgident.Equal(declared, key) && owner.ConstantVisibility[declared] >= minimum {
			return declared
		}
	}
	return ""
}

func (a *Analyzer) promoteProperty(prop *ast.PropertyDecl, owner *types.ClassType) {
	name, pos := prop.Name.Value, prop.Name.Pos()
	parent, other := classMemberAtVisibility(owner.Parent, name, int(ast.VisibilityProtected))
	switch {
	case other != "":
		a.addStructuredError(NewPropertyDeclarationError(pos, fmt.Sprintf(`"%s" is not a property`, other)))
	case parent == nil:
		a.addStructuredError(NewAccessibleMemberError(pos, name, owner.Name))
	case parent.Visibility > int(prop.Visibility):
		a.addStructuredError(NewPropertyDeclarationError(pos, "Cannot demote property visibility"))
	default:
		promoted := *parent
		promoted.Visibility = int(prop.Visibility)
		// ReadProperty creates a fresh declaration around the same accessors.
		promoted.IsReintroduce = false
		promoted.IsDeprecated = false
		promoted.DeprecatedMessage = ""
		owner.Properties[promoted.Name] = &promoted
		a.copyPropertyWriterSignature(&promoted, parent)
	}
}

// analyzePropertyDecl validates a property declaration and registers it in the class metadata.
func (a *Analyzer) analyzePropertyDecl(prop *ast.PropertyDecl, classType *types.ClassType) {
	propName := prop.Name.Value

	//  Check for duplicate property names within class
	for existingName := range classType.Properties {
		if pkgident.Equal(existingName, propName) {
			a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
				"duplicate property '"+propName+"' in class '"+classType.Name+"'"))
			return
		}
	}

	// Register properties with their declared casing
	if classType.Properties == nil {
		classType.Properties = make(map[string]*types.PropertyInfo)
	}
	if _, exists := classType.Properties[propName]; exists {
		a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
			"duplicate property '"+propName+"' in class '"+classType.Name+"'"))
		return
	}

	if prop.IsPromotion {
		a.promoteProperty(prop, classType)
		return
	}

	// Resolve property type
	if prop.Type == nil {
		a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
			"property '"+propName+"' missing type annotation in class '"+classType.Name+"'"))
		return
	}

	// Use the general type-expression resolver so composite property types
	// (e.g. `array of String`) resolve, not just named types.
	propType, err := a.resolveTypeExpression(prop.Type)
	if err != nil {
		a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
			"unknown type '"+getTypeExpressionName(prop.Type)+"' for property '"+propName+"' in class '"+classType.Name+"'"))
		return
	}
	a.warnDeprecatedResolvedType(prop.Type, propType)

	// Validate indexed property parameters have valid types
	isIndexed := prop.IndexParams != nil && len(prop.IndexParams) > 0
	var indexParamTypes []types.Type
	if isIndexed {
		for _, param := range prop.IndexParams {
			if param.Type == nil {
				a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
					"index parameter '"+param.Name.Value+"' missing type annotation in property '"+propName+"'"))
				return
			}
			paramType, err := a.resolveType(getTypeExpressionName(param.Type))
			if err != nil {
				a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
					"unknown type '"+getTypeExpressionName(param.Type)+"' for index parameter '"+param.Name.Value+"' in property '"+propName+"'"))
				return
			}
			a.warnDeprecatedResolvedType(param.Type, paramType)
			indexParamTypes = append(indexParamTypes, paramType)
		}
	}

	// The directive follows the caller's indices and precedes setter Value.
	totalIndexParamTypes := indexParamTypes
	var indexLiteralValue any
	var indexType types.Type
	if prop.IndexValue != nil {
		savedClass, savedInClassMethod := a.currentClass, a.inClassMethod
		a.currentClass, a.inClassMethod = classType, false
		idxType := a.analyzeExpression(prop.IndexValue)
		a.currentClass, a.inClassMethod = savedClass, savedInClassMethod
		if idxType == nil {
			return
		}
		indexType = idxType
		indexLiteralValue, err = a.evaluateConstant(prop.IndexValue)
		if err == nil {
			switch indexLiteralValue.(type) {
			case int64, bool, string, float64:
			default:
				a.addStructuredError(NewPropertyDeclarationTypeMismatchError(prop.IndexValue.Pos(), "Unsupported property index constant"))
				return
			}
		}
		if err != nil {
			// Retain the inferred index type so both accessors can still be checked.
			a.addStructuredError(NewGenericError(prop.AfterIndexPos, "Constant expression expected"))
		}
		totalIndexParamTypes = append(totalIndexParamTypes, idxType)
	}

	// Create PropertyInfo to store in class metadata
	propInfo := &types.PropertyInfo{
		Name:              propName,
		Visibility:        int(prop.Visibility),
		ReadOwner:         classType.Name,
		Type:              propType,
		IsIndexed:         isIndexed,
		IsDefault:         prop.IsDefault,
		IsClassProperty:   prop.IsClassProperty,
		ClassReader:       prop.IsClassProperty,
		ClassWriter:       prop.IsClassProperty,
		IsReintroduce:     prop.IsReintroduce,
		ExternalName:      prop.ExternalName,
		DeprecatedMessage: prop.DeprecatedMessage,
		IsDeprecated:      prop.IsDeprecated,
		IndexParamNames:   propertyIndexParamNames(prop.IndexParams),
		IndexParamTypes:   indexParamTypes,
		IndexParamModes:   propertyIndexParamModes(prop.IndexParams),
	}
	if prop.IndexValue != nil {
		propInfo.HasIndexValue = true
		propInfo.IndexValue = indexLiteralValue
		propInfo.IndexValueType = indexType
		if indexLiteralValue != nil {
			propInfo.IndexExpr = a.defaultLiteral(prop.IndexValue, indexLiteralValue)
		}
	}

	// Register property stub before validating specs (allows circular reference detection)
	classType.Properties[propName] = propInfo

	// Validate read specifier
	if key, ok := prop.ReadSpec.(*ast.StringLiteral); ok && a.filterScript && classType.IsExternal {
		propInfo.ReadSpec = key.Value
		propInfo.ReadKind = types.PropAccessField
		propInfo.ReadStorage = types.PropStorageField
	} else if prop.ReadSpec != nil {
		a.validateReadSpec(prop, classType, propInfo, totalIndexParamTypes)
	}

	// Validate write specifier
	if key, ok := prop.WriteSpec.(*ast.StringLiteral); ok && a.filterScript && classType.IsExternal {
		propInfo.WriteSpec = key.Value
		propInfo.WriteKind = types.PropAccessField
	} else if prop.WriteSpec != nil {
		a.validateWriteSpec(prop, classType, propInfo, totalIndexParamTypes)
	} else if prop.WriteStmt != nil {
		a.validateWriteExprSpec(prop, classType, propInfo)
	}

	a.analyzePropertyDefault(prop, propInfo)

	// Validate default property restrictions
	if prop.IsDefault {
		// Default properties must be indexed
		if !isIndexed {
			a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
				"default property '"+propName+"' must be an indexed property"))
			return
		}

		// Only one default property per class
		for existingPropName, existingProp := range classType.Properties {
			if existingProp.IsDefault && existingPropName != propName {
				a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
					"class '"+classType.Name+"' already has default property '"+existingPropName+"'; cannot declare another default property '"+propName+"'"))
				return
			}
		}
	}

	// Property already registered at the beginning (line 68) for circular reference detection
}

// forwardedIndexSignatureMatches reports whether a property whose accessor
// forwards to referenced passes the arguments that accessor expects. The
// forwarding property's full index signature (declared indices followed by
// the index directive, as given by indexParamTypes) must match the referenced
// property's. Expression accessors bind the index parameters by name, so
// indexed expression forwarding additionally requires identical names.
func forwardedIndexSignatureMatches(propInfo, referenced *types.PropertyInfo, indexParamTypes []types.Type, kind types.PropAccessKind) bool {
	if len(propInfo.IndexParamNames) != len(referenced.IndexParamNames) {
		return false
	}
	for i := range propInfo.IndexParamNames {
		if propInfo.IndexMode(i) != referenced.IndexMode(i) {
			return false
		}
	}
	referencedTypes := make([]types.Type, 0, len(referenced.IndexParamTypes)+1)
	referencedTypes = append(referencedTypes, referenced.IndexParamTypes...)
	if referenced.HasIndexValue {
		referencedTypes = append(referencedTypes, referenced.IndexValueType)
	}
	if len(referencedTypes) != len(indexParamTypes) {
		return false
	}
	for i, paramType := range indexParamTypes {
		if !paramType.Equals(referencedTypes[i]) {
			return false
		}
	}
	// The forwarded accessor receives this property's index value, so it
	// must be the one the referenced property would have passed.
	if referenced.HasIndexValue && propInfo.IndexValue != referenced.IndexValue {
		return false
	}
	if kind == types.PropAccessExpression {
		if len(propInfo.IndexParamNames) != len(referenced.IndexParamNames) {
			return false
		}
		for i, name := range propInfo.IndexParamNames {
			if !pkgident.Equal(name, referenced.IndexParamNames[i]) {
				return false
			}
		}
	}
	return true
}

func propertyIndexParamModes(params []*ast.Parameter) []types.PropertyIndexMode {
	if len(params) == 0 {
		return nil
	}
	modes := make([]types.PropertyIndexMode, len(params))
	for i, param := range params {
		if param == nil {
			continue
		}
		if param.ByRef {
			modes[i] = types.PropertyIndexVar
		} else if param.IsConst {
			modes[i] = types.PropertyIndexConst
		}
	}
	return modes
}

// validateReadSpec validates the read specifier of a property.
// The read specifier can be:
//   - Field: A field name (identifier) - the field must exist and have matching type
//   - Constant: A constant name (identifier) - the constant must exist and have matching type
//   - Method: A method name (identifier) - the method must exist with correct signature
//   - Expression: An inline expression - the expression type must match property type
func (a *Analyzer) validateReadSpec(prop *ast.PropertyDecl, classType *types.ClassType, propInfo *types.PropertyInfo, indexParamTypes []types.Type) {
	propName := prop.Name.Value
	propType := propInfo.Type

	// Check if read spec is an identifier (field, constant, or method name)
	if ident, ok := prop.ReadSpec.(*ast.Identifier); ok {
		readSpecName := ident.Value
		if referenced, found := classType.GetProperty(readSpecName); found && referenced != propInfo {
			if referenced.ReadKind == types.PropAccessNone {
				a.addStructuredError(NewWriteOnlyPropertyError(ident.Token.Pos, readSpecName))
				return
			}
			// A getter of a derived type may back a property of a base type
			// (covariant read access), as for field and expression accessors.
			if !propType.Equals(referenced.Type) && !a.canAssign(referenced.Type, propType) {
				a.addStructuredError(NewPropertyDeclarationTypeMismatchError(ident.Token.Pos,
					"property '"+propName+"' read property '"+readSpecName+"' has type "+referenced.Type.String()+", expected "+propType.String()))
				return
			}
			if !forwardedIndexSignatureMatches(propInfo, referenced, indexParamTypes, referenced.ReadKind) {
				a.addStructuredError(NewPropertyDeclarationTypeMismatchError(ident.Token.Pos,
					"property '"+propName+"' read property '"+readSpecName+"' has incompatible index parameters"))
				return
			}
			propInfo.ReadKind = referenced.ReadKind
			propInfo.ReadSpec = referenced.ReadSpec
			propInfo.ReadExpr = referenced.ReadExpr
			propInfo.ReadOwner = referenced.ReadOwner
			propInfo.ReadStorage = referenced.ReadStorage
			propInfo.ClassReader = referenced.ClassReader
			return
		}

		// Check class-level members first: class vars, then constants, then instance fields

		// 1. A class variable can back either kind of property.
		if fieldType, fieldOwner := propertyClassVariable(classType, readSpecName); fieldOwner != nil {
			visibility, hasVisibility := fieldOwner.ClassVarVisibility[pkgident.Normalize(readSpecName)]
			if hasVisibility && !a.checkVisibility(fieldOwner, visibility, readSpecName, "class variable") {
				a.addStructuredError(NewPropertyDeclarationError(ident.Token.Pos,
					fmt.Sprintf(`Field/method "%s" not found`, readSpecName)))
				return
			}
			if !propType.Equals(fieldType) {
				a.reportPropertyAccessorTypeMismatch(prop, classType, readSpecName, false)
				return
			}
			if propInfo.IsIndexed {
				a.addStructuredError(NewGenericError(ident.Token.Pos, "Function expected"))
				return
			}
			a.recordClassFieldUsage(classType, readSpecName)
			propInfo.ReadOwner = fieldOwner.Name
			propInfo.ClassReader = true
			propInfo.ReadStorage = types.PropStorageClassVar
			propInfo.ReadKind = types.PropAccessField
			propInfo.ReadSpec = readSpecName
			return
		}

		// 2. Check if it's a constant
		if constantType, constantFound := a.getConstantType(classType, readSpecName); constantFound {
			if !propType.Equals(constantType) {
				a.reportPropertyAccessorTypeMismatch(prop, classType, readSpecName, false)
				return
			}
			if propInfo.IsIndexed {
				a.addStructuredError(NewGenericError(ident.Token.Pos, "Function expected"))
				return
			}
			propInfo.ReadOwner = a.getConstantOwner(classType, readSpecName).Name
			propInfo.ClassReader = true
			propInfo.ReadStorage = types.PropStorageConstant
			propInfo.ReadKind = types.PropAccessField // Constants are treated like fields
			propInfo.ReadSpec = readSpecName
			return
		}

		// 3. Check if it's an instance field (only for instance properties)
		if !propInfo.IsClassProperty {
			// Instance property can use instance field
			if fieldType, found := classType.GetField(pkgident.Normalize(readSpecName)); found {
				fieldOwner := a.getFieldOwner(classType, readSpecName)
				if fieldOwner != nil {
					visibility, hasVisibility := fieldOwner.FieldVisibility[pkgident.Normalize(readSpecName)]
					if hasVisibility && !a.checkVisibility(fieldOwner, visibility, readSpecName, "field") {
						a.addStructuredError(NewPropertyDeclarationError(ident.Token.Pos,
							fmt.Sprintf(`Field/method "%s" not found`, readSpecName)))
						return
					}
				}
				// A field of a derived class may back a property of a base
				// class type (covariant read access).
				if !propType.Equals(fieldType) && !a.canAssign(fieldType, propType) {
					a.reportPropertyAccessorTypeMismatch(prop, classType, readSpecName, false)
					return
				}
				// The backing field is referenced by this accessor; mark it used
				// so it is not flagged as an unused private field.
				if propInfo.IsIndexed {
					a.addStructuredError(NewGenericError(ident.Token.Pos, "Function expected"))
					return
				}
				a.recordClassFieldUsage(fieldOwner, readSpecName)
				propInfo.ReadOwner = fieldOwner.Name
				propInfo.ReadStorage = types.PropStorageField
				propInfo.ReadKind = types.PropAccessField
				propInfo.ReadSpec = readSpecName
				return
			}
		}

		if propInfo.IsClassProperty {
			if fieldType, found := classType.GetField(pkgident.Normalize(readSpecName)); found {
				fieldOwner := a.getFieldOwner(classType, readSpecName)
				if fieldOwner != nil {
					visibility, hasVisibility := fieldOwner.FieldVisibility[pkgident.Normalize(readSpecName)]
					if hasVisibility && !a.checkVisibility(fieldOwner, visibility, readSpecName, "field") {
						a.addStructuredError(NewPropertyDeclarationError(ident.Token.Pos,
							fmt.Sprintf(`Field/method "%s" not found`, readSpecName)))
						return
					}
				}
				_ = fieldType
				a.addStructuredError(NewClassMemberExpectedError(ident.Token.Pos))
				return
			}
		}

		// If method, verify method exists with correct signature
		if methodType, found := classType.GetMethod(pkgident.Normalize(readSpecName)); found {
			// Validate the selected signature, not a different same-named overload.
			owner := propertyMethodOwner(classType, readSpecName, methodType)
			propInfo.ReadOwner = owner.Name
			propInfo.ClassReader = owner.ClassMethodFlags[pkgident.Normalize(readSpecName)]
			if propInfo.IsClassProperty {
				isClassMethod := owner.ClassMethodFlags[pkgident.Normalize(readSpecName)]
				if !isClassMethod {
					a.addStructuredError(NewClassMethodOrConstructorExpectedError(ident.Token.Pos))
					return
				}
			}
			// DWScript permits an instance property to be backed by a class
			// method (the accessor is invoked on the class), so no class-method
			// rejection is applied here.

			pos := propertyAccessorDiagnosticPos(prop, false)
			name := a.propertyAccessorDeclaredName(classType, readSpecName)
			// Upstream checks the result before the index signature.
			if methodType.ReturnType == nil || !methodType.ReturnType.Equals(propType) {
				a.reportPropertyAccessorTypeMismatch(prop, classType, readSpecName, false)
				return
			}
			// Ordinary signature errors keep the selected reader for recovery.
			propInfo.ReadKind = types.PropAccessMethod
			propInfo.ReadSpec = readSpecName
			if !a.checkPropertyAccessorParameters(prop, methodType, indexParamTypes, nil, pos) {
				a.addStructuredError(NewPropertyDeclarationArgumentCountError(pos,
					fmt.Sprintf(`Method "%s" has incompatible parameters`, name)))
				return
			}

			a.recordClassMethodUsage(classType, readSpecName)
			propInfo.ReadKind = types.PropAccessMethod
			propInfo.ReadSpec = readSpecName
			return
		}

		// Neither field nor method found
		if declared := classType.FieldDeclNames[pkgident.Normalize(readSpecName)]; declared != "" {
			a.reportPropertyAccessorTypeMismatch(prop, classType, declared, false)
			return
		}
		a.addStructuredError(NewPropertyDeclarationError(ident.Pos(), fmt.Sprintf(`Field/method "%s" not found`, readSpecName)))
		return
	}

	// If expression, validate expression type matches property type
	// Set up class context for expression analysis to enable implicit self access
	savedClass := a.currentClass
	savedInClassMethod := a.inClassMethod
	savedInPropertyExpr := a.inPropertyExpr
	savedCurrentProperty := a.currentProperty

	oldSymbols := a.symbols

	a.currentClass = classType
	// Class properties evaluate their expression in class (static) context, where
	// Self is the metaclass; instance properties use instance context.
	a.inClassMethod = propInfo.IsClassProperty
	a.inPropertyExpr = true      // Flag to enable special property expression handling
	a.currentProperty = propName // Track current property for circular reference detection
	a.symbols = NewEnclosedSymbolTable(oldSymbols)
	a.bindClassPropertyExprScope(classType, propInfo.IsClassProperty)
	a.bindPropertyIndexParams(prop)

	defer func() {
		a.symbols = oldSymbols
		a.currentClass = savedClass
		a.inClassMethod = savedInClassMethod
		a.inPropertyExpr = savedInPropertyExpr
		a.currentProperty = savedCurrentProperty
	}()

	// Register the expression accessor up front so the property is readable even
	// if the (best-effort) type check below cannot prove the types match.
	propInfo.ReadKind = types.PropAccessExpression
	propInfo.ReadSpec = prop.ReadSpec.String()
	propInfo.ReadExpr = prop.ReadSpec // Store AST node for interpreter

	// Analyze the expression with implicit self context
	mark := len(a.structuredErrors)
	previousMark := a.propertyTermMark
	a.propertyTermMark = &mark
	exprType := a.analyzeExpression(prop.ReadSpec)
	a.propertyTermMark = previousMark
	if exprType == nil {
		// Error already reported by analyzeExpression
		return
	}

	// Validate expression type matches property type
	if !exprType.Equals(propType) && !a.canAssign(exprType, propType) {
		a.addStructuredError(NewPropertyDeclarationTypeMismatchError(prop.Token.Pos,
			"property '"+propName+"' read expression has type "+exprType.String()+", expected "+propType.String()))
		return
	}
}

// validateWriteSpec validates the write specifier of a property.
// The write specifier can be:
//   - Field: A field name (identifier) - the field must exist and have matching type
//   - Method: A method name (identifier) - the method must exist with correct signature
func (a *Analyzer) validateWriteSpec(prop *ast.PropertyDecl, classType *types.ClassType, propInfo *types.PropertyInfo, indexParamTypes []types.Type) {
	propName := prop.Name.Value
	propType := propInfo.Type

	// Write spec must be an identifier (field or method name)
	ident, ok := prop.WriteSpec.(*ast.Identifier)
	if !ok {
		a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
			"property '"+propName+"' write specifier must be a field or method name"))
		return
	}

	writeSpecName := ident.Value
	if referenced, found := classType.GetProperty(writeSpecName); found && referenced != propInfo {
		if referenced.WriteKind == types.PropAccessNone {
			a.addStructuredError(NewWriteOnlyPropertyError(ident.Token.Pos, writeSpecName))
			return
		}
		// Values written through this property must be assignable to the
		// referenced property's type.
		if !propType.Equals(referenced.Type) && !a.canAssign(propType, referenced.Type) {
			a.addStructuredError(NewPropertyDeclarationTypeMismatchError(ident.Token.Pos,
				"property '"+propName+"' write property '"+writeSpecName+"' has type "+referenced.Type.String()+", expected "+propType.String()))
			return
		}
		if !forwardedIndexSignatureMatches(propInfo, referenced, indexParamTypes, referenced.WriteKind) {
			a.addStructuredError(NewPropertyDeclarationTypeMismatchError(ident.Token.Pos,
				"property '"+propName+"' write property '"+writeSpecName+"' has incompatible index parameters"))
			return
		}
		propInfo.WriteKind = referenced.WriteKind
		propInfo.WriteSpec = referenced.WriteSpec
		propInfo.WriteExpr = referenced.WriteExpr
		propInfo.ClassWriter = referenced.ClassWriter
		propInfo.WriteOwner = referenced.WriteOwner
		a.copyPropertyWriterSignature(propInfo, referenced)
		return
	}

	// A writer can target a class variable even when its reader needs an object.
	fieldType, fieldOwner := propertyClassVariable(classType, writeSpecName)
	found := fieldOwner != nil
	if found {
		propInfo.WriteOwner = fieldOwner.Name
		propInfo.ClassWriter = true
		visibility, hasVisibility := fieldOwner.ClassVarVisibility[pkgident.Normalize(writeSpecName)]
		if hasVisibility && !a.checkVisibility(fieldOwner, visibility, writeSpecName, "class variable") {
			a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
				fmt.Sprintf(`Field/method "%s" not found`, writeSpecName)))
			return
		}
	} else if !propInfo.IsClassProperty {
		fieldType, found = classType.GetField(pkgident.Normalize(writeSpecName))
		if found {
			fieldOwner := a.getFieldOwner(classType, writeSpecName)
			if fieldOwner != nil {
				propInfo.WriteOwner = fieldOwner.Name
				key := pkgident.Normalize(writeSpecName)
				visibility, hasVisibility := fieldOwner.FieldVisibility[key]
				if hasVisibility && !a.checkVisibility(fieldOwner, visibility, writeSpecName, "field") {
					a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
						fmt.Sprintf(`Field/method "%s" not found`, writeSpecName)))
					return
				}
				if fieldOwner.ReadOnlyFields[key] {
					a.addStructuredError(NewGenericError(ident.Pos(), fmt.Sprintf(`Field "%s" is readonly`, fieldOwner.FieldDeclNames[key])))
				}
			}
		}
	}

	if found {
		if !propType.Equals(fieldType) {
			a.reportPropertyAccessorTypeMismatch(prop, classType, writeSpecName, true)
			return
		}
		// The backing field is referenced by this accessor; mark it used
		// so it is not flagged as an unused private field.
		a.recordClassFieldUsage(a.getFieldOwner(classType, writeSpecName), writeSpecName)
		a.recordClassFieldUsage(classType, writeSpecName)
		propInfo.WriteKind = types.PropAccessField
		propInfo.WriteSpec = writeSpecName
		return
	}

	if propInfo.IsClassProperty {
		if _, found := classType.GetField(pkgident.Normalize(writeSpecName)); found {
			a.addStructuredError(NewClassMemberExpectedError(ident.Token.Pos))
			return
		}
	}

	// Check if it's a constant (constants are read-only, so error if used as write spec)
	if _, constantFound := a.getConstantType(classType, writeSpecName); constantFound {
		a.addStructuredError(NewPropertyDeclarationError(ident.Token.Pos,
			fmt.Sprintf(`Syntax Error: Constant "%s" cannot be written to`, writeSpecName)))
		return
	}

	// If method, verify method exists with correct signature
	if methodType, found := classType.GetMethod(pkgident.Normalize(writeSpecName)); found {
		owner := propertyMethodOwner(classType, writeSpecName, methodType)
		propInfo.WriteOwner = owner.Name
		propInfo.ClassWriter = owner.ClassMethodFlags[pkgident.Normalize(writeSpecName)]
		if propInfo.IsClassProperty {
			if !propInfo.ClassWriter {
				a.addStructuredError(NewClassMethodOrConstructorExpectedError(ident.Token.Pos))
				return
			}
		}

		pos := propertyAccessorDiagnosticPos(prop, true)
		name := a.propertyAccessorDeclaredName(classType, writeSpecName)
		// A function cannot supply a writer, regardless of its parameters.
		if methodType.ReturnType != nil && !methodType.ReturnType.Equals(types.VOID) {
			a.addStructuredError(NewPropertyDeclarationTypeMismatchError(pos, "Procedure expected"))
			return
		}
		propInfo.WriteKind = types.PropAccessMethod
		propInfo.WriteSpec = writeSpecName
		if a.propertyWriterSignatures == nil {
			a.propertyWriterSignatures = make(map[*types.PropertyInfo]*types.FunctionType)
		}
		a.propertyWriterSignatures[propInfo] = methodType
		if !a.checkPropertyAccessorParameters(prop, methodType, indexParamTypes, propType, pos) {
			a.addStructuredError(NewPropertyDeclarationArgumentCountError(pos,
				fmt.Sprintf(`Method "%s" has incompatible parameters`, name)))
			return
		}

		a.recordClassMethodUsage(classType, writeSpecName)
		propInfo.WriteKind = types.PropAccessMethod
		propInfo.WriteSpec = writeSpecName
		return
	}

	// Neither field nor method found
	a.addStructuredError(NewPropertyDeclarationError(ident.Pos(), fmt.Sprintf(`Field/method "%s" not found`, writeSpecName)))
}

// validateWriteExprSpec validates an expression-based write specifier (a
// parenthesized lvalue or assignment). The statement is analyzed with the class
// as implicit context and the special `Value` parameter bound to the property
// type. The AST statement is stored for runtime evaluation.
func (a *Analyzer) validateWriteExprSpec(prop *ast.PropertyDecl, classType *types.ClassType, propInfo *types.PropertyInfo) {
	savedClass := a.currentClass
	savedInClassMethod := a.inClassMethod
	savedInPropertyExpr := a.inPropertyExpr
	savedCurrentProperty := a.currentProperty
	oldSymbols := a.symbols

	a.currentClass = classType
	a.inClassMethod = propInfo.IsClassProperty
	a.inPropertyExpr = true
	a.currentProperty = prop.Name.Value
	a.symbols = NewEnclosedSymbolTable(oldSymbols)
	a.bindClassPropertyExprScope(classType, propInfo.IsClassProperty)
	a.bindPropertyIndexParams(prop)

	defer func() {
		a.symbols = oldSymbols
		a.currentClass = savedClass
		a.inClassMethod = savedInClassMethod
		a.inPropertyExpr = savedInPropertyExpr
		a.currentProperty = savedCurrentProperty
	}()

	// Bind the implicit `Value` parameter (the value being assigned).
	a.symbols.DefineParameter("Value", propInfo.Type, prop.Token.Pos, false)

	// A bare named constant instruction is parsed before name resolution. It
	// is not an assignment, unlike an explicit K := Value instruction.
	if assignment, ok := prop.WriteStmt.(*ast.AssignmentStatement); ok && assignment.Token.Type == token.LPAREN {
		if name, named := assignment.Target.(*ast.Identifier); named {
			if symbol, found := a.symbols.Resolve(name.Value); found && symbol.IsConst {
				expression := assignment.Target
				if prop.WriteSourceExpression != nil {
					expression = prop.WriteSourceExpression
				}
				prop.WriteStmt = &ast.ExpressionStatement{BaseNode: assignment.BaseNode, Expression: expression}
			}
		}
	}
	mark := len(a.structuredErrors)
	previousMark := a.propertyTermMark
	a.propertyTermMark = &mark
	a.analyzeStatement(prop.WriteStmt)
	a.propertyTermMark = previousMark
	_, null := prop.WriteStmt.(*ast.EmptyStatement)
	if expression, ok := prop.WriteStmt.(*ast.ExpressionStatement); ok {
		_, call := expression.Expression.(*ast.CallExpression)
		null = !call && a.isConstantInstruction(expression.Expression)
	}
	if null {
		a.warnNullPropertyWriter(prop.WriteStmt)
	}

	propInfo.WriteKind = types.PropAccessExpression
	propInfo.WriteOwner = classType.Name
	propInfo.WriteExpr = prop.WriteStmt
	if expression, ok := prop.WriteStmt.(*ast.ExpressionStatement); ok && null {
		// Keep the source instruction and successful inner brackets in the AST;
		// only the executable declaration view is a null instruction.
		propInfo.WriteExpr = &ast.EmptyStatement{BaseNode: expression.BaseNode}
	}
}

// bindPropertyIndexParams binds an indexed property's index parameters into the
// current scope so read/write expressions can reference them (e.g. read (F[i])).
func (a *Analyzer) bindPropertyIndexParams(prop *ast.PropertyDecl) {
	for _, param := range prop.IndexParams {
		if param.Type == nil {
			continue
		}
		paramType, err := a.resolveType(getTypeExpressionName(param.Type))
		if err != nil {
			continue
		}
		a.symbols.DefineParameter(param.Name.Value, paramType, param.Name.Token.Pos, false)
	}
}

// bindClassPropertyExprScope binds the members visible to a property read/write
// expression into the current analysis scope. Class properties see class
// variables (own and inherited); instance properties additionally see instance
// fields. This mirrors class/instance method-body scope setup so identifiers in
// the expression resolve without a live method frame.
func (a *Analyzer) bindClassPropertyExprScope(classType *types.ClassType, isClassProperty bool) {
	if classType == nil {
		return
	}

	if !isClassProperty {
		for fieldName, fieldType := range classType.Fields {
			a.symbols.DefineClassField(fieldName, fieldType, classType)
		}
		if classType.Parent != nil {
			// Inherited private fields are deliberately left out of scope by
			// addParentFieldsToScope, and only private fields are ever hinted,
			// so parent bindings need no usage attribution.
			a.addParentFieldsToScope(classType.Parent)
		}
	}

	// A bare constant in a writer is a discarded instruction, not a target.
	for name, typ := range classType.ConstantTypes {
		if typ != nil {
			a.symbols.DefineConst(name, typ, classType.Constants[name], token.Position{})
		}
	}

	// ClassVars is keyed by normalized name; bind the declared casing so a use
	// spelled as declared does not trip the case-mismatch hint.
	for classVarName, classVarType := range classType.ClassVars {
		a.symbols.Define(classType.DeclaredClassVarName(classVarName), classVarType, token.Position{})
	}
	if classType.Parent != nil {
		a.addParentClassVarsToScope(classType.Parent)
	}
}

// getConstantType looks up a constant in a class or its ancestors.
func (a *Analyzer) getConstantType(classType *types.ClassType, constantName string) (types.Type, bool) {
	if classType == nil {
		return nil, false
	}

	// Search for the constant in this class and ancestors
	current := classType
	for current != nil {
		// Case-insensitive constant lookup
		for existingName, constType := range current.ConstantTypes {
			if pkgident.Equal(existingName, constantName) {
				return constType, true
			}
		}
		current = current.Parent
	}

	return nil, false
}

// propertyMethodOwner locates the class whose method signature was selected
// by GetMethod. Other surviving overloads must not contribute its class flags.
func propertyMethodOwner(class *types.ClassType, name string, signature *types.FunctionType) *types.ClassType {
	for current := class; current != nil; current = current.Parent {
		if current.Methods[pkgident.Normalize(name)] == signature {
			return current
		}
	}
	return class
}

// warnNullPropertyWriter reports only an instruction classified as null. Its
// statement token carries the accessor's opening parenthesis, before comments.
func (a *Analyzer) warnNullPropertyWriter(stmt ast.Statement) {
	pos := stmt.Pos()
	a.addWarning("Property writer does nothing [line: %d, column: %d]", pos.Line, pos.Column)
}

// analyzePropertyDefault retains the constant as declaration metadata.
// It neither assigns the backing field nor selects the default indexer.
func (a *Analyzer) analyzePropertyDefault(prop *ast.PropertyDecl, info *types.PropertyInfo) {
	expr := prop.DefaultValue
	if expr == nil {
		return
	}
	mark := len(a.errors)
	actual := a.analyzeExpressionWithExpectedType(expr, info.Type)
	if actual == nil || a.errorsSince(mark) || !a.checkConstantType(expr, prop.DefaultValuePos, info.Type, actual) {
		return
	}
	value, err := a.evaluateConstant(expr)
	if err != nil {
		a.addStructuredError(NewGenericError(expr.Pos(), "Constant expression expected"))
		return
	}
	info.DefaultValue = value
	info.HasDefaultValue = true
}

// propertyClassVariable stops at a nearer instance field that hides an
// ancestor's class variable. Both accessors must select the same storage.
func propertyClassVariable(class *types.ClassType, name string) (types.Type, *types.ClassType) {
	key := pkgident.Normalize(name)
	for current := class; current != nil; current = current.Parent {
		if typ, ok := current.ClassVars[key]; ok {
			return typ, current
		}
		for field := range current.Fields {
			if pkgident.Equal(field, name) {
				return nil, nil
			}
		}
	}
	return nil, nil
}
