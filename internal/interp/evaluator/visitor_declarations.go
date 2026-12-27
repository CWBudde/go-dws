package evaluator

import (
	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	interptypes "github.com/cwbudde/go-dws/internal/interp/types"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Visitor methods for declaration AST nodes (functions, classes, interfaces, types, etc.).

// VisitFunctionDecl evaluates a function declaration.
// Global functions are registered in TypeSystem.FunctionRegistry.
// Method implementations (node.ClassName != nil) are delegated to shell-owned
// declaration/bootstrap registration.
func (e *Evaluator) VisitFunctionDecl(node *ast.FunctionDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil function declaration")
	}

	e.bindRoutineEnv(node.Body, ctx.Env(), ctx)

	// Method implementations require ClassInfo internals (VMT rebuild, etc.)
	if node.ClassName != nil {
		typeName := node.ClassName.Value

		if classInfoAny := e.lookupVisibleClass(typeName, ctx); classInfoAny != nil {
			if classInfo, ok := classInfoAny.(classDeclarationInfo); ok {
				classInfo.RegisterMethodImplementation(node, e.typeSystem.AllClasses())
				e.resolveClassCallableTypes(classInfo.GetMetadata(), node, ctx)
				return &runtime.NilValue{}
			}
			return e.newError(node, "type '%s' not found for method '%s'", typeName, node.Name.Value)
		}

		if recordInfoAny := e.typeSystem.LookupRecord(typeName); recordInfoAny != nil {
			e.registerRecordMethodImplementation(recordInfoAny, node)
			return &runtime.NilValue{}
		}

		if helperInfo := e.lookupMutableHelper(typeName); helperInfo != nil {
			// Each user helper is backed by exactly one runtime instance
			// (VisitHelperDecl reuses the semantic-transfer instance), so the
			// implementation only needs to be bound once.
			e.registerHelperMethodImplementation(helperInfo, node)
			return &runtime.NilValue{}
		}

		return e.newError(node, "type '%s' not found for method '%s'", typeName, node.Name.Value)
	}

	if node.IsHelper {
		return e.registerFunctionHelper(node, ctx)
	}
	node = e.forwardDefaultRuntimeView(node)

	// Nested function declaration (executing inside another function's body):
	// keep it scoped to the enclosing call instead of leaking it into the
	// global registry, where it would permanently shadow same-signature
	// outer functions.
	if ctx.GetCallStack().Depth() > 0 {
		e.defineLocalFunction(node, ctx)
		return &runtime.NilValue{}
	}

	// Register global function in the canonical function registry.
	e.typeSystem.RegisterFunctionOrReplace(node.Name.Value, node)

	return &runtime.NilValue{}
}

// bindRoutineEnv associates a body with its declaration scope. A body cloned
// from a unit template is already bound to that unit.
func (e *Evaluator) bindRoutineEnv(body *ast.BlockStatement, env *runtime.Environment, ctx *ExecutionContext) {
	if !e.typeSystem.HasUnitMethodScope(body) {
		ctx.BindUnitEnv(body, env)
	}
}

// forwardDefaultRuntimeView restores defaults from the selected forward
// without changing the source declaration, its parameters or its printed header.
func (e *Evaluator) forwardDefaultRuntimeView(node *ast.FunctionDecl) *ast.FunctionDecl {
	info := e.SemanticInfo()
	if info == nil {
		return node
	}
	signature, ok := info.GetResolvedType(node).(*types.FunctionType)
	if !ok {
		return node
	}
	return declarationWithDefaults(node, signature)
}

func declarationWithDefaults(node *ast.FunctionDecl, signature *types.FunctionType) *ast.FunctionDecl {
	if len(signature.DefaultValues) != len(node.Parameters) {
		return node
	}
	var view *ast.FunctionDecl
	for i, parameter := range node.Parameters {
		defaultValue, expression := signature.DefaultValues[i].(ast.Expression)
		if parameter.DefaultValue != nil || !expression || defaultValue == nil {
			continue
		}
		if view == nil {
			copyDecl := *node
			copyDecl.Parameters = append([]*ast.Parameter(nil), node.Parameters...)
			view = &copyDecl
		}
		copyParameter := *parameter
		copyParameter.DefaultValue = defaultValue
		view.Parameters[i] = &copyParameter
	}
	if view != nil {
		return view
	}
	return node
}

func (e *Evaluator) lookupMutableHelper(name string) *runtime.MutableHelperInfo {
	for _, helpers := range e.typeSystem.AllHelpers() {
		for _, helper := range helpers {
			if helper != nil && ident.Equal(helper.Name, name) {
				return helper
			}
		}
	}
	return nil
}

// registerHelperOnce registers helperInfo under typeName unless this exact
// instance is already registered there (e.g. by the semantic-transfer path,
// or by a previous evaluation of the same declaration). RegisterHelper
// appends, so an unconditional call would duplicate the entry.
func (e *Evaluator) registerHelperOnce(typeName string, helperInfo *runtime.MutableHelperInfo) {
	for _, existing := range e.typeSystem.LookupHelpers(typeName) {
		if existing == helperInfo {
			return
		}
	}
	e.typeSystem.RegisterHelper(typeName, helperInfo)
}

// helperTargetTypesMatch reports whether two helper target types refer to the
// same type. Beyond structural equality it compares class/interface names
// case-insensitively: DWScript identifiers are case-insensitive, but
// ClassType/InterfaceType Equals compares names case-sensitively, and the
// semantic-transfer instance carries the canonical declared name while the
// evaluator resolves the annotation's spelling (e.g. "tfoo" vs "TFoo").
func helperTargetTypesMatch(a, b types.Type) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	if a.Equals(b) {
		return true
	}
	switch at := a.(type) {
	case *types.ClassType:
		if bt, ok := b.(*types.ClassType); ok {
			return ident.Equal(at.Name, bt.Name)
		}
	case *types.InterfaceType:
		if bt, ok := b.(*types.InterfaceType); ok {
			return ident.Equal(at.Name, bt.Name)
		}
	}
	return false
}

// containsFunctionDecl reports whether decls contains decl (pointer identity).
func containsFunctionDecl(decls []*ast.FunctionDecl, decl *ast.FunctionDecl) bool {
	for _, d := range decls {
		if d == decl {
			return true
		}
	}
	return false
}

func (e *Evaluator) registerHelperMethodImplementation(helperInfo *runtime.MutableHelperInfo, node *ast.FunctionDecl) {
	if helperInfo == nil || node == nil {
		return
	}

	methodName := ident.Normalize(node.Name.Value)
	overloads := helperInfo.MethodOverloads[methodName]
	for idx, candidate := range overloads {
		if helperDeclSignaturesEqual(candidate, node) {
			// Directives belong to the declaration and need not be repeated on
			// an out-of-line body. Preserve them without changing the parsed AST.
			implementation := *node
			implementation.IsStatic = candidate.IsStatic || node.IsStatic
			// A body can omit the declaration's defaults. Preserve its own
			// parameter names and attach defaults only to the runtime view.
			implementation.Parameters = append([]*ast.Parameter(nil), node.Parameters...)
			for i, param := range candidate.Parameters {
				if param.DefaultValue == nil {
					continue
				}
				p := *node.Parameters[i]
				p.DefaultValue = param.DefaultValue
				implementation.Parameters[i] = &p
			}
			node = &implementation
			overloads[idx] = node
			helperInfo.MethodOverloads[methodName] = overloads
			helperInfo.Methods[methodName] = node
			return
		}
	}

	helperInfo.Methods[methodName] = node
	helperInfo.MethodOverloads[methodName] = append(overloads, node)
}

