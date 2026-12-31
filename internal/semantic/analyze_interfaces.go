package semantic

import (
	"fmt"
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ============================================================================
// Interface Analysis
// ============================================================================

// analyzeInterfaceDecl analyzes an interface declaration
func (a *Analyzer) analyzeInterfaceDecl(decl *ast.InterfaceDecl) {
	interfaceName := decl.Name.Value
	defer a.recordDeclaredType(decl, interfaceName)

	// Complete a forward in place so earlier type references retain its identity.
	pos := decl.HeaderPos
	if !pos.IsValid() {
		pos = decl.Pos()
	}
	var interfaceType *types.InterfaceType
	if a.hasType(interfaceName) {
		interfaceType = a.getInterfaceType(interfaceName)
		switch {
		case interfaceType == nil:
			a.addError("%s", errors.FormatNameAlreadyExists(interfaceName, pos.Line, pos.Column))
			return
		case !interfaceType.ForwardPos.IsValid():
			a.addStructuredError(NewInterfaceError(pos, fmt.Sprintf(`Interface "%s" already defined`, interfaceType.Name)))
			return
		case decl.IsForward:
			a.addStructuredError(NewInterfaceError(pos, fmt.Sprintf(`There is already a forward declaration of the "%s" interface`, interfaceType.Name)))
			return
		}
	}

	// Resolve parent interface if specified
	var parentInterface *types.InterfaceType
	if decl.Parent != nil {
		parentInterface = a.resolveAncestryInterface(decl.Parent, decl)
		if parentInterface == nil {
			return
		}
	}

	// Register only after checking ancestry, before checking self-referencing methods.
	if interfaceType == nil {
		interfaceType = types.NewInterfaceType(interfaceName)
		a.registerTypeWithPos(interfaceName, interfaceType, decl.Token.Pos)
	}
	if decl.IsForward {
		interfaceType.ForwardPos = pos
		a.forwardTypes = append(a.forwardTypes, interfaceType)
		return
	}
	interfaceType.ForwardPos = token.Position{}
	interfaceType.Parent = parentInterface

	// Set external flag and name if specified
	if decl.IsExternal {
		interfaceType.IsExternal = true
		interfaceType.ExternalName = decl.ExternalName
	}

	// Analyze each method in the interface
	for _, method := range decl.Methods {
		a.analyzeInterfaceMethodDecl(method, interfaceType)
	}

	// Analyze each property in the interface
	for _, property := range decl.Properties {
		a.analyzeInterfacePropertyDecl(property, interfaceType)
	}
}

// analyzeInterfaceMethodDecl analyzes an interface method declaration
func (a *Analyzer) analyzeInterfaceMethodDecl(method *ast.InterfaceMethodDecl, iface *types.InterfaceType) {
	methodName := method.Name.Value

	// Build parameter types list
	var paramTypes []types.Type
	for _, param := range method.Parameters {
		paramType, err := a.resolveTypeExpression(param.Type)
		if err != nil {
			if isRefusedTypeExpression(param.Type) {
				return
			}
			name, ok := param.Type.(*ast.TypeAnnotation)
			if !ok || name.InlineType != nil || len(name.TypeArgs) != 0 {
				a.addError("unknown parameter type '%s' in interface method '%s' at %s",
					getTypeExpressionName(param.Type), methodName, method.Token.Pos.String())
				return
			}
			a.addStructuredError(NewUnknownNameError(name.Pos(), name.Name))
			// Retain the method and its arity for subsequent accessor checks.
			paramType = types.VARIANT
		}
		paramTypes = append(paramTypes, paramType)
	}

	// Determine return type
	var returnType types.Type = types.VOID
	if method.ReturnType != nil {
		var err error
		returnType, err = a.resolveType(getTypeExpressionName(method.ReturnType))
		if err != nil {
			a.addError("unknown return type '%s' in interface method '%s' at %s",
				getTypeExpressionName(method.ReturnType), methodName, method.Token.Pos.String())
			return
		}
	}

	// Create function type for this interface method
	funcType := types.NewFunctionType(paramTypes, returnType)
	funcType.Name = methodName
	a.setMemberParameterMetadata(funcType, method.Parameters, nil)

	// Check for duplicate method (case-insensitive)
	methodKey := ident.Normalize(methodName)

	// Check if method already exists in this interface
	if _, exists := iface.Methods[methodKey]; exists {
		a.addStructuredError(NewInterfaceError(method.Name.Pos(), fmt.Sprintf(`There is already a method with name "%s"`, methodName)))
		return
	}

	// Check if method exists in parent interface (inherited methods cannot be redeclared)
	if iface.Parent != nil {
		parentMethods := types.GetAllInterfaceMethods(iface.Parent)
		if _, exists := parentMethods[methodKey]; exists {
			a.addError("%s", errors.FormatNameAlreadyExists(methodName, method.Token.Pos.Line, method.Token.Pos.Column))
			return
		}
	}

	// Add method to interface
	iface.Methods[methodKey] = funcType
	iface.MethodOrder = append(iface.MethodOrder, methodKey)
	if iface.MethodDeclNames == nil {
		iface.MethodDeclNames = make(map[string]string)
	}
	iface.MethodDeclNames[methodKey] = methodName
}

// analyzeInterfacePropertyDecl analyzes a property declared on an interface and
// registers its PropertyInfo. Interface property accessors (method names or
// inline expressions) reference members that are validated against the
// implementing class, so only the declared property type and access kinds are
// recorded here; the expression accessors are executed at runtime against the
// underlying object.
func (a *Analyzer) analyzeInterfacePropertyDecl(prop *ast.PropertyDecl, iface *types.InterfaceType) {
	if prop == nil || prop.Name == nil {
		return
	}
	propName := prop.Name.Value
	propKey := ident.Normalize(propName)

	if _, exists := iface.Properties[propKey]; exists {
		a.addError("%s", errors.FormatNameAlreadyExists(propName, prop.Token.Pos.Line, prop.Token.Pos.Column))
		return
	}

	if prop.Type == nil {
		a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
			"property '"+propName+"' missing type annotation in interface '"+iface.Name+"'"))
		return
	}
	propType, err := a.resolveTypeExpression(prop.Type)
	if err != nil {
		a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
			"unknown type '"+getTypeExpressionName(prop.Type)+"' for property '"+propName+"' in interface '"+iface.Name+"'"))
		return
	}

	propInfo := &types.PropertyInfo{
		Name:            propName,
		Type:            propType,
		IsIndexed:       len(prop.IndexParams) > 0,
		IsDefault:       prop.IsDefault,
		IsClassProperty: prop.IsClassProperty,
	}

	// Record read access kind.
	if prop.ReadSpec != nil {
		if id, ok := prop.ReadSpec.(*ast.Identifier); ok {
			propInfo.ReadSpec = id.Value
			propInfo.ReadKind = types.PropAccessMethod
		} else {
			propInfo.ReadKind = types.PropAccessExpression
			propInfo.ReadExpr = prop.ReadSpec
		}
	} else {
		propInfo.ReadKind = types.PropAccessNone
	}

	// Record write access kind.
	switch {
	case prop.WriteSpec != nil:
		// A bare write specifier must be a field or method name; parenthesized
		// expression setters arrive via WriteStmt instead. Reject other shapes
		// rather than silently degrading the property to read-only.
		id, ok := prop.WriteSpec.(*ast.Identifier)
		if !ok {
			a.addStructuredError(NewPropertyDeclarationError(prop.Token.Pos,
				"property '"+propName+"' write specifier must be a field or method name in interface '"+iface.Name+"'"))
			return
		}
		propInfo.WriteSpec = id.Value
		propInfo.WriteKind = types.PropAccessMethod
	case prop.WriteStmt != nil:
		propInfo.WriteKind = types.PropAccessExpression
		propInfo.WriteExpr = prop.WriteStmt
	default:
		propInfo.WriteKind = types.PropAccessNone
	}

	if !a.resolveInterfacePropertyIndices(prop, propInfo) {
		return
	}
	a.validateInterfacePropertyAccessors(prop, propInfo, iface)
	a.analyzePropertyDefault(prop, propInfo)
	a.validateInterfaceDefaultProperty(prop, propInfo, iface)

	iface.Properties[propKey] = propInfo
}

