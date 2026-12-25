package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// callRecordMethod executes a record method in the evaluator.
//
// Record methods are user-defined methods attached to record types.
// They execute with Self bound to the record instance.
//
// Execution semantics:
// - Create new environment (child of current)
// - Bind Self to record instance
// - Bind method parameters from args
// - Initialize Result variable (if method has return type)
// - Execute method body
// - Extract and return Result
func (e *Evaluator) callRecordMethod(
	record RecordInstanceValue,
	method *ast.FunctionDecl,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	// Fill omitted defaults before entering the method's local scope, using
	// the same default evaluation policy as ordinary user functions.
	args, err := e.evaluateRecordDefaults(e.recordTypeValueOf(record, ctx), method, args, ctx)
	if err != nil {
		return e.newError(node, "%s", err.Error())
	}

	// Keep the record call's member-name position on the stack until errors
	// and exceptions from its body have captured their caller locations.
	unitName, _ := e.typeSystem.NodeUnit(method)
	frameName := record.GetRecordTypeName() + "." + method.Name.Value
	if err := ctx.GetCallStack().PushWithUnit(frameName, e.SourceFile(), callSitePosOf(node), unitName); err != nil {
		return e.raiseRecursionExceeded(ctx)
	}
	defer ctx.GetCallStack().Pop()

	// 2. Create the receiver scope over the declaration environment.
	ctx.PushEnvWithParent(ctx.UnitEnv(method.Body))
	defer ctx.PopEnv()
	scope := newBindingScope()
	defer scope.cleanup(e, ctx.Env())

	// 3. Bind Self to record instance and expose fields directly.
	scope.defineExposed(ctx, "Self", record)
	e.bindRecordMethodFields(record, ctx, scope)
	e.bindRecordMethodClassState(record, ctx, scope)

	// 4. Bind method parameters
	for i, param := range method.Parameters {
		paramName := param.Name.Value
		scope.defineOwned(e, ctx, paramName, args[i])
	}

	// 5. Initialize Result variable
	// DWScript uses implicit Result variable for function return values
	if method.ReturnType != nil {
		returnType, err := e.ResolveTypeFromAnnotation(method.ReturnType, ctx)
		if err != nil {
			return e.newError(node, "failed to resolve return type: %v", err)
		}
		defaultVal := e.defaultReturnValue(returnType, ctx)
		scope.defineOwned(e, ctx, "Result", defaultVal)
		scope.defineExposed(ctx, method.Name.Value, e.newResultAlias(ctx.Env()))
	}

	// 6. Execute method body in new environment
	result := e.Eval(method.Body, ctx)
	// Mutations made before an exception remain visible to its caller.
	e.syncRecordMethodFields(record, ctx)
	e.syncRecordMethodClassState(record, ctx)

	if isError(result) && ctx.Exception() == nil {
		// Record runtime errors keep their original message (without the
		// class-method "in <routine>" suffix), but carry the same call trace.
		e.raiseErrorValueAsException(result, "", ctx)
	}
	if ctx.Exception() != nil {
		return e.nilValue()
	}

	// Exit only leaves the record method body. Clear it before returning to the caller,
	// matching user-function and lambda call handling.
	if ctx.ControlFlow().IsExit() {
		ctx.ControlFlow().Clear()
	}

	// 7. Extract Result variable (if method has return type)
	if method.ReturnType != nil {
		returnValue := e.extractReturnValue(method.Name.Value, ctx)
		return e.retainValueForBinding(returnValue, ctx)
	}

	// Procedure (no return type) - return nil
	return e.nilValue()
}

// evalRecordStaticCall handles a qualified call or an implicit type receiver
// inside another record method. The latter has no Self instance.
func (e *Evaluator) evalRecordStaticCall(record *RecordTypeValue, name string, node *ast.CallExpression, ctx *ExecutionContext) Value {
	methods := record.ClassMethodOverloads[ident.Normalize(name)]
	if _, bound := e.overloadBinding(node); bound && len(methods) != 0 {
		selected, args, err := e.prepareRoutineCall(name, methods, node.Arguments, node, ctx)
		if ctx.Exception() != nil {
			return e.nilValue()
		}
		if err != nil {
			return e.newError(node, "%s", err)
		}
		return e.executeRecordStaticMethod(record, selected, args, node, ctx)
	}
	args := make([]Value, len(node.Arguments))
	for i, arg := range node.Arguments {
		val := e.Eval(arg, ctx)
		if isError(val) {
			return val
		}
		args[i] = val
	}
	return e.callRecordStaticMethod(record, name, args, node, ctx)
}