func helperDeclSignaturesEqual(left, right *ast.FunctionDecl) bool {
	if left == nil || right == nil {
		return false
	}
	if len(left.Parameters) != len(right.Parameters) {
		return false
	}
	for i := range left.Parameters {
		if !typeAnnotationsEqual(left.Parameters[i].Type, right.Parameters[i].Type) {
			return false
		}
	}
	return typeAnnotationsEqual(left.ReturnType, right.ReturnType)
}

func typeAnnotationsEqual(left, right ast.TypeExpression) bool {
	if left == nil || right == nil {
		return left == right
	}
	return ident.Equal(left.String(), right.String())
}

// Returns fully qualified class name (e.g., "Outer.Inner" for nested classes).
func (e *Evaluator) fullClassNameFromDecl(cd *ast.ClassDecl) string {
	if cd.EnclosingClass != nil && cd.EnclosingClass.Value != "" {
		return cd.EnclosingClass.Value + "." + cd.Name.Value
	}
	return cd.Name.Value
}

type classDeclarationInfo interface {
	runtime.IClassInfo
	GetMetadata() *runtime.ClassMetadata
	IsPartialClass() bool
	SetPartialClass(isPartial bool)
	IsForwardClass() bool
	SetForwardClass(isForward bool)
	SetAbstractClass(isAbstract bool)
	SetExternalClass(isExternal bool, externalName string)
	DefineCurrentClassMarker(env *runtime.Environment)
	HasNoParentClass() bool
	SetParentClass(parent any)
	AddImplementedInterface(iface any, ifaceName string)
	AddConstantValue(constDecl *ast.ConstDecl, value Value)
	ConstantValuesCopy() map[string]Value
	InheritConstantValuesFrom(parent any)
	AddNestedClassRef(nestedName string, nestedClass any)
	AddFieldDeclaration(fieldDecl *ast.FieldDecl, fieldType types.Type)
	AddClassVarValue(name string, value Value)
	AddMethodDeclaration(method *ast.FunctionDecl, className string, registry *runtime.MethodRegistry) bool
	InheritDestructorMetadataIfMissing()
	SynthesizeImplicitDefaultConstructor()
	SetPropertyInfo(name string, propInfo *types.PropertyInfo)
	DeterminePropertyAccessKind(specName string) types.PropAccessKind
	InheritParentPropertyInfos()
	RegisterOperatorBinding(operatorSymbol, bindingName string, operandTypes []types.Type) error
	BuildVirtualMethodTableDirect()
	RegisterInTypeSystem(ts any, parentName string)
	DefineInEnv(env *runtime.Environment)
	RegisterMethodImplementation(fn *ast.FunctionDecl, allClasses map[string]interptypes.ClassInfo)
}