func (a *Analyzer) ancestorInterface(name *ast.Identifier) *types.InterfaceType {
	if iface, ok := a.boundAncestor(name).(*types.InterfaceType); ok {
		return iface
	}
	return a.getInterfaceType(name.Value)
}

// resolveAncestryInterface checks an implemented interface or an interface's
// parent before any member checks, including when a later parser stop interrupted the body.
func (a *Analyzer) resolveAncestryInterface(ifaceIdent *ast.Identifier, decl ast.Statement) *types.InterfaceType {
	ifaceName := ifaceIdent.Value
	ifaceType := a.ancestorInterface(ifaceIdent)
	if ifaceType != nil {
		if ifaceType.ForwardPos.IsValid() {
			a.addStructuredError(NewInterfaceError(ifaceIdent.Pos(), fmt.Sprintf(`Interface "%s" isn't defined completely`, ifaceType.Name)))
			return nil
		}
		return ifaceType
	}
	if typ, err := a.resolveType(ifaceName); err == nil && typ != nil {
		// The first entry can name a class or an interface. ReadClass
		// diagnoses a non-ancestor there as an invalid base class.
		if class, ok := decl.(*ast.ClassDecl); ok && class.Parent == nil && len(class.Interfaces) > 0 && class.Interfaces[0] == ifaceIdent {
			a.addStructuredError(NewInheritanceError(ifaceIdent.Pos(), fmt.Sprintf(`"%s" is not a class`, semanticTypeNameForDiagnostic(typ))))
			return nil
		}
		a.addStructuredError(&SemanticError{
			Type:     ErrorInterface,
			Message:  `"` + ifaceName + `" is not an interface`,
			Pos:      ifaceIdent.Token.Pos,
			Severity: SeverityError,
		})
	} else if _, parent := decl.(*ast.InterfaceDecl); parent {
		a.addError("parent interface '%s' not found at %s", ifaceName, decl.Pos().String())
	} else {
		a.addStructuredError(NewUnknownNameError(ifaceIdent.Pos(), ifaceName))
	}
	return nil
}