func (e *Evaluator) callRecordStaticMethod(
	recordType *RecordTypeValue,
	methodName string,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	if recordType == nil {
		return e.newError(node, "invalid record type")
	}

	method, errVal := e.resolveRecordStaticMethod(recordType, methodName, args, node, ctx)
	if errVal != nil {
		return errVal
	}

	return e.executeRecordStaticMethod(recordType, method, args, node, ctx)
}

// executeRecordStaticMethod retains the already-selected signature and arguments.
func (e *Evaluator) executeRecordStaticMethod(recordType *RecordTypeValue, method *ast.FunctionDecl, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	args, err := e.evaluateRecordDefaults(recordType, method, args, ctx)
	if err != nil {
		return e.newError(node, "%s", err.Error())
	}

	ctx.PushEnvWithParent(ctx.UnitEnv(method.Body))
	defer ctx.PopEnv()
	scope := newBindingScope()
	defer scope.cleanup(e, ctx.Env())

	scope.defineExposed(ctx, "__CurrentRecord__", recordType)
	if recordType.GetRecordTypeName() != "" {
		scope.defineExposed(ctx, recordType.GetRecordTypeName(), recordType)
	}
	for name, value := range recordType.Constants {
		scope.defineExposed(ctx, name, value)
	}
	for name, value := range recordType.ClassVars {
		scope.defineExposed(ctx, name, value)
	}

	for idx, param := range method.Parameters {
		scope.defineOwned(e, ctx, param.Name.Value, args[idx])
	}

	if method.ReturnType != nil {
		returnType, err := e.ResolveTypeFromAnnotation(method.ReturnType, ctx)
		if err != nil {
			return e.newError(node, "failed to resolve return type: %v", err)
		}
		defaultVal := e.defaultReturnValue(returnType, ctx)
		scope.defineOwned(e, ctx, "Result", defaultVal)
		scope.defineExposed(ctx, method.Name.Value, e.newResultAlias(ctx.Env()))
	}

	result := e.Eval(method.Body, ctx)
	if isError(result) {
		return result
	}

	for name := range recordType.ClassVars {
		if val, ok := ctx.Env().Get(name); ok {
			recordType.ClassVars[name] = val
		}
	}

	if ctx.ControlFlow().IsExit() {
		ctx.ControlFlow().Clear()
	}

	if method.ReturnType != nil {
		returnValue := e.extractReturnValue(method.Name.Value, ctx)
		return e.retainValueForBinding(returnValue, ctx)
	}

	return e.nilValue()
}

func (e *Evaluator) resolveRecordStaticMethod(
	recordType *RecordTypeValue,
	methodName string,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) (*ast.FunctionDecl, Value) {
	normalized := ident.Normalize(methodName)
	overloads := recordType.ClassMethodOverloads[normalized]
	if len(overloads) == 0 {
		if method, ok := recordType.ClassMethods[normalized]; ok {
			overloads = []*ast.FunctionDecl{method}
		}
	}
	if len(overloads) == 0 {
		return nil, e.newError(node, "static method '%s' not found in record type '%s'", methodName, recordType.GetRecordTypeName())
	}

	if binding, bound := e.overloadBinding(node); bound {
		if candidate := e.boundRoutine(binding, overloads, ctx); candidate != nil {
			return candidate, nil
		}
	}
	if len(overloads) == 1 {
		candidate := overloads[0]
		if recordMethodAcceptsArgCount(candidate, len(args)) {
			return candidate, nil
		}
	} else if candidate := e.resolveRecordMethodOverload(overloads, args, ctx); candidate != nil {
		return candidate, nil
	}

	return nil, e.newError(node, "wrong number of arguments for static method '%s.%s'",
		recordType.GetRecordTypeName(), methodName)
}