// VisitClassDecl evaluates a class declaration.
// Handles: partial classes, inheritance, interfaces, methods, properties, operators, VMT.
func (e *Evaluator) VisitClassDecl(node *ast.ClassDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil class declaration")
	}

	className := e.fullClassNameFromDecl(node)

	// Handle partial class merging or create new class
	var classInfo classDeclarationInfo
	registryKey := classRegistryKey(ctx.Env().PrivateUnit(), className)
	existingClass := e.typeSystem.LookupClass(registryKey)

	// Forward declaration ("type TFoo = class;"): register a bare placeholder so
	// the name resolves as a type, then let the later full definition complete it.
	if node.IsForward {
		if existingClass != nil {
			// Already declared (forward or full) — nothing more to do.
			return &runtime.NilValue{}
		}
		rawClassInfo, err := e.typeSystem.NewClassInfo(className)
		if err != nil {
			return e.newError(node, "internal error: %s", err.Error())
		}
		ci, ok := rawClassInfo.(classDeclarationInfo)
		if !ok {
			return e.newError(node, "internal error: invalid class type for '%s'", className)
		}
		ci.SetForwardClass(true)
		e.typeSystem.RegisterClassWithParent(registryKey, ci, "")
		ci.DefineInEnv(ctx.Env())
		return &runtime.NilValue{}
	}

	if existingClass != nil {
		ci, ok := existingClass.(classDeclarationInfo)
		if !ok {
			return e.newError(node, "internal error: invalid class type for '%s'", className)
		}

		switch {
		case ci.IsForwardClass():
			// Completing a forward-declared class: reuse the placeholder and let
			// the code below populate its parent, members, and VMT.
			ci.SetForwardClass(false)
			classInfo = ci
		case ci.IsPartialClass():
			classInfo = ci
		default:
			return e.newError(node, "class '%s' already declared", genericname.Display(className))
		}
	} else {
		rawClassInfo, err := e.typeSystem.NewClassInfo(className)
		if err != nil {
			return e.newError(node, "internal error: %s", err.Error())
		}
		ci, ok := rawClassInfo.(classDeclarationInfo)
		if !ok {
			return e.newError(node, "internal error: invalid class type for '%s'", className)
		}
		classInfo = ci
	}

	// Set class flags
	if node.IsPartial {
		classInfo.SetPartialClass(true)
	}
	if node.IsAbstract {
		classInfo.SetAbstractClass(true)
	}
	if node.IsExternal {
		classInfo.SetExternalClass(true, node.ExternalName)
	}

	resolvedClass, checkedClass := e.resolvedSemanticType(node).(*types.ClassType)
	if concrete, ok := classInfo.(*runtime.ClassInfo); ok && checkedClass {
		concrete.SetResolvedType(resolvedClass)
	}

	// Setup temporary environment for nested class context
	tempEnv := runtime.NewEnclosedEnvironment(ctx.Env())
	classInfo.DefineCurrentClassMarker(tempEnv)
	savedEnv := ctx.Env()
	ctx.SetEnv(tempEnv)
	defer ctx.SetEnv(savedEnv)

	// Resolve inheritance (explicit parent or implicit TObject)
	parentClass, parentClassName, parentErr := e.resolveParentClass(node, className, ctx)
	if parentErr != nil {
		return parentErr
	}

	// A partial continuation that names an ancestor must name the one already set.
	if node.Parent != nil && !classInfo.HasNoParentClass() {
		if concrete, ok := classInfo.(*runtime.ClassInfo); ok {
			if existing := concrete.GetParent(); existing != nil && !ident.Equal(existing.GetName(), parentClassName) {
				return e.newError(node, "partial class '%s' has conflicting parent classes", className)
			}
		}
	}

	// Set parent reference and inherit members
	if parentClass != nil && classInfo.HasNoParentClass() {
		classInfo.SetParentClass(parentClass)
	}

	// Process implemented interfaces
	if errValue := e.attachImplementedInterfaces(node, classInfo, ctx); errValue != nil {
		return errValue
	}

	// Evaluate class constants (sequentially to allow dependencies)
	classConstValues := classInfo.ConstantValuesCopy()
	if classConstValues == nil {
		classConstValues = make(map[string]Value)
	}

	evalWithClassConsts := func(expr ast.Expression) Value {
		savedEnv := ctx.Env()
		tempEnv := runtime.NewEnclosedEnvironment(savedEnv)
		for name, val := range classConstValues {
			tempEnv.Define(name, val)
		}
		ctx.SetEnv(tempEnv)
		defer ctx.SetEnv(savedEnv)
		return e.Eval(expr, ctx)
	}

	for _, constDecl := range node.Constants {
		if constDecl == nil {
			continue
		}
		constVal := evalWithClassConsts(constDecl.Value)
		if isError(constVal) {
			return constVal
		}
		constVal = e.retainValueForBinding(constVal, ctx)
		classConstValues[constDecl.Name.Value] = constVal
		classInfo.AddConstantValue(constDecl, constVal)
	}

	// Inherit parent constants for field initializers
	if parentClass != nil {
		classInfo.InheritConstantValuesFrom(parentClass)
	}

	// Refresh constants after inheritance
	classConstValues = classInfo.ConstantValuesCopy()
	if classConstValues == nil {
		classConstValues = make(map[string]Value)
	}

	// Process nested types before fields so they can be referenced
	for _, nested := range node.NestedTypes {
		switch n := nested.(type) {
		case *ast.ClassDecl:
			if n.EnclosingClass == nil {
				n.EnclosingClass = &ast.Identifier{
					BaseNode: ast.BaseNode{Token: node.Name.Token},
					Value:    className,
				}
			}
			if result := e.Eval(n, ctx); isError(result) {
				return result
			}
			if nestedInfo := e.typeSystem.LookupClass(e.fullClassNameFromDecl(n)); nestedInfo != nil {
				classInfo.AddNestedClassRef(n.Name.Value, nestedInfo)
			}
		default:
			if result := e.Eval(n, ctx); isError(result) {
				return result
			}
		}
	}

	// Process fields and class variables
	// Register method declarations first: class variable initializers can take
	// the address of a method written later in the class body.
	for _, method := range node.Methods {
		e.bindRoutineEnv(method.Body, savedEnv, ctx)
		if !classInfo.AddMethodDeclaration(method, className, e.EngineState().MethodRegistry) {
			return e.newError(method, "failed to add method '%s' to class '%s'", method.Name.Value, className)
		}
	}
	for _, field := range node.Fields {
		fieldName := field.Name.Value
		var fieldType types.Type
		var cachedInit Value

		switch {
		case field.Type != nil:
			var err error
			typeName := field.Type.String()
			fieldType, err = e.ResolveTypeFromAnnotation(field.Type, ctx)
			if err != nil || fieldType == nil {
				// Self-referential field (Field : TTest inside TTest): the
				// class is still being declared, so name resolution fails.
				if ident.Equal(typeName, className) {
					fieldType = types.NewClassType(className, nil)
				} else {
					return e.newError(node, "unknown or invalid type for field '%s' in class '%s'", fieldName, className)
				}
			}
		case field.InitValue != nil:
			initVal := evalWithClassConsts(field.InitValue)
			if isError(initVal) {
				return initVal
			}
			cachedInit = initVal
			fieldType = e.getValueType(initVal)
			if fieldType == nil {
				return e.newError(node, "cannot infer type for field '%s' in class '%s'", fieldName, className)
			}
		default:
			return e.newError(node, "field '%s' in class '%s' must have either a type or initializer", fieldName, className)
		}

		if field.IsClassVar {
			var varValue Value
			if cachedInit != nil {
				varValue = cachedInit
			} else if field.InitValue != nil {
				varValue = evalWithClassConsts(field.InitValue)
				if isError(varValue) {
					return varValue
				}
			} else {
				varValue = e.GetDefaultValue(fieldType, ctx)
			}

			if _, ok := types.GetUnderlyingType(fieldType).(*types.InterfaceType); ok {
				varValue, _ = e.TryImplicitConversion(varValue, fieldType, ctx)
			}
			classInfo.AddClassVarValue(fieldName, runtime.CopyValue(varValue))
			ctx.OwnStaticField(classInfo.GetClassVarsMap(), fieldName)
			continue
		}

		classInfo.AddFieldDeclaration(field, fieldType)
	}

	// Resolve callable types once field types are available.
	for _, method := range node.Methods {
		e.resolveClassCallableTypes(classInfo.GetMetadata(), method, ctx)
	}

	// Process explicit constructor
	if node.Constructor != nil {
		if !classInfo.AddMethodDeclaration(node.Constructor, className, e.EngineState().MethodRegistry) {
			return e.newError(node.Constructor, "failed to add constructor to class '%s'", className)
		}
		e.resolveClassCallableTypes(classInfo.GetMetadata(), node.Constructor, ctx)
	}

	// Inherit destructor from parent if missing
	classInfo.InheritDestructorMetadataIfMissing()

	// Synthesize default constructor if any constructor uses 'overload'
	classInfo.SynthesizeImplicitDefaultConstructor()

	// Register properties (after fields/methods so they can reference them)
	for _, propDecl := range node.Properties {
		if propDecl == nil {
			continue
		}
		// A bare promotion `property Prop;` carries no type/accessors of its own;
		// InheritParentPropertyInfos (below) copies the parent property down.
		if propDecl.IsPromotion {
			continue
		}
		propInfo := e.convertPropertyDecl(classInfo, propDecl, ctx)
		if propInfo == nil {
			return e.newError(propDecl, "failed to add property '%s' to class '%s'", propDecl.Name.Value, className)
		}
		// Keep the declaration selected during checking. A scalar property
		// can use class storage on just one side, even without a class directive.
		checked, hasBinding := resolvedClass.GetProperty(propInfo.Name)
		if hasBinding && checked.HasIndexValue {
			propInfo.HasIndexValue = true
			propInfo.IndexValue = checked.IndexValue
			propInfo.IndexValueType = checked.IndexValueType
		}
		if hasBinding && !propInfo.IsIndexed {
			propInfo.ClassReader, propInfo.ClassWriter = checked.ClassReader, checked.ClassWriter
			propInfo.ReadOwner, propInfo.WriteOwner = checked.ReadOwner, checked.WriteOwner
			propInfo.ReadStorage = checked.ReadStorage
			if checked.ClassReader {
				propInfo.ReadKind = checked.ReadKind
			}
			if checked.ClassWriter {
				propInfo.WriteKind = checked.WriteKind
			}
		}
		classInfo.SetPropertyInfo(propDecl.Name.Value, propInfo)
	}

	// Inherit parent properties
	classInfo.InheritParentPropertyInfos()

	// Register class operators
	for _, opDecl := range node.Operators {
		if opDecl == nil {
			continue
		}
		if opDecl.Binding == nil {
			return e.newError(opDecl, "class operator '%s' missing binding", opDecl.OperatorSymbol)
		}

		operandTypes := make([]types.Type, 0, len(opDecl.OperandTypes))
		for _, operand := range opDecl.OperandTypes {
			resolvedType, err := e.ResolveTypeFromAnnotation(operand, ctx)
			if err != nil || resolvedType == nil {
				if ident.Equal(operand.String(), className) {
					resolvedType = types.NewClassType(className, nil)
				} else {
					return e.newError(opDecl, "unknown operator operand type '%s'", operand.String())
				}
			}
			operandTypes = append(operandTypes, resolvedType)
		}

		if err := classInfo.RegisterOperatorBinding(opDecl.OperatorSymbol, opDecl.Binding.Value, operandTypes); err != nil {
			return e.newError(opDecl, "%s", err.Error())
		}
	}

	// Build VMT and register in TypeSystem
	classInfo.BuildVirtualMethodTableDirect()
	e.typeSystem.RegisterClassWithParent(registryKey, classInfo, parentClassName)
	classInfo.DefineInEnv(savedEnv)

	return &runtime.NilValue{}
}

