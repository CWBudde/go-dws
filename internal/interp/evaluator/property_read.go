package evaluator

import (
	"fmt"
	"strconv"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func unwrapPropertyInfo(propInfo any) (*types.PropertyInfo, bool) {
	switch info := propInfo.(type) {
	case *types.PropertyInfo:
		return info, true
	case *runtime.PropertyInfo:
		if impl, ok := info.Impl.(*types.PropertyInfo); ok {
			return impl, true
		}
	case *runtime.PropertyDescriptor:
		if impl, ok := info.Impl.(*types.PropertyInfo); ok {
			return impl, true
		}
		if wrapped, ok := info.Impl.(*runtime.PropertyInfo); ok {
			if impl, ok := wrapped.Impl.(*types.PropertyInfo); ok {
				return impl, true
			}
		}
	}

	return nil, false
}

// executePropertyRead handles property getter execution for ObjectValue.ReadProperty callback.
//
// This method handles three property access kinds:
// - PropAccessField: Direct field access, class variable, constant, or method call
// - PropAccessMethod: Getter method call
// - PropAccessExpression: Expression evaluation with Self bound
//
// Method-based getters execute through evaluator-owned object method execution.
//
// Parameters:
//   - obj: The object to read the property from (implements ObjectValue)
//   - propInfo: The property metadata (*types.PropertyInfo passed as any)
//   - node: AST node for error reporting
//   - ctx: Execution context for environment and call stack
func (e *Evaluator) executePropertyRead(obj Value, propInfo any, node ast.Node, ctx *ExecutionContext) Value {
	// Type assert propInfo to *types.PropertyInfo
	pInfo, ok := unwrapPropertyInfo(propInfo)
	if !ok {
		return e.newError(node, "invalid property info type")
	}

	// Get ObjectValue interface for class lookups
	objVal, ok := obj.(ObjectValue)
	if !ok {
		return e.newError(node, "cannot read property from non-object value")
	}

	if pInfo.ClassReader && !pInfo.IsClassProperty {
		if class := e.classInfoForMethodSelf(obj); class != nil {
			return e.evalClassPropertyRead(class, pInfo, node, ctx)
		}
	}

	// Get property context for circular reference tracking
	propCtx := ctx.PropContext()

	// Check for circular property references. Track by PropertyInfo identity, not
	// name, so distinct same-named properties on different classes don't collide.
	propKey := fmt.Sprintf("%p", pInfo)
	for _, prop := range propCtx.PropertyChain {
		if prop == propKey {
			return e.newError(node, "circular property reference detected: %s", pInfo.Name)
		}
	}

	// Push property onto chain
	propCtx.PropertyChain = append(propCtx.PropertyChain, propKey)
	defer func() {
		// Pop property from chain when done
		if len(propCtx.PropertyChain) > 0 {
			propCtx.PropertyChain = propCtx.PropertyChain[:len(propCtx.PropertyChain)-1]
		}
	}()

	switch pInfo.ReadKind {
	case types.PropAccessField:
		return e.executeFieldBackedPropertyRead(obj, objVal, pInfo, node, ctx)

	case types.PropAccessMethod:
		return e.executeMethodBackedPropertyRead(obj, objVal, pInfo, node, ctx)

	case types.PropAccessExpression:
		return e.executeExpressionBackedPropertyRead(obj, pInfo, node, ctx)

	default:
		return e.newError(node, "property '%s' has no read access", pInfo.Name)
	}
}

func (e *Evaluator) executeRecordPropertyRead(record Value, propInfo *types.RecordPropertyInfo, node ast.Node, ctx *ExecutionContext) Value {
	if propInfo == nil {
		return e.newError(node, "invalid record property info")
	}

	recVal, ok := record.(*runtime.RecordValue)
	if !ok {
		return e.newError(node, "cannot read property from non-record value")
	}

	// Expression-based read: evaluate with Self and fields bound.
	if propInfo.ReadKind == types.PropAccessExpression && propInfo.ReadExpr != nil {
		return e.evalRecordExpression(recVal, propInfo, nil, nil, node, ctx)
	}

	if propInfo.ReadField == "" {
		return e.newError(node, "property '%s' is write-only", propInfo.Name)
	}

	if fieldValue, found := recVal.GetRecordField(propInfo.ReadField); found {
		return fieldValue
	}

	if methodDecl, found := recVal.GetRecordMethod(propInfo.ReadField); found {
		return e.callRecordMethod(recVal, methodDecl, []Value{}, node, ctx)
	}

	if recVal.RecordType != nil {
		if recordTypeRaw := e.typeSystem.LookupRecord(recVal.RecordType.Name); recordTypeRaw != nil {
			if value, found := readRecordTypePropertyValue(recordTypeRaw, propInfo); found {
				return value
			}
		}
	}

	return e.newError(node, "property '%s' read accessor '%s' not found in record '%s'",
		propInfo.Name, propInfo.ReadField, recVal.GetRecordTypeName())
}

// enterRecordPropertyExpr guards an expression-backed record property accessor
// against circular references. It pushes the property's identity onto the
// property chain (so nested reads/writes of the same property are detected) and
// returns a release function to pop it, or an error value if a cycle is found.
// Keyed by declaration and direction so a writer can call its getter.
func (e *Evaluator) enterRecordPropertyExpr(propInfo *types.RecordPropertyInfo, write bool, node ast.Node, ctx *ExecutionContext) (func(), Value) {
	propCtx := ctx.PropContext()
	propKey := fmt.Sprintf("%p/%t", propInfo, write)
	for _, prop := range propCtx.PropertyChain {
		if prop == propKey {
			return nil, e.newError(node, "circular property reference detected: %s", propInfo.Name)
		}
	}
	propCtx.PropertyChain = append(propCtx.PropertyChain, propKey)
	return func() {
		if len(propCtx.PropertyChain) > 0 {
			propCtx.PropertyChain = propCtx.PropertyChain[:len(propCtx.PropertyChain)-1]
		}
	}, nil
}

func readRecordTypePropertyValue(recordType *RecordTypeValue, propInfo *types.RecordPropertyInfo) (Value, bool) {
	if recordType == nil || propInfo == nil || propInfo.ReadField == "" {
		return nil, false
	}
	key := ident.Normalize(propInfo.ReadField)
	if value, found := recordType.ClassVars[key]; found {
		return value, true
	}
	if value, found := recordType.Constants[key]; found {
		return value, true
	}
	return nil, false
}

// executeFieldBackedPropertyRead handles PropAccessField property reads.
// At runtime, checks in order: class vars → constants → fields → methods
func (e *Evaluator) executeFieldBackedPropertyRead(obj Value, objVal ObjectValue, pInfo *types.PropertyInfo, node ast.Node, ctx *ExecutionContext) Value {
	// A selected field may shadow class storage with the same spelling.
	if pInfo.ReadStorage == types.PropStorageField {
		if value := getFieldWithStaticClass(objVal, pInfo.ReadSpec, pInfo.ReadOwner); value != nil {
			return value
		}
	}
	// 1. Try as a class variable (case-insensitive)
	if classVarValue, found := objVal.GetClassVar(pInfo.ReadSpec); found {
		return classVarValue
	}

	// 2. Try as a constant via class metadata provider
	// Note: ClassMetaProvider is implemented by ObjectInstance to access lazy-evaluated constants
	if classMetaVal, ok := obj.(ClassMetaProvider); ok {
		if constValue, found := classMetaVal.GetClassConstantBySpec(pInfo.ReadSpec); found {
			return constValue
		}
	}

	// 3. Try as an instance field
	if fieldValue := objVal.GetField(pInfo.ReadSpec); fieldValue != nil {
		// Field-backed properties with index directive are not allowed
		if pInfo.HasIndexValue {
			return e.newError(node, "property '%s' uses an index directive and cannot be field-backed", pInfo.Name)
		}
		return fieldValue
	}

	// 4. Not a field, class var, or constant - try as a getter method
	return e.executePropertyGetterMethod(obj, objVal, pInfo, node, ctx)
}

// executeMethodBackedPropertyRead handles PropAccessMethod property reads.
func (e *Evaluator) executeMethodBackedPropertyRead(obj Value, objVal ObjectValue, pInfo *types.PropertyInfo, node ast.Node, ctx *ExecutionContext) Value {
	// Indexed properties must be accessed with index syntax
	if pInfo.IsIndexed {
		return e.newError(node, "indexed property '%s' requires index arguments (e.g., obj.%s[index])", pInfo.Name, pInfo.Name)
	}

	return e.executePropertyGetterMethod(obj, objVal, pInfo, node, ctx)
}

// executePropertyGetterMethod executes a property getter method.
// Used by both PropAccessField (when falling through to method) and PropAccessMethod.
func (e *Evaluator) executePropertyGetterMethod(obj Value, objVal ObjectValue, pInfo *types.PropertyInfo, node ast.Node, ctx *ExecutionContext) Value {
	// Indexed properties must be accessed with index syntax
	if pInfo.IsIndexed {
		return e.newError(node, "indexed property '%s' requires index arguments (e.g., obj.%s[index])", pInfo.Name, pInfo.Name)
	}

	// Build implicit index directive arguments (if any)
	indexArgs, err := e.buildIndexDirectiveArgs(pInfo)
	if err != nil {
		return e.newError(node, "%s", err.Error())
	}

	// Look up the getter method via ObjectValue interface
	methodName := pInfo.ReadSpec

	// Check if method exists
	if !objVal.HasMethod(methodName) {
		return e.newError(node, "property '%s' read specifier '%s' not found as field, constant, class var, or method", pInfo.Name, pInfo.ReadSpec)
	}

	if len(indexArgs) > 0 {
		methodDecl := objVal.GetMethodDecl(methodName)
		if methodDecl == nil {
			return e.newError(node, "property '%s' getter method '%s' not found", pInfo.Name, methodName)
		}
		method := methodDecl
		if len(method.Parameters) != len(indexArgs) {
			return e.newError(node, "property '%s' getter method '%s' expects %d parameter(s), but index directive supplies %d",
				pInfo.Name, pInfo.ReadSpec, len(method.Parameters), len(indexArgs))
		}

		propCtx := ctx.PropContext()
		savedInGetter := propCtx.InPropertyGetter
		propCtx.InPropertyGetter = true
		defer func() {
			propCtx.InPropertyGetter = savedInGetter
		}()

		return e.executeObjectMethodDirect(obj, methodDecl, indexArgs, node, ctx)
	}

	// Set flag to indicate we're inside a property getter
	propCtx := ctx.PropContext()
	savedInGetter := propCtx.InPropertyGetter
	propCtx.InPropertyGetter = true
	defer func() {
		propCtx.InPropertyGetter = savedInGetter
	}()

	result, invoked := objVal.InvokeParameterlessMethod(methodName, func(methodDecl *runtime.MethodMetadata) Value {
		method := methodDecl

		// Verify parameter count matches index directive arguments
		if len(method.Parameters) != len(indexArgs) {
			return e.newError(node, "property '%s' getter method '%s' expects %d parameter(s), but index directive supplies %d",
				pInfo.Name, pInfo.ReadSpec, len(method.Parameters), len(indexArgs))
		}

		return e.executeObjectMethodDirect(obj, methodDecl, indexArgs, node, ctx)
	})

	if invoked {
		return result
	}

	// Method has parameters but no index directive - error
	return e.newError(node, "property '%s' getter method '%s' has parameters but no index directive", pInfo.Name, pInfo.ReadSpec)
}

// executeExpressionBackedPropertyRead handles PropAccessExpression property reads.
// Evaluates the property expression with Self bound to the object and fields accessible.
func (e *Evaluator) executeExpressionBackedPropertyRead(obj Value, pInfo *types.PropertyInfo, node ast.Node, ctx *ExecutionContext) Value {
	// Retrieve the AST expression from PropertyInfo
	if pInfo.ReadExpr == nil {
		return e.newError(node, "property '%s' has expression-based getter but no expression stored", pInfo.Name)
	}

	// Type-assert to ast.Expression
	exprNode, ok := pInfo.ReadExpr.(ast.Expression)
	if !ok {
		return e.newError(node, "property '%s' has invalid expression type", pInfo.Name)
	}

	// Unwrap GroupedExpression if present (parser wraps expressions in parentheses)
	if groupedExpr, ok := exprNode.(*ast.GroupedExpression); ok {
		exprNode = groupedExpr.Expression
	}

	// Create new environment with Self bound to object
	ctx.PushEnv()
	defer ctx.PopEnv()

	// Bind Self to the object instance
	e.DefineVar(ctx, "Self", obj)

	// Bind all object fields to environment so they can be accessed directly
	// This allows expressions like (FWidth * FHeight) to work
	if fieldBinder, ok := obj.(FieldBinder); ok {
		fieldBinder.BindFieldsToEnvironment(func(name string, value Value) {
			e.DefineVar(ctx, name, value)
		})
	}

	// Evaluate the expression
	return e.Eval(exprNode, ctx)
}

// buildIndexDirectiveArgs converts a property's index directive into runtime arguments.
// Helper for property getter methods with index directives.
func (e *Evaluator) buildIndexDirectiveArgs(propInfo *types.PropertyInfo) ([]Value, error) {
	if propInfo == nil || !propInfo.HasIndexValue {
		return nil, nil
	}

	typ := types.GetUnderlyingType(propInfo.IndexValueType)
	switch v := propInfo.IndexValue.(type) {
	case int64:
		if enum, ok := typ.(*types.EnumType); ok {
			return []Value{runtime.NewEnumValue(enum.Name, enum, v)}, nil
		}
		if typ == types.INTEGER {
			return []Value{&runtime.IntegerValue{Value: v}}, nil
		}
	case bool:
		if typ == types.BOOLEAN {
			return []Value{&runtime.BooleanValue{Value: v}}, nil
		}
	case string:
		if typ == types.STRING {
			return []Value{&runtime.StringValue{Value: v}}, nil
		}
	case float64:
		if typ == types.FLOAT {
			return []Value{&runtime.FloatValue{Value: v}}, nil
		}
	}
	return nil, fmt.Errorf("property '%s' has unsupported index directive", propInfo.Name)
}

// ClassMetaProvider is an optional interface for objects that can provide class constant lookup.
// This is used by field-backed property reads to check for class constants.
// ObjectInstance implements this interface to provide access to lazy-evaluated constants.
type ClassMetaProvider interface {
	Value
	// GetClassConstantBySpec looks up a class constant by name (the ReadSpec from PropertyInfo).
	// Returns the constant value and true if found, nil and false otherwise.
	// The implementation handles lazy evaluation of constant expressions.
	GetClassConstantBySpec(name string) (Value, bool)
}

// FieldBinder is an optional interface for objects that can bind their fields to an environment.
// This is used by expression-backed property reads to make fields directly accessible.
// ObjectInstance implements this interface to expose its fields map.
type FieldBinder interface {
	Value
	// BindFieldsToEnvironment calls the binder function for each field in the object.
	// This allows expression-backed properties to access fields like FWidth, FHeight directly.
	BindFieldsToEnvironment(binder func(name string, value Value))
}

// executeIndexedPropertyRead handles indexed property getter execution.
//
// This method handles indexed property access: obj.Property[index1, index2, ...]
// - Validates property has a method-backed getter (not field-backed)
// - Looks up the getter method via ObjectValue interface
// - Verifies parameter count matches provided indices
// - Executes the method with Self bound and index parameters via evaluator-owned dispatch
//
// Parameters:
//   - obj: The object to read the property from (implements ObjectValue)
//   - propInfo: The property metadata (*types.PropertyInfo passed as any)
//   - indices: The index values to pass to the getter method
//   - node: AST node for error reporting
//   - ctx: Execution context for environment and call stack
func (e *Evaluator) executeIndexedPropertyRead(obj Value, propInfo any, indices []Value, node ast.Node, ctx *ExecutionContext) Value {
	// Type assert propInfo to *types.PropertyInfo
	pInfo, ok := unwrapPropertyInfo(propInfo)
	if !ok {
		return e.newError(node, "invalid property info type")
	}

	// Get ObjectValue interface for method lookup
	objVal, ok := obj.(ObjectValue)
	if !ok {
		return e.newError(node, "cannot read indexed property from non-object value")
	}

	// Handle based on property access kind
	switch pInfo.ReadKind {
	case types.PropAccessField, types.PropAccessMethod:
		return e.executeIndexedPropertyGetterMethod(obj, objVal, pInfo, indices, node, ctx)

	case types.PropAccessExpression:
		return e.executeIndexedPropertyExpressionRead(obj, pInfo, indices, node, ctx)

	default:
		return e.newError(node, "indexed property '%s' has no read access", pInfo.Name)
	}
}

// executeIndexedPropertyExpressionRead evaluates an expression-based indexed
// property getter, e.g. `property Arr[i: Integer]: Integer read (F[i])`. It is
// executeExpressionBackedPropertyRead plus the index parameters bound by name,
// so the expression can reference them the way a getter method body would.
func (e *Evaluator) executeIndexedPropertyExpressionRead(obj Value, pInfo *types.PropertyInfo, indices []Value, node ast.Node, ctx *ExecutionContext) Value {
	if len(pInfo.IndexParamNames) != len(indices) {
		return e.newError(node, "indexed property '%s' expects %d index argument(s), got %d",
			pInfo.Name, len(pInfo.IndexParamNames), len(indices))
	}

	ctx.PushEnv()
	defer ctx.PopEnv()

	if errVal := e.bindIndexedPropertyReadScope(obj, pInfo.IndexParamNames, indices, ctx); errVal != nil {
		return errVal
	}

	exprNode, ok := pInfo.ReadExpr.(ast.Expression)
	if !ok {
		return e.newError(node, "property '%s' has invalid expression type", pInfo.Name)
	}
	if groupedExpr, ok := exprNode.(*ast.GroupedExpression); ok {
		exprNode = groupedExpr.Expression
	}

	return e.Eval(exprNode, ctx)
}

// bindIndexedPropertyReadScope binds Self, the receiver's fields, and the index
// parameters for an expression-based indexed property getter. The caller owns the
// pushed environment.
func (e *Evaluator) bindIndexedPropertyReadScope(obj Value, paramNames []string, indices []Value, ctx *ExecutionContext) Value {
	e.bindPropertyExprSelf(obj, ctx)

	if fieldBinder, ok := obj.(FieldBinder); ok {
		fieldBinder.BindFieldsToEnvironment(func(name string, value Value) {
			e.DefineVar(ctx, name, value)
		})
	}

	return e.bindIndexedPropertyParams(paramNames, indices, ctx)
}

// bindIndexedPropertyWriteScope binds Self and the index parameters for an
// expression-based indexed property setter. Unlike the read scope it deliberately
// does not copy the receiver's fields into the environment: a setter such as
// `write (F := Value)` must fall through to implicit-Self assignment, and a local
// binding named F would swallow the write instead. Bare reads of F still resolve
// through Self, exactly as they do in the non-indexed setter path.
func (e *Evaluator) bindIndexedPropertyWriteScope(obj Value, paramNames []string, indices []Value, ctx *ExecutionContext) Value {
	e.bindPropertyExprSelf(obj, ctx)

	return e.bindIndexedPropertyParams(paramNames, indices, ctx)
}

// bindIndexedPropertyParams defines the index parameters by name. They bind last
// so they shadow any same-named member.
func (e *Evaluator) bindIndexedPropertyParams(paramNames []string, indices []Value, ctx *ExecutionContext) Value {
	for i, name := range paramNames {
		e.DefineVar(ctx, name, indices[i])
	}
	return nil
}

// executeIndexedPropertyGetterMethod executes an indexed property getter method.
//
// Indexed properties require getter methods (not fields), because the method
// receives the index values as parameters. The accessor may be a class method:
// DWScript permits `property P[i: Integer]: String read Get` where Get is a
// `class function`, and calling it through an instance is legal, so the lookup
// falls back to the class method table and binds the class as the receiver.
func (e *Evaluator) executeIndexedPropertyGetterMethod(obj Value, objVal ObjectValue, pInfo *types.PropertyInfo, indices []Value, node ast.Node, ctx *ExecutionContext) Value {
	// Get the getter method name
	methodName := pInfo.ReadSpec

	// Look up the getter method via ObjectValue interface
	isClassMethod := false
	methodDecl := objVal.GetMethodDecl(methodName)
	if methodDecl == nil {
		methodDecl = objVal.GetClassMethodDecl(methodName)
		isClassMethod = methodDecl != nil
	}
	if methodDecl == nil {
		return e.newError(node, "indexed property '%s' getter method '%s' not found", pInfo.Name, methodName)
	}

	indices, errVal := e.indexedAccessorArgs(pInfo, indices, node)
	if errVal != nil {
		return errVal
	}
	if errVal := e.checkIndexedAccessorArity(pInfo, methodDecl, methodName, len(indices), "getter", node); errVal != nil {
		return errVal
	}

	// Set flag to indicate we're inside a property getter
	propCtx := ctx.PropContext()
	savedInGetter := propCtx.InPropertyGetter
	propCtx.InPropertyGetter = true
	defer func() {
		propCtx.InPropertyGetter = savedInGetter
	}()

	if isClassMethod {
		return e.executeIndexedPropertyClassMethod(e.classSelfForInstance(objVal, obj), methodDecl, indices, pInfo, node, ctx)
	}
	return e.executeObjectMethodDirect(obj, methodDecl, indices, node, ctx)
}

// executeIndexedPropertyClassMethod invokes an indexed property accessor that is a
// class method, with the metaclass as the receiver so Self and ClassName resolve to
// the class rather than an instance.
func (e *Evaluator) executeIndexedPropertyClassMethod(
	classSelf Value,
	methodDecl *runtime.MethodMetadata,
	args []Value,
	pInfo *types.PropertyInfo,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	classMeta, ok := classSelf.(ClassMetaValue)
	if !ok {
		return e.newError(node, "indexed property '%s' accessor '%s' requires a class receiver",
			pInfo.Name, methodDecl.Name)
	}
	return e.executeClassMethodDirect(classMeta, methodDecl, args, node, ctx)
}

// checkIndexedPropertyArity verifies the number of index arguments against the
// property's declared index parameters. IndexParamTypes is the authoritative arity:
// unlike an accessor method's signature it is available for expression accessors too.
// Returns nil when the arity matches.
func (e *Evaluator) checkIndexedPropertyArity(pInfo *types.PropertyInfo, indexCount int, node ast.Node) Value {
	declared := indexedPropertyArity(pInfo)
	if declared == 0 || declared == indexCount {
		return nil
	}
	return e.newError(node, "indexed property '%s' expects %d index argument(s), got %d",
		pInfo.Name, declared, indexCount)
}

// indexedPropertyArity returns the declared index count. Runtime-built metadata
// (type checking disabled) carries only the index parameter names.
func indexedPropertyArity(pInfo *types.PropertyInfo) int {
	if declared := len(pInfo.IndexParamTypes); declared > 0 {
		return declared
	}
	return len(pInfo.IndexParamNames)
}

// indexedAccessorArgs preserves caller indices (including var references),
// followed by the declaration's constant index and finally the setter value.
func (e *Evaluator) indexedAccessorArgs(descriptor any, indices []Value, node ast.Node, value ...Value) ([]Value, Value) {
	prop, ok := unwrapPropertyInfo(descriptor)
	if !ok || !prop.HasIndexValue {
		if len(value) == 0 {
			return indices, nil
		}
		return append(append([]Value(nil), indices...), value...), nil
	}
	directive, err := e.buildIndexDirectiveArgs(prop)
	if err != nil {
		return nil, e.newError(node, "%s", err)
	}
	args := make([]Value, 0, len(indices)+len(directive)+len(value))
	args = append(args, indices...)
	args = append(args, directive...)
	return append(args, value...), nil
}

// checkIndexedAccessorArity verifies an indexed property accessor takes exactly the
// arguments supplied. argCount is the full argument list the accessor is called
// with, which for a setter includes the trailing assigned value on top of the
// indices, so the message counts arguments rather than indices. Returns nil when
// the arity matches.
func (e *Evaluator) checkIndexedAccessorArity(
	pInfo *types.PropertyInfo,
	methodDecl *runtime.MethodMetadata,
	methodName string,
	argCount int,
	role string,
	node ast.Node,
) Value {
	if len(methodDecl.Parameters) == argCount {
		return nil
	}
	return e.newError(node, "indexed property '%s' %s method '%s' expects %d parameter(s), got %d argument(s)",
		pInfo.Name, role, methodName, len(methodDecl.Parameters), argCount)
}

// evalBoundPropertyRead executes checked calls and index groups. Visitors keep
// their ordinary lookup paths when semantic analysis supplied no binding.
func (e *Evaluator) evalBoundPropertyRead(expr ast.Expression, ctx *ExecutionContext) (result Value, bound bool) {
	info := e.SemanticInfo()
	if info == nil {
		return nil, false
	}
	binding := info.PropertyRead(expr)
	if binding == nil {
		return nil, false
	}
	// The compatibility pair reads a callback. Only an enclosing value
	// context can request its implicit invocation. Indexed results are
	// already handled by VisitIndexExpression.
	if _, index := expr.(*ast.IndexExpression); !index && info.IsImplicitCall(expr) {
		defer func() { result = e.finishImplicitCallableRead(result, expr, ctx, true) }()
	}
	if binding.Method != nil {
		return e.evalPropertyMethod(binding, false, ctx), true
	}
	// Explicit scalar reads retain the ordinary member's dispatch semantics.
	// Let that visitor evaluate the receiver exactly once.
	if !binding.Property.IsIndexed && binding.Mode == ast.PropertyReadExplicit {
		return e.Eval(binding.Read, ctx), true
	}

	receiver := e.Eval(binding.Read.Object, ctx)
	if binding.Mode == ast.PropertyReadExplicit {
		receiver = e.normalizeMemberReceiver(receiver, binding.Read.Object, expr, ctx)
	}
	if isError(receiver) || ctx.Exception() != nil {
		return receiver, true
	}
	var indices []Value
	if binding.Property.IsIndexed {
		ctx.HoldTemporary(receiver)
		var err Value
		indices, err = e.preparePropertyIndices(binding.Property, binding.Indices, binding.Read, ctx)
		if err != nil || ctx.Exception() != nil {
			return err, true
		}
	} else if binding.Mode == ast.PropertyReadImplicit {
		return e.evalImplicitPropertyRead(binding, receiver, ctx), true
	}
	return e.evalResolvedPropertyRead(binding, receiver, indices, ctx), true
}

// Generic member lookup could rediscover a descendant's property or suppress
// a nested read while another accessor is active. Keep the lexical descriptor.
func (e *Evaluator) evalImplicitPropertyRead(binding *ast.PropertyReadBinding, receiver Value, ctx *ExecutionContext) Value {
	read := binding.Read
	// Runtime declarations give identifier readers field-first lookup and
	// provide the descriptor identity used by the property recursion guard.
	owner := e.typeSystem.LookupClass(binding.Owner)
	if owner == nil {
		return e.newError(read, "property owner '%s' not found", binding.Owner)
	}
	descriptor := owner.LookupProperty(binding.Property.Name)
	if descriptor == nil {
		return e.newError(read, "property '%s' not found in '%s'", read.Member.Value, binding.Owner)
	}
	prop, ok := unwrapPropertyInfo(descriptor.Impl)
	if !ok {
		return e.newError(read, "invalid property info type")
	}
	if prop.IsClassProperty {
		class := e.helperReceiverClassInfo(receiver)
		if class == nil {
			return e.newError(read, "class property requires a class receiver")
		}
		// Storage belongs to the declaring class. Getter methods retain the dynamic
		// metaclass so virtual dispatch still selects descendant overrides.
		if prop.ReadKind == types.PropAccessField {
			if storage, _ := owner.LookupClassVar(prop.ReadSpec); storage != nil {
				return e.evalClassPropertyRead(owner, prop, read, ctx)
			}
		}
		return e.evalClassPropertyRead(class, prop, read, ctx)
	}
	object, ok := receiver.(ObjectValue)
	if !ok {
		return e.newError(read, "property requires an object receiver")
	}
	if prop.ReadKind == types.PropAccessField {
		if value := getFieldWithStaticClass(object, prop.ReadSpec, binding.Owner); value != nil {
			return value
		}
	}
	return e.executePropertyRead(receiver, prop, read, ctx)
}

func (e *Evaluator) evalResolvedPropertyRead(binding *ast.PropertyReadBinding, receiver Value, indices []Value, ctx *ExecutionContext) Value {
	prop := binding.Property
	owner := e.typeSystem.LookupClass(prop.ReadOwner)
	if owner == nil {
		return e.newError(binding.Read, "property accessor owner '%s' not found", prop.ReadOwner)
	}
	if prop.ReadKind == types.PropAccessExpression {
		return e.withResolvedPropertyContext(prop, binding.Read, ctx, func() Value {
			return e.evalInheritedPropertyExpression(receiver, owner, prop, binding.Read, indices, ctx)
		})
	}
	if prop.ReadStorage != types.PropStorageNone {
		return e.evalInheritedPropertyStorage(receiver, owner, prop, binding.Read)
	}
	method := owner.LookupMethod(prop.ReadSpec)
	if method == nil {
		method = owner.LookupClassMethod(prop.ReadSpec)
	}
	if method == nil {
		return e.newError(binding.Read, "property getter '%s' not found", prop.ReadSpec)
	}
	dynamicClass := e.helperReceiverClassInfo(receiver)
	if dynamicClass == nil {
		if method.IsVirtual || method.IsOverride || method.IsAbstract {
			return e.newError(binding.Read, "Object not instantiated")
		}
		dynamicClass = owner
		if _, currentClass, ok := currentClassMetaValue(ctx); ok {
			dynamicClass = currentClass.GetClassInfo()
		}
	}
	method = inheritedPropertyGetter(owner, dynamicClass, method)
	return e.withResolvedPropertyContext(prop, binding.Read, ctx, func() Value {
		return e.executeInheritedPropertyGetter(receiver, dynamicClass, method, prop, binding.Read, indices, ctx)
	})
}

func (e *Evaluator) evalInheritedPropertyStorage(receiver Value, owner runtime.IClassInfo, prop *types.PropertyInfo, node ast.Node) Value {
	switch prop.ReadStorage {
	case types.PropStorageField:
		if object, ok := receiver.(ObjectValue); ok {
			if value := getFieldWithStaticClass(object, prop.ReadSpec, owner.GetName()); value != nil {
				return value
			}
		}
		return e.newError(node, "Object not instantiated")
	case types.PropStorageClassVar:
		if value, _ := owner.LookupClassVar(prop.ReadSpec); value != nil {
			return value
		}
	case types.PropStorageConstant:
		if constants, ok := owner.(runtime.ClassConstantProvider); ok {
			if value, found := constants.GetClassConstant(prop.ReadSpec); found {
				return value
			}
		}
	}
	return e.newError(node, "property reader '%s' not found", prop.ReadSpec)
}

// Walk past restarted chains to retain the most-derived override of the
// original slot. A name lookup or fallback to the original declaration would
// either enter the new chain or lose overrides preceding its restart.
func inheritedPropertyGetter(owner, dynamicClass runtime.IClassInfo, method *runtime.MethodMetadata) *runtime.MethodMetadata {
	if !method.IsVirtual && !method.IsOverride && !method.IsAbstract {
		return method
	}
	signature := ident.Normalize(method.Name) + "_" + strconv.Itoa(len(method.Parameters))
	original := owner.GetVirtualMethodTable()[signature]
	for current := dynamicClass; current != nil; current = current.GetParent() {
		entry := current.GetVirtualMethodTable()[signature]
		if entry != nil && entry.Method != nil && !isDifferentVirtualChain(entry, original) {
			return entry.Method
		}
	}
	return method
}

// Indexed getters can recurse with different indices or receivers. Preserve
// their ordinary getter flag without scalar descriptor-cycle rejection.
func (e *Evaluator) withResolvedPropertyContext(prop *types.PropertyInfo, node ast.Node, ctx *ExecutionContext, read func() Value) Value {
	if !prop.IsIndexed {
		return e.withInheritedPropertyContext(prop, node, ctx, read)
	}
	propCtx := ctx.PropContext()
	saved := propCtx.InPropertyGetter
	propCtx.InPropertyGetter = true
	defer func() { propCtx.InPropertyGetter = saved }()
	return read()
}

func (e *Evaluator) withInheritedPropertyContext(prop *types.PropertyInfo, node ast.Node, ctx *ExecutionContext, read func() Value) Value {
	propCtx := ctx.PropContext()
	key := fmt.Sprintf("%p", prop)
	for _, active := range propCtx.PropertyChain {
		if active == key {
			return e.newError(node, "circular property reference detected: %s", prop.Name)
		}
	}
	propCtx.PropertyChain = append(propCtx.PropertyChain, key)
	savedInGetter := propCtx.InPropertyGetter
	propCtx.InPropertyGetter = true
	defer func() {
		propCtx.PropertyChain = propCtx.PropertyChain[:len(propCtx.PropertyChain)-1]
		propCtx.InPropertyGetter = savedInGetter
	}()
	return read()
}

func (e *Evaluator) executeInheritedPropertyGetter(receiver Value, class runtime.IClassInfo, method *runtime.MethodMetadata, prop *types.PropertyInfo, node ast.Node, indices []Value, ctx *ExecutionContext) Value {
	args, errVal := e.indexedAccessorArgs(prop, indices, node)
	if errVal != nil {
		return errVal
	}
	return e.invokePropertyMethod(receiver, class, method, args, node, ctx)
}

func (e *Evaluator) invokePropertyMethod(receiver Value, class runtime.IClassInfo, method *runtime.MethodMetadata, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	if method.IsClassMethod {
		value, err := e.typeSystem.CreateClassValue(class.GetName())
		if err != nil {
			return e.newError(node, "%s", err)
		}
		if meta, ok := value.(ClassMetaValue); ok {
			return e.executeClassMethodDirect(meta, method, args, node, ctx)
		}
		return e.newError(node, "class getter requires a class receiver")
	}
	return e.executeMethodWithClassInfo(receiver, class, method, args, ctx)
}

func (e *Evaluator) evalInheritedPropertyExpression(receiver Value, owner runtime.IClassInfo, prop *types.PropertyInfo, node ast.Node, indices []Value, ctx *ExecutionContext) Value {
	expression, ok := prop.ReadExpr.(ast.Expression)
	if !ok {
		return e.newError(node, "invalid property expression")
	}
	ctx.PushEnv()
	defer ctx.PopEnv()
	ctx.Env().Define("Self", receiver)
	ctx.Env().Define("__CurrentMethodClass__", &runtime.StringValue{Value: owner.GetName()})
	bindClassVarsForProperty(owner, ctx)
	e.bindClassConstantsForMethod(owner, ctx)
	if object, ok := receiver.(ObjectValue); ok {
		for _, class := range classInfoHierarchy(owner) {
			if metadata := class.GetMetadata(); metadata != nil {
				for name := range metadata.Fields {
					if value := getFieldWithStaticClass(object, name, owner.GetName()); value != nil {
						ctx.Env().Define(name, value)
					}
				}
			}
		}
	}
	if prop.IsIndexed {
		if err := e.bindIndexedPropertyParams(prop.IndexParamNames, indices, ctx); err != nil {
			return err
		}
	}
	return e.Eval(expression, ctx)
}