func (e *Evaluator) resolveRecordMethodOverload(overloads []*ast.FunctionDecl, args []Value, ctx *ExecutionContext) *ast.FunctionDecl {
	argTypes := make([]types.Type, len(args))
	for idx, arg := range args {
		argTypes[idx] = e.getValueType(arg)
	}

	candidates := make([]types.Type, 0, len(overloads))
	candidateDecls := make([]*ast.FunctionDecl, 0, len(overloads))
	for _, overload := range overloads {
		if !recordMethodAcceptsArgCount(overload, len(args)) {
			continue
		}
		funcType := e.extractFunctionType(overload, ctx)
		if funcType == nil {
			continue
		}
		candidates = append(candidates, funcType)
		candidateDecls = append(candidateDecls, overload)
	}
	if len(candidates) == 0 {
		return nil
	}

	selected, err := types.ResolveOverloadWithStorage(candidates, argTypes, preparedStorageTypes(args, argTypes, nil))
	if err != nil {
		return nil
	}
	return candidateDecls[selected]
}

// tryMixedRecordCall selects from the same instance/class candidate set used by
// semantic analysis. Cached supplied arguments are passed to the selected body.
func (e *Evaluator) tryMixedRecordCall(obj Value, name string, expressions []ast.Expression, node ast.Node, ctx *ExecutionContext) (Value, bool) {
	record, ok := obj.(*runtime.RecordValue)
	if !ok {
		return nil, false
	}
	instance := record.GetRecordMethodOverloads(name)
	recordType := e.recordTypeValueOf(record, ctx)
	if recordType == nil || len(instance) == 0 {
		return nil, false
	}
	class := recordType.ClassMethodOverloads[ident.Normalize(name)]
	if len(class) == 0 {
		return nil, false
	}
	candidates := append(append([]*ast.FunctionDecl{}, class...), instance...)
	selected, args, err := e.prepareRoutineCall(name, candidates, expressions, node, ctx)
	if err != nil {
		return e.newError(node, "%s", err.Error()), true
	}
	if selected.IsClassMethod {
		return e.executeRecordStaticMethod(recordType, selected, args, node, ctx), true
	}
	return e.callRecordMethod(record, selected, args, node, ctx), true
}

// evaluateRecordDefaults uses the record declaration's lexical constant scope.
// Older unchecked metadata without a scope retains ordinary-function fallback.
func (e *Evaluator) evaluateRecordDefaults(recordType *RecordTypeValue, method *ast.FunctionDecl, args []Value, ctx *ExecutionContext) ([]Value, error) {
	var env *runtime.Environment
	if recordType != nil && recordType.Metadata != nil {
		env = recordType.Metadata.DeclarationEnv
	}
	return e.evaluateDefaultsInEnv(env, method, args, ctx)
}

// recordMethodAcceptsArgCount checks that every omitted parameter has a default.
func recordMethodAcceptsArgCount(method *ast.FunctionDecl, count int) bool {
	if count > len(method.Parameters) {
		return false
	}
	for _, parameter := range method.Parameters[count:] {
		if parameter.DefaultValue == nil {
			return false
		}
	}
	return true
}

// prepareRecordArgs preserves supplied var/lazy argument bindings; the record
// invocation fills omitted defaults after selecting the signature.
func (e *Evaluator) prepareRecordArgs(parameters []*ast.Parameter, args []ast.Expression, ctx *ExecutionContext) ([]Value, error) {
	if len(args) <= len(parameters) {
		parameters = parameters[:len(args)]
	}
	return e.prepareArgsForParameters(parameters, args, ctx)
}

func (e *Evaluator) defaultReturnValue(returnType types.Type, ctx *ExecutionContext) Value {
	if returnType != nil && returnType.TypeKind() == "RECORD" {
		return e.getZeroValueForType(returnType, ctx)
	}
	return e.GetDefaultValue(returnType, ctx)
}

func (e *Evaluator) bindRecordMethodFields(record RecordInstanceValue, ctx *ExecutionContext, scope *bindingScope) {
	recVal, ok := record.(*runtime.RecordValue)
	if !ok || recVal == nil {
		return
	}

	for fieldName := range recVal.Fields {
		normalizedFieldName := fieldName
		ref := runtime.NewReferenceValue(fieldName, func() (runtime.Value, error) {
			return recVal.Fields[normalizedFieldName], nil
		}, func(value runtime.Value) error {
			recVal.Fields[normalizedFieldName] = value
			return nil
		})
		scope.defineExposed(ctx, fieldName, ref)
	}

	if recVal.RecordType != nil && recVal.RecordType.Properties != nil {
		for propName, propInfo := range recVal.RecordType.Properties {
			if propInfo.ReadField == "" {
				continue
			}
			fieldKey := ident.Normalize(propInfo.ReadField)
			if _, exists := recVal.Fields[fieldKey]; exists {
				normalizedFieldName := fieldKey
				ref := runtime.NewReferenceValue(propName, func() (runtime.Value, error) {
					return recVal.Fields[normalizedFieldName], nil
				}, func(value runtime.Value) error {
					recVal.Fields[normalizedFieldName] = value
					return nil
				})
				scope.defineExposed(ctx, propName, ref)
			}
		}
	}
}