// VisitInterfaceDecl evaluates an interface declaration.
// Creates InterfaceInfo, resolves parent, registers methods/properties.
func (e *Evaluator) VisitInterfaceDecl(node *ast.InterfaceDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil interface declaration")
	}

	interfaceName := node.Name.Value
	interfaceInfo := runtime.NewMutableInterfaceInfo(interfaceName)
	if resolved, ok := e.resolvedSemanticType(node).(*types.InterfaceType); ok {
		// Values declared between a forward and its definition already point
		// at the registered metadata. Populate that same object on completion.
		if prior := e.typeSystem.LookupInterface(interfaceName); !node.IsForward && prior != nil && prior.Type == resolved {
			interfaceInfo = prior
		}
		interfaceInfo.Type = resolved
	}

	// Resolve parent interface
	if node.Parent != nil {
		parentName := node.Parent.Value
		parentInterface := e.lookupAncestorInterface(node.Parent, ctx)

		if parentInterface == nil {
			return e.newError(node.Parent, "parent interface '%s' not found", parentName)
		}

		interfaceInfo.Parent = parentInterface
		if e.resolvedSemanticType(node) == nil {
			interfaceInfo.Type.Parent = parentInterface.GetInterfaceType()
		}

		if e.hasCircularInterfaceInheritance(interfaceInfo) {
			return e.newError(node.Parent,
				"circular inheritance detected in interface '%s'", node.Name.Value)
		}
	}

	interfaceInfo.DeclarationEnv = ctx.Env()

	// Convert interface methods to FunctionDecl (no body)
	for _, methodDecl := range node.Methods {
		funcDecl := &ast.FunctionDecl{
			BaseNode: ast.BaseNode{
				Token: methodDecl.Token,
			},
			Name:       methodDecl.Name,
			Parameters: methodDecl.Parameters,
			ReturnType: methodDecl.ReturnType,
			Body:       nil,
		}

		interfaceInfo.Methods[ident.Normalize(methodDecl.Name.Value)] = funcDecl
	}

	// Register interface properties
	for _, propDecl := range node.Properties {
		if propDecl == nil {
			continue
		}
		propInfo := e.convertPropertyDecl(nil, propDecl, ctx)
		if propInfo != nil {
			interfaceInfo.Properties[ident.Normalize(propDecl.Name.Value)] = propInfo
		}
	}

	e.typeSystem.RegisterInterface(interfaceName, interfaceInfo)

	return &runtime.NilValue{}
}