// validateInterfaceImplementation validates that a class implements all required interface methods
func (a *Analyzer) validateInterfaceImplementation(classType *types.ClassType, decl *ast.ClassDecl) {
	// For each interface declared on the class
	for _, ifaceIdent := range decl.Interfaces {
		// The ancestry name was checked before member analysis. Completion
		// checks only consume successfully resolved interfaces here.
		ifaceType := a.ancestorInterface(ifaceIdent)
		if ifaceType == nil || ifaceType.ForwardPos.IsValid() || slices.Contains(classType.Interfaces, ifaceType) {
			continue
		}

		if missing := a.missingInterfaceMethod(classType, ifaceType); missing != "" {
			a.addStructuredError(NewInterfaceError(ifaceIdent.Pos(),
				fmt.Sprintf(`Missing matching method "%s" for interface "%s"`, missing, ifaceType.Name)))
			continue
		}
		classType.Interfaces = append(classType.Interfaces, ifaceType)
	}
}

// missingInterfaceMethod follows TClassSymbol.AddInterface: check the derived
// interface first and stop at the first unmatched method in declaration order.
func (a *Analyzer) missingInterfaceMethod(classType *types.ClassType, iface *types.InterfaceType) string {
	for current := iface; current != nil; current = current.Parent {
		names := current.MethodOrder
		if len(names) != len(current.Methods) {
			// Hand-built interfaces may have no source declaration order.
			names = slices.Sorted(maps.Keys(current.Methods))
		}
		for _, methodName := range names {
			match := a.interfaceImplementation(classType, methodName, current.Methods[methodName])
			if match == nil {
				if declared := current.MethodDeclNames[methodName]; declared != "" {
					return declared
				}
				return methodName
			}
			// IsInterfaced belongs to the matched declaration, not its name.
			delete(a.unusedPrivateMethods, match)
		}
	}
	return ""
}

// DuckTypedMatchingMethod searches the implementing class at cvPrivate
// and its ancestors at cvPublic, including every same-name overload.
func (a *Analyzer) interfaceImplementation(class *types.ClassType, name string, signature *types.FunctionType) *types.MethodInfo {
	for owner := class; owner != nil; owner = owner.Parent {
		for _, method := range owner.GetMethodOverloads(name) {
			if owner != class && method.Visibility < int(ast.VisibilityPublic) {
				continue
			}
			if a.methodSignaturesMatch(method.Signature, signature) {
				return method
			}
		}
	}
	return nil
}