func (e *Evaluator) syncRecordMethodFields(record RecordInstanceValue, ctx *ExecutionContext) {
	recVal, ok := record.(*runtime.RecordValue)
	if !ok || recVal == nil {
		return
	}

	for fieldName := range recVal.Fields {
		if value, ok := ctx.Env().Get(fieldName); ok {
			if ref, isRef := value.(ReferenceAccessor); isRef {
				deref, err := ref.Dereference()
				if err == nil {
					recVal.Fields[fieldName] = deref
				}
				continue
			}
			recVal.Fields[fieldName] = value
		}
	}
}

func (e *Evaluator) bindRecordMethodClassState(record RecordInstanceValue, ctx *ExecutionContext, scope *bindingScope) {
	recVal, ok := record.(*runtime.RecordValue)
	if !ok || recVal == nil || recVal.RecordType == nil {
		return
	}

	recordTypeKey := "__record_type_" + ident.Normalize(recVal.RecordType.Name)
	recordTypeRaw, found := ctx.Env().Get(recordTypeKey)
	if !found {
		return
	}
	recordType, ok := recordTypeRaw.(*RecordTypeValue)
	if !ok || recordType == nil {
		return
	}

	scope.defineExposed(ctx, "__CurrentRecord__", recordType)
	for name, value := range recordType.Constants {
		scope.defineExposed(ctx, name, value)
	}
	for name, value := range recordType.ClassVars {
		scope.defineExposed(ctx, name, value)
	}
}

// setRecordClassVar writes a record type's class variable through an instance
// receiver. Class vars are shared storage on the record type, so `rec.ClassVar := v`
// must reach that slot; the instance field setter would otherwise create a field of
// the same name and shadow it. Reports whether the name named a class variable.
func (e *Evaluator) setRecordClassVar(record Value, name string, value Value, ctx *ExecutionContext) bool {
	recordType := e.recordTypeValueOf(record, ctx)
	if recordType == nil {
		return false
	}
	key := ident.Normalize(name)
	if _, exists := recordType.ClassVars[key]; !exists {
		return false
	}
	recordType.ClassVars[key] = value
	if recordType.Metadata != nil {
		recordType.Metadata.ClassVars[key] = value
	}
	return true
}

// recordTypeValueOf resolves the RecordTypeValue that owns a record instance's
// class-level state, or nil when it is not in scope.
func (e *Evaluator) recordTypeValueOf(record Value, ctx *ExecutionContext) *RecordTypeValue {
	recVal, ok := record.(*runtime.RecordValue)
	if !ok || recVal == nil || recVal.RecordType == nil {
		return nil
	}
	recordTypeRaw, found := ctx.Env().Get("__record_type_" + ident.Normalize(recVal.RecordType.Name))
	if !found {
		return nil
	}
	recordType, ok := recordTypeRaw.(*RecordTypeValue)
	if !ok {
		return nil
	}
	return recordType
}

func (e *Evaluator) syncRecordMethodClassState(record RecordInstanceValue, ctx *ExecutionContext) {
	recVal, ok := record.(*runtime.RecordValue)
	if !ok || recVal == nil || recVal.RecordType == nil {
		return
	}

	recordTypeKey := "__record_type_" + ident.Normalize(recVal.RecordType.Name)
	recordTypeRaw, found := ctx.Env().Get(recordTypeKey)
	if !found {
		return
	}
	recordType, ok := recordTypeRaw.(*RecordTypeValue)
	if !ok || recordType == nil {
		return
	}

	for name := range recordType.ClassVars {
		if value, ok := ctx.Env().Get(name); ok {
			recordType.ClassVars[name] = value
		}
	}
}