// Converts AST property declaration to PropertyInfo for runtime access.
// Used by interface, class, and record evaluation.
// indexParamNames returns the declared index parameter names of an indexed
// property, in declaration order, for expression-based accessors to bind.
func indexParamNames(params []*ast.Parameter) []string {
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

func (e *Evaluator) convertPropertyDecl(classInfo classDeclarationInfo, propDecl *ast.PropertyDecl, ctx *ExecutionContext) *types.PropertyInfo {
	propType, err := e.ResolveTypeFromAnnotation(propDecl.Type, ctx)
	if err != nil || propType == nil {
		propType = types.NIL
	}

	propInfo := &types.PropertyInfo{
		Name:            propDecl.Name.Value,
		Type:            propType,
		IsIndexed:       len(propDecl.IndexParams) > 0,
		IsDefault:       propDecl.IsDefault,
		IsClassProperty: propDecl.IsClassProperty,
		IsReintroduce:   propDecl.IsReintroduce,
		ExternalName:    propDecl.ExternalName,
		IndexParamNames: indexParamNames(propDecl.IndexParams),
		IndexParamModes: indexParamModes(propDecl.IndexParams),
	}

	// Extract index value if present
	if propDecl.IndexValue != nil {
		if val, ok := ast.ExtractIntegerLiteral(propDecl.IndexValue); ok {
			propInfo.HasIndexValue = true
			propInfo.IndexValue = val
			propInfo.IndexValueType = types.INTEGER
		}
	}

	// Determine read access (field, method, or expression)
	if propDecl.ReadSpec != nil {
		if ident, ok := propDecl.ReadSpec.(*ast.Identifier); ok {
			propInfo.ReadSpec = ident.Value
			if classInfo == nil {
				propInfo.ReadKind = types.PropAccessMethod
			} else {
				// Match interpreter behavior: read specs on classes are treated as
				// field-like first, with runtime fallback to constant/class-var/method.
				propInfo.ReadKind = types.PropAccessField
			}
		} else {
			propInfo.ReadKind = types.PropAccessExpression
			propInfo.ReadSpec = propDecl.ReadSpec.String()
			propInfo.ReadExpr = propDecl.ReadSpec
		}
	} else {
		propInfo.ReadKind = types.PropAccessNone
	}

	if propDecl.WriteSpec != nil {
		if ident, ok := propDecl.WriteSpec.(*ast.Identifier); ok {
			propInfo.WriteSpec = ident.Value
			propInfo.WriteKind = e.determinePropertyAccessKind(classInfo, ident.Value)
		} else {
			// A non-identifier write specifier is an lvalue, not an accessor name:
			// `write (FBase.Prop)` is shorthand for `write (FBase.Prop := Value)`.
			propInfo.WriteKind = types.PropAccessExpression
			propInfo.WriteSpec = propDecl.WriteSpec.String()
			propInfo.WriteExpr = writeSpecAssignment(propDecl.WriteSpec)
		}
	} else if propDecl.WriteStmt != nil {
		propInfo.WriteKind = types.PropAccessExpression
		propInfo.WriteExpr = propDecl.WriteStmt
	} else {
		propInfo.WriteKind = types.PropAccessNone
	}

	// A property may use a previously declared property as its accessor. Carry
	// the selected accessor through to runtime, where the original property
	// name would otherwise be mistaken for a field or method.
	if classInfo != nil {
		readSource, hasReadSource := propDecl.ReadSpec.(*ast.Identifier)
		writeSource, hasWriteSource := propDecl.WriteSpec.(*ast.Identifier)
		readResolved, writeResolved := false, false
		metadata := classInfo.GetMetadata()
		for metadata != nil {
			for name, referenced := range metadata.Properties {
				if referenced == nil || ident.Equal(name, propInfo.Name) {
					continue
				}
				if hasReadSource && !readResolved && ident.Equal(name, readSource.Value) {
					propInfo.ReadKind, propInfo.ReadSpec, propInfo.ReadExpr = referenced.ReadKind, referenced.ReadSpec, referenced.ReadExpr
					readResolved = true
				}
				if hasWriteSource && !writeResolved && ident.Equal(name, writeSource.Value) {
					propInfo.WriteKind, propInfo.WriteSpec, propInfo.WriteExpr = referenced.WriteKind, referenced.WriteSpec, referenced.WriteExpr
					writeResolved = true
				}
			}
			metadata = metadata.Parent
		}
	}

	return propInfo
}

func indexParamModes(params []*ast.Parameter) []types.PropertyIndexMode {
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

// writeSpecAssignment turns an lvalue write specifier into the assignment it is
// shorthand for. DWScript lets a property name its target directly —
// `property P : Integer write (FBase.Q)` means `write (FBase.Q := Value)` — so the
// setter is stored in the same expression form as an explicit write statement, with
// the implicit `Value` as the assigned expression.
func writeSpecAssignment(writeSpec ast.Expression) ast.Statement {
	target := writeSpec
	if grouped, ok := target.(*ast.GroupedExpression); ok {
		target = grouped.Expression
	}
	pos := writeSpec.Pos()
	return &ast.AssignmentStatement{
		BaseNode: ast.BaseNode{Token: token.Token{Type: token.ASSIGN, Literal: ":=", Pos: pos}},
		Target:   target,
		Operator: token.ASSIGN,
		Value: &ast.Identifier{
			BaseNode: ast.BaseNode{Token: token.Token{Type: token.IDENT, Literal: "Value", Pos: pos}},
			Value:    "Value",
		},
	}
}

func (e *Evaluator) determinePropertyAccessKind(classInfo classDeclarationInfo, specName string) types.PropAccessKind {
	if classInfo == nil {
		return types.PropAccessMethod
	}
	return classInfo.DeterminePropertyAccessKind(specName)
}

// Checks for circular interface inheritance to prevent infinite loops.
func (e *Evaluator) hasCircularInterfaceInheritance(iface *runtime.MutableInterfaceInfo) bool {
	seen := make(map[string]bool)
	current := iface

	for current != nil {
		normalizedName := ident.Normalize(current.Name)
		if seen[normalizedName] {
			return true
		}
		seen[normalizedName] = true
		current = current.Parent
	}

	return false
}

// VisitOperatorDecl evaluates operator overloading declarations.
// Handles global operators and conversion operators.
// Class operators are handled during class declaration evaluation.
func (e *Evaluator) VisitOperatorDecl(node *ast.OperatorDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil operator declaration")
	}

	// Class operators handled during class declaration
	if node.Kind == ast.OperatorKindClass {
		return &runtime.NilValue{}
	}

	if node.Binding == nil {
		return e.newError(node, "operator '%s' missing binding", node.OperatorSymbol)
	}

	operandTypes := make([]types.Type, len(node.OperandTypes))
	for index, operand := range node.OperandTypes {
		resolved, err := e.ResolveTypeFromAnnotation(operand, ctx)
		if err != nil {
			return e.newError(node, "unknown operator operand type '%s'", operand.String())
		}
		operandTypes[index] = resolved
	}

	// Handle conversion operators (implicit/explicit)
	if node.Kind == ast.OperatorKindConversion {
		if len(operandTypes) != 1 {
			return e.newError(node, "conversion operator '%s' requires exactly one operand", node.OperatorSymbol)
		}
		if node.ReturnType == nil {
			return e.newError(node, "conversion operator '%s' requires a return type", node.OperatorSymbol)
		}

		targetType, err := e.ResolveTypeFromAnnotation(node.ReturnType, ctx)
		if err != nil {
			return e.newError(node, "unknown conversion target type '%s'", node.ReturnType.String())
		}
		entry := &interptypes.ConversionEntry{
			From:        operandTypes[0],
			To:          targetType,
			BindingName: ident.Normalize(node.Binding.Value),
			Implicit:    ident.Equal(node.OperatorSymbol, "implicit"),
		}

		if err := e.typeSystem.Conversions().Register(entry); err != nil {
			return e.newError(node, "conversion from %s to %s already defined", operandTypes[0], targetType)
		}
		return &runtime.NilValue{}
	}

	// Register global operator
	entry := &interptypes.OperatorEntry{
		Operator:        node.OperatorSymbol,
		OperandTypes:    operandTypes,
		BindingName:     ident.Normalize(node.Binding.Value),
		BindingOverload: node.BindingOverload,
	}
	if node.BindingHelper != nil {
		entry.BindingHelper = node.BindingHelper.Value
		if binding, ok := e.overloadBinding(node); ok {
			entry.BindingOverload = binding.HelperIndex
		}
	}

	if err := e.typeSystem.Operators().Register(entry); err != nil {
		return e.newError(node, "operator '%s' already defined for operand types (%s)", node.OperatorSymbol, types.FormatTypeList(operandTypes))
	}

	return &runtime.NilValue{}
}

// VisitEnumDecl evaluates an enum declaration.
// Calculates ordinal values, validates flags (powers of 2), registers in TypeSystem.
func (e *Evaluator) VisitEnumDecl(node *ast.EnumDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil enum declaration")
	}

	enumName := node.Name.Value
	enumValues := make(map[string]int)
	orderedNames := make([]string, 0, len(node.Values))

	// Calculate ordinal values
	currentOrdinal := 0
	flagBitPosition := 0

	for _, enumValue := range node.Values {
		valueName := enumValue.Name
		var ordinalValue int

		if enumValue.ValueExpr != nil {
			val := e.Eval(enumValue.ValueExpr, ctx)
			if isError(val) {
				return e.newError(node, "enum '%s' value '%s': %v", enumName, valueName, val)
			}

			var errVal Value
			ordinalValue, errVal = e.extractEnumOrdinal(val, enumName, valueName, node, ctx)
			if errVal != nil {
				return errVal
			}

			if node.Flags {
				// Validate power of 2 for flags
				if ordinalValue <= 0 || (ordinalValue&(ordinalValue-1)) != 0 {
					return e.newError(node, "enum '%s' value '%s' (%d) must be a power of 2 for flags enum",
						enumName, valueName, ordinalValue)
				}
				// Update bit position
				for bitPos := 0; bitPos < 64; bitPos++ {
					if (1 << bitPos) == ordinalValue {
						flagBitPosition = bitPos + 1
						break
					}
				}
			} else {
				currentOrdinal = ordinalValue + 1
			}
		} else if enumValue.Value != nil {
			ordinalValue = *enumValue.Value
			if node.Flags {
				// Validate power of 2 for flags
				if ordinalValue <= 0 || (ordinalValue&(ordinalValue-1)) != 0 {
					return e.newError(node, "enum '%s' value '%s' (%d) must be a power of 2 for flags enum",
						enumName, valueName, ordinalValue)
				}
				// Update bit position
				for bitPos := 0; bitPos < 64; bitPos++ {
					if (1 << bitPos) == ordinalValue {
						flagBitPosition = bitPos + 1
						break
					}
				}
			} else {
				currentOrdinal = ordinalValue + 1
			}
		} else {
			// Implicit value
			if node.Flags {
				ordinalValue = 1 << flagBitPosition
				flagBitPosition++
			} else {
				ordinalValue = currentOrdinal
				currentOrdinal++
			}
		}

		enumValues[valueName] = ordinalValue
		orderedNames = append(orderedNames, valueName)
	}

	// Create enum type
	var enumType *types.EnumType
	if node.Scoped || node.Flags {
		enumType = types.NewScopedEnumType(enumName, enumValues, orderedNames, node.Flags)
	} else {
		enumType = types.NewEnumType(enumName, enumValues, orderedNames)
	}

	if resolved, ok := e.resolvedSemanticType(node).(*types.EnumType); ok {
		enumType = resolved
	}

	// Register enum values in environment (skip for scoped enums)
	if !node.Scoped {
		for valueName, ordinalValue := range enumValues {
			enumVal := &runtime.EnumValue{
				EnumType:     enumType,
				TypeName:     enumName,
				ValueName:    valueName,
				OrdinalValue: ordinalValue,
			}
			ctx.Env().Define(valueName, enumVal)
		}
	}

	// Register enum type metadata
	enumTypeKey := "__enum_type_" + ident.Normalize(enumName)
	enumTypeValue := runtime.NewEnumTypeValue(enumType)
	ctx.Env().Define(enumTypeKey, enumTypeValue)
	e.typeSystem.RegisterEnumType(enumName, enumTypeValue)

	// Register type name as TypeMetaValue for High(TColor), Low(TColor), etc.
	typeMetaValue := &runtime.TypeMetaValue{
		TypeInfo: enumType,
		TypeName: enumName,
	}
	ctx.Env().Define(enumName, typeMetaValue)

	return &runtime.NilValue{}
}

// extractEnumOrdinal coerces a value produced by an enum ValueExpr into an ordinal integer.
func (e *Evaluator) extractEnumOrdinal(val Value, enumName, valueName string, node ast.Node, ctx *ExecutionContext) (int, Value) {
	val = e.UnwrapVariant(val)

	switch v := val.(type) {
	case *runtime.IntegerValue:
		return int(v.Value), nil
	case *runtime.EnumValue:
		return v.OrdinalValue, nil
	case *runtime.BooleanValue:
		if v.Value {
			return 1, nil
		}
		return 0, nil
	case *runtime.StringValue:
		runes := []rune(v.Value)
		if len(runes) == 0 {
			return 0, e.newError(node, "enum '%s' value '%s': empty string not valid for enum value", enumName, valueName)
		}
		if len(runes) > 1 {
			return 0, e.newError(node, "enum '%s' value '%s': string '%s' must be a single character", enumName, valueName, v.Value)
		}
		return int(runes[0]), nil
	case *runtime.SubrangeValue:
		return v.GetValue(), nil
	}

	if converted, ok := e.TryImplicitConversion(val, types.INTEGER, ctx); ok {
		if isError(converted) {
			return 0, converted
		}
		return e.extractEnumOrdinal(converted, enumName, valueName, node, ctx)
	}

	return 0, e.newError(node, "enum '%s' value '%s': value of type %s is not an ordinal type", enumName, valueName, val.Type())
}

// VisitRecordDecl evaluates a record declaration.
// Handles fields, methods, constants, class vars, and properties.
func (e *Evaluator) VisitRecordDecl(node *ast.RecordDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil record declaration")
	}

	recordName := node.Name.Value
	fields := make(map[string]types.Type)
	fieldDecls := make(map[string]*ast.FieldDecl)
	recordType := types.NewRecordType(recordName, fields)
	recordTypeKey := "__record_type_" + ident.Normalize(recordName)
	recordTypeValue := &RecordTypeValue{
		RecordType:           recordType,
		FieldDecls:           fieldDecls,
		Methods:              make(map[string]*ast.FunctionDecl),
		StaticMethods:        make(map[string]*ast.FunctionDecl),
		ClassMethods:         make(map[string]*ast.FunctionDecl),
		ClassMethodOverloads: make(map[string][]*ast.FunctionDecl),
		MethodOverloads:      make(map[string][]*ast.FunctionDecl),
		Constants:            make(map[string]Value),
		ClassVars:            make(map[string]Value),
	}
	ctx.Env().Define(recordTypeKey, recordTypeValue)
	ctx.Env().Define(recordName, recordTypeValue)
	e.typeSystem.RegisterRecord(recordName, recordTypeValue)

	// Process fields with type inference support
	for _, field := range node.Fields {
		fieldName := field.Name.Value
		var fieldType types.Type

		if field.Type != nil {
			var err error
			fieldType, err = e.ResolveTypeFromAnnotation(field.Type, ctx)
			if err != nil || fieldType == nil {
				return e.newError(node, "unknown or invalid type for field '%s' in record '%s'", fieldName, recordName)
			}
		} else if field.InitValue != nil {
			initValue := e.Eval(field.InitValue, ctx)
			if isError(initValue) {
				return initValue
			}
			fieldType = e.getValueType(initValue)
			if fieldType == nil {
				return e.newError(node, "cannot infer type for field '%s' in record '%s'", fieldName, recordName)
			}
		} else {
			return e.newError(node, "field '%s' in record '%s' must have either a type or initializer", fieldName, recordName)
		}

		recordType.AddField(fieldName, fieldType, field.InitValue != nil)
		recordType.SetFieldVisibility(fieldName, int(field.Visibility))
		fieldDecls[ident.Normalize(fieldName)] = field
	}

	// Separate instance and static methods
	methods := make(map[string]*ast.FunctionDecl)
	staticMethods := make(map[string]*ast.FunctionDecl)
	methodOverloads := make(map[string][]*ast.FunctionDecl)
	staticMethodOverloads := make(map[string][]*ast.FunctionDecl)
	for _, method := range node.Methods {
		e.bindRoutineEnv(method.Body, ctx.Env(), ctx)
		methodKey := ident.Normalize(method.Name.Value)
		if method.IsClassMethod {
			if _, exists := staticMethods[methodKey]; !exists {
				staticMethods[methodKey] = method
			}
			staticMethodOverloads[methodKey] = append(staticMethodOverloads[methodKey], method)
		} else {
			if _, exists := methods[methodKey]; !exists {
				methods[methodKey] = method
			}
			methodOverloads[methodKey] = append(methodOverloads[methodKey], method)
		}
	}

	// Setup temporary environment for constant evaluation (to allow dependencies)
	savedEnv := ctx.Env()
	tempEnv := runtime.NewEnclosedEnvironment(savedEnv)
	ctx.SetEnv(tempEnv)
	defer ctx.SetEnv(savedEnv)

	// Evaluate record constants
	constants := make(map[string]Value)
	for _, constant := range node.Constants {
		constName := constant.Name.Value
		constValue := e.Eval(constant.Value, ctx)
		if isError(constValue) {
			return constValue
		}
		// Define in temp env so subsequent constants/class vars can see it
		constValue = e.retainValueForBinding(constValue, ctx)
		tempEnv.Define(constName, constValue)
		constants[ident.Normalize(constName)] = constValue
	}

	// Initialize class variables
	classVars := make(map[string]Value)
	for _, classVar := range node.ClassVars {
		varName := classVar.Name.Value
		var varValue Value
		var varType types.Type
		if classVar.Type != nil {
			var err error
			varType, err = e.ResolveTypeFromAnnotation(classVar.Type, ctx)
			if err != nil || varType == nil {
				return e.newError(node, "unknown type for class variable '%s' in record '%s'", varName, recordName)
			}
		}

		if classVar.InitValue != nil {
			varValue = e.Eval(classVar.InitValue, ctx)
			if isError(varValue) {
				return varValue
			}
			if _, ok := types.GetUnderlyingType(varType).(*types.InterfaceType); ok {
				varValue, _ = e.TryImplicitConversion(varValue, varType, ctx)
			}
		} else {
			varValue = e.GetDefaultValue(varType, ctx)
		}

		key := ident.Normalize(varName)
		classVars[key] = runtime.CopyValue(varValue)
		ctx.OwnStaticField(classVars, key)
	}

	// Process properties
	for _, prop := range node.Properties {
		propName := prop.Name.Value
		propNameLower := ident.Normalize(propName)

		propType, err := e.ResolveTypeFromAnnotation(prop.Type, ctx)
		if err != nil || propType == nil {
			return e.newError(node, "unknown type for property '%s' in record '%s'", propName, recordName)
		}

		indexTypes, err := e.resolveRecordPropertyIndexParamTypes(prop.IndexParams, ctx)
		if err != nil {
			return e.newError(node, "%s", err)
		}
		propInfo := &types.RecordPropertyInfo{
			Name:       propName,
			Type:       propType,
			ReadField:  prop.ReadField,
			WriteField: prop.WriteField,
			IsDefault:  prop.IsDefault,
			IsIndexed:  len(prop.IndexParams) > 0,

			IndexParamTypes: indexTypes,
			IndexParamNames: indexParamNames(prop.IndexParams),
			IndexParamModes: indexParamModes(prop.IndexParams),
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

		recordType.Properties[propNameLower] = propInfo
	}

	// Runtime declaration maps remain mutable; the analyzed type is shared read-only.
	if resolved, ok := e.resolvedSemanticType(node).(*types.RecordType); ok {
		recordType = resolved
		recordTypeValue.RecordType = resolved
	}

	// Build metadata and create record type value
	metadata := e.buildRecordMetadata(recordName, recordType, methods, staticMethods, methodOverloads, staticMethodOverloads, constants, classVars, ctx)
	metadata.DeclarationEnv = tempEnv

	recordTypeValue.FieldDecls = fieldDecls
	recordTypeValue.Metadata = metadata
	recordTypeValue.Methods = methods
	recordTypeValue.StaticMethods = staticMethods
	recordTypeValue.ClassMethods = make(map[string]*ast.FunctionDecl)
	recordTypeValue.ClassMethodOverloads = staticMethodOverloads
	recordTypeValue.MethodOverloads = methodOverloads
	recordTypeValue.Constants = constants
	recordTypeValue.ClassVars = classVars

	// Initialize ClassMethods with StaticMethods
	for k, v := range staticMethods {
		recordTypeValue.ClassMethods[k] = v
	}

	// Register in environment and TypeSystem
	// Use savedEnv because ctx.Env() is currently tempEnv which will be discarded
	// Register record type under two keys:
	// 1. Internal key (recordTypeKey = "__record_type_" + normalized name) for legacy/compatibility lookup
	// 2. Plain record name for direct user access to the type
	savedEnv.Define(recordTypeKey, recordTypeValue)
	savedEnv.Define(recordName, recordTypeValue)
	e.typeSystem.RegisterRecord(recordName, recordTypeValue)

	return &runtime.NilValue{}
}

// VisitHelperDecl evaluates a helper declaration (type extension).
// Handles helper/record helper, parent inheritance, methods/properties.
func (e *Evaluator) VisitHelperDecl(node *ast.HelperDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return &runtime.NilValue{}
	}

	// Resolve target type
	targetType, err := e.ResolveTypeFromAnnotation(node.ForType, ctx)
	if err != nil {
		return e.newError(node, "unknown target type '%s' for helper '%s'",
			node.ForType.String(), node.Name.Value)
	}

	// Reuse the instance already registered under this helper's name (created
	// by TransferHelpersFromSemanticAnalysis when the engine transfers semantic
	// helpers) so each user helper is backed by exactly ONE
	// *runtime.MutableHelperInfo. Creating a second instance here would leave
	// two copies in the slice-valued helper registry, making first-match
	// lookups depend on map iteration order.
	helperInfo := e.lookupMutableHelper(node.Name.Value)
	if helperInfo != nil && helperInfo.TargetType != nil && !helperTargetTypesMatch(helperInfo.TargetType, targetType) {
		// Same name but different target type: treat as a distinct helper.
		helperInfo = nil
	}
	if helperInfo == nil {
		helperInfo = runtime.NewMutableHelperInfo(node.Name.Value, targetType, node.IsRecordHelper)
	} else {
		helperInfo.TargetType = targetType
		helperInfo.IsRecordHelper = node.IsRecordHelper
	}
	helperInfo.UnitName = ctx.CurrentUnit()
	helperInfo.IsClassHelper = node.IsClassHelper
	helperInfo.IsStrict = node.IsStrict

	// Resolve parent helper
	if node.ParentHelper != nil {
		parentHelperName := node.ParentHelper.Value

		foundParent := e.lookupMutableHelper(parentHelperName)
		if foundParent == nil {
			return e.newError(node.ParentHelper,
				"unknown parent helper '%s' for helper '%s'",
				parentHelperName, node.Name.Value)
		}

		if !helperTargetTypesMatch(foundParent.TargetType, targetType) {
			return e.newError(node.ParentHelper,
				"parent helper '%s' extends different type than child helper '%s'",
				parentHelperName, node.Name.Value)
		}

		helperInfo.ParentHelper = foundParent
	}

	// Register methods (idempotent: a reused instance already carries the same
	// declarations from the semantic-transfer path)
	for _, method := range node.Methods {
		ctx.BindUnitEnv(method.Body, ctx.Env())
		methodName := ident.Normalize(method.Name.Value)
		helperInfo.Methods[methodName] = method
		if !containsFunctionDecl(helperInfo.MethodOverloads[methodName], method) {
			helperInfo.MethodOverloads[methodName] = append(helperInfo.MethodOverloads[methodName], method)
		}
	}

	// Register properties
	for _, prop := range node.Properties {
		propType, propErr := e.ResolveTypeFromAnnotation(prop.Type, ctx)
		if propErr != nil {
			return e.newError(prop, "unknown type '%s' for property '%s'",
				prop.Type.String(), prop.Name.Value)
		}
		propInfo := &types.PropertyInfo{Name: prop.Name.Value, Type: propType, IsClassProperty: prop.IsClassProperty}
		if prop.ReadSpec != nil {
			if identExpr, ok := prop.ReadSpec.(*ast.Identifier); ok {
				propInfo.ReadKind = types.PropAccessMethod
				propInfo.ReadSpec = identExpr.Value
			} else {
				propInfo.ReadKind = types.PropAccessExpression
				propInfo.ReadSpec = prop.ReadSpec.String()
				propInfo.ReadExpr = prop.ReadSpec
			}
		}
		if prop.WriteSpec != nil {
			if identExpr, ok := prop.WriteSpec.(*ast.Identifier); ok {
				propInfo.WriteKind = types.PropAccessMethod
				propInfo.WriteSpec = identExpr.Value
			} else {
				propInfo.WriteKind = types.PropAccessExpression
				propInfo.WriteSpec = prop.WriteSpec.String()
				propInfo.WriteExpr = writeSpecAssignment(prop.WriteSpec)
			}
		} else if prop.WriteStmt != nil {
			propInfo.WriteKind = types.PropAccessExpression
			propInfo.WriteExpr = prop.WriteStmt
		}
		// Key by normalized name so this overwrites the spec-less entry a
		// reused semantic-transfer instance carries for the same property
		helperInfo.Properties[ident.Normalize(prop.Name.Value)] = propInfo
	}

	// Initialize class variables
	for _, classVar := range node.ClassVars {
		var (
			varType      types.Type
			initialValue runtime.Value
		)

		if classVar.Type != nil {
			resolvedType, err := e.ResolveTypeFromAnnotation(classVar.Type, ctx)
			if err != nil {
				return e.newError(classVar, "unknown type for class variable '%s'",
					classVar.Name.Value)
			}
			varType = resolvedType
		}

		if classVar.InitValue != nil {
			val := e.Eval(classVar.InitValue, ctx)
			if isError(val) {
				return val
			}
			initialValue = val

			// Infer type if not explicit
			if varType == nil {
				switch v := val.(type) {
				case *runtime.IntegerValue:
					varType = types.INTEGER
				case *runtime.FloatValue:
					varType = types.FLOAT
				case *runtime.StringValue:
					varType = types.STRING
				case *runtime.BooleanValue:
					varType = types.BOOLEAN
				case *runtime.ArrayValue:
					varType = v.ArrayType
				}
				if varType == nil {
					return e.newError(classVar, "cannot infer type for class variable '%s'",
						classVar.Name.Value)
				}
			}
		}

		if varType == nil {
			return e.newError(classVar, "unknown type for class variable '%s'",
				classVar.Name.Value)
		}

		if initialValue == nil {
			initialValue = e.GetDefaultValue(varType, ctx)
		}

		if _, ok := types.GetUnderlyingType(varType).(*types.InterfaceType); ok {
			initialValue, _ = e.TryImplicitConversion(initialValue, varType, ctx)
		}
		key := ident.Normalize(classVar.Name.Value)
		helperInfo.ClassVars[key] = runtime.CopyValue(initialValue)
		ctx.OwnStaticField(helperInfo.ClassVars, key)
	}

	// Evaluate class constants
	for _, classConst := range node.ClassConsts {
		// Typed record constants ((x:1; y:2)) need the record type context.
		previousRecordType := ctx.RecordTypeContext()
		var restoreRecordCtx bool
		if classConst.Type != nil {
			if resolved, err := e.ResolveTypeFromAnnotation(classConst.Type, ctx); err == nil {
				if recType, ok := types.GetUnderlyingType(resolved).(*types.RecordType); ok {
					ctx.SetRecordTypeContext(recType)
					restoreRecordCtx = true
				}
			}
		}
		constValue := e.Eval(classConst.Value, ctx)
		if restoreRecordCtx {
			ctx.SetRecordTypeContext(previousRecordType)
		}
		if isError(constValue) {
			return constValue
		}
		helperInfo.ClassConsts[ident.Normalize(classConst.Name.Value)] = e.retainValueForBinding(constValue, ctx)
	}

	// Resolve defaults against the declaring helper's constants, including
	// inherited ones, before looking up constants in its lexical scope.
	helperInfo.DeclarationEnv = runtime.NewEnclosedEnvironment(ctx.Env())
	for owner := helperInfo; owner != nil; owner = owner.ParentHelper {
		for name, value := range owner.ClassConsts {
			if _, found := helperInfo.DeclarationEnv.GetLocal(name); !found {
				helperInfo.DeclarationEnv.Define(name, value)
			}
		}
	}

	// Register helper in TypeSystem (skipping keys where this instance is
	// already present, e.g. from the semantic-transfer path)
	typeName := ident.Normalize(targetType.String())
	e.registerHelperOnce(typeName, helperInfo)
	declaredTypeName := ident.Normalize(node.ForType.String())
	if declaredTypeName != "" && declaredTypeName != typeName {
		e.registerHelperOnce(declaredTypeName, helperInfo)
	}

	// Also register by simple type name
	simpleTypeName := ident.Normalize(extractSimpleTypeName(targetType.String()))
	if simpleTypeName != typeName {
		e.registerHelperOnce(simpleTypeName, helperInfo)
	}

	// Expose helper name for static access (THelper.Member)
	ctx.Env().Define(node.Name.Value, &runtime.TypeMetaValue{
		TypeInfo: targetType,
		TypeName: targetType.String(),
	})

	return &runtime.NilValue{}
}

// VisitArrayDecl evaluates an array type declaration.
// Handles dynamic (array of T) and static (array[N..M] of T) arrays.
func (e *Evaluator) VisitArrayDecl(node *ast.ArrayDecl, ctx *ExecutionContext) Value {
	if node == nil {
		return e.newError(nil, "nil array declaration")
	}

	arrayName := node.Name.Value
	arrayTypeAnnotation := node.ArrayType
	if arrayTypeAnnotation == nil {
		return e.newError(node, "invalid array type declaration")
	}

	resolved, err := e.ResolveTypeFromAnnotation(arrayTypeAnnotation, ctx)
	if err != nil {
		return e.newError(node, "invalid array type: %v", err)
	}
	arrayType, ok := resolved.(*types.ArrayType)
	if !ok {
		return e.newError(node, "expected array type, got %s", resolved.String())
	}

	e.typeSystem.RegisterArrayType(arrayName, arrayType)
	ctx.Env().Define(arrayName, &runtime.TypeMetaValue{TypeInfo: arrayType, TypeName: arrayName})

	return &runtime.NilValue{}
}

// VisitSetDecl evaluates a set declaration.
func (e *Evaluator) VisitSetDecl(node *ast.SetDecl, ctx *ExecutionContext) Value {
	if node == nil || node.Name == nil {
		return e.newError(node, "invalid set declaration")
	}
	if node.ElementType == nil {
		return e.newError(node, "set '%s' missing element type", node.Name.Value)
	}

	// Register named set types in the runtime environment so later phases (var init,
	// empty set literals, etc.) can resolve them.
	elemType, err := e.ResolveTypeFromAnnotation(node.ElementType, ctx)
	if err != nil {
		return e.newError(node, "unknown set element type '%s'", node.ElementType.String())
	}

	setType := types.NewSetType(elemType)
	if resolved, ok := e.resolvedSemanticType(node).(*types.SetType); ok {
		setType = resolved
	}
	ctx.Env().Define("__set_type_"+ident.Normalize(node.Name.Value), &runtime.SetTypeValue{
		Name:    node.Name.Value,
		SetType: setType,
	})
	return nil
}
