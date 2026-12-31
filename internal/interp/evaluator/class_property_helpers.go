package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (e *Evaluator) evalClassPropertyRead(
	classInfo runtime.IClassInfo,
	propInfo *types.PropertyInfo,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	if propInfo.IsIndexed {
		return e.newError(node, "indexed class property '%s' requires index arguments", propInfo.Name)
	}

	if propInfo.ReadStorage == types.PropStorageClassVar || propInfo.ReadStorage == types.PropStorageConstant {
		owner := e.typeSystem.LookupClass(propInfo.ReadOwner)
		if owner == nil {
			return e.newError(node, "property reader owner '%s' not found", propInfo.ReadOwner)
		}
		return e.evalInheritedPropertyStorage(nil, owner, propInfo, node)
	}
	if propInfo.ClassReader && propInfo.ReadKind == types.PropAccessMethod && !propInfo.IsClassProperty {
		return e.callClassAccessor(classInfo, propInfo.ReadOwner, propInfo.ReadSpec, nil, node, ctx)
	}
	switch propInfo.ReadKind {
	case types.PropAccessField:
		if classVarValue, _ := classInfo.LookupClassVar(propInfo.ReadSpec); classVarValue != nil {
			return classVarValue
		}

		method := classInfo.LookupClassMethod(propInfo.ReadSpec)
		if method == nil {
			return e.newError(node, "class property '%s' read specifier '%s' not found as class variable or class method", propInfo.Name, propInfo.ReadSpec)
		}
		return e.executeClassPropertyMethod(classInfo, method, nil, node, ctx)

	case types.PropAccessMethod:
		method := classInfo.LookupClassMethod(propInfo.ReadSpec)
		if method == nil {
			return e.newError(node, "class property '%s' getter method '%s' not found", propInfo.Name, propInfo.ReadSpec)
		}
		return e.executeClassPropertyMethod(classInfo, method, nil, node, ctx)

	case types.PropAccessExpression:
		return e.evalClassPropertyExpressionRead(classInfo, propInfo, node, ctx)

	default:
		return e.newError(node, "class property '%s' has no read access", propInfo.Name)
	}
}

// evalClassPropertyExpressionRead evaluates an expression-based class property
// getter with the class variables and the metaclass Self bound.
func (e *Evaluator) evalClassPropertyExpressionRead(
	classInfo runtime.IClassInfo,
	propInfo *types.PropertyInfo,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	exprNode, ok := propInfo.ReadExpr.(ast.Expression)
	if !ok {
		return e.newError(node, "class property '%s' has invalid read expression type", propInfo.Name)
	}

	ctx.PushEnv()
	defer ctx.PopEnv()

	e.bindClassPropertyExprSelf(classInfo, propInfo, propInfo.ReadOwner, ctx)

	return e.Eval(exprNode, ctx)
}

// bindClassPropertyExprSelf preserves the dynamic metaclass for Self. Inherited
// properties share their descriptor with the class declaring the expression,
// whose class variables are in scope for bare names.
func (e *Evaluator) bindClassPropertyExprSelf(classInfo runtime.IClassInfo, prop *types.PropertyInfo, declared string, ctx *ExecutionContext) {
	owner := classInfo
	if declared != "" && e.typeSystem != nil {
		if selected := e.typeSystem.LookupClass(declared); selected != nil {
			owner = selected
		}
	} else {
		for parent := classInfo.GetParent(); parent != nil; parent = parent.GetParent() {
			if inherited := parent.LookupProperty(prop.Name); inherited == nil || inherited.Impl != prop {
				break
			}
			owner = parent
		}
	}
	e.bindClassVarsForProperty(owner, ctx)

	if classVal, err := e.typeSystem.CreateClassValue(classInfo.GetName()); err == nil && classVal != nil {
		if classMeta, ok := classVal.(ClassMetaValue); ok {
			ctx.Env().Define("Self", classMeta)
			ctx.Env().Define("__CurrentClass__", classMeta)
		}
	}
}

func (e *Evaluator) evalClassPropertyWrite(
	classInfo runtime.IClassInfo,
	propInfo *types.PropertyInfo,
	value Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	if propInfo.IsIndexed {
		return e.newError(node, "indexed class property '%s' requires index arguments", propInfo.Name)
	}
	if propInfo.WriteKind == types.PropAccessNone {
		return e.newError(node, readOnlyPropertyWriteMessage)
	}

	value = e.coerceTypedStorageValue(value, propInfo.Type, ctx)
	if isError(value) || (ctx != nil && ctx.Exception() != nil) {
		return value
	}

	if propInfo.ClassWriter && propInfo.WriteKind == types.PropAccessMethod && !propInfo.IsClassProperty {
		return e.callClassAccessor(classInfo, propInfo.WriteOwner, propInfo.WriteSpec, []Value{value}, node, ctx)
	}
	switch propInfo.WriteKind {
	case types.PropAccessField:
		if propInfo.WriteOwner != "" {
			classInfo = e.typeSystem.LookupClass(propInfo.WriteOwner)
			if classInfo == nil {
				return e.newError(node, "property writer owner '%s' not found", propInfo.WriteOwner)
			}
		}
		if e.setClassVarValue(classInfo, propInfo.WriteSpec, value) {
			return value
		}

		method := classInfo.LookupClassMethod(propInfo.WriteSpec)
		if method == nil {
			return e.newError(node, "class property '%s' write specifier '%s' not found as class variable or class method", propInfo.Name, propInfo.WriteSpec)
		}
		return e.executeClassPropertyMethod(classInfo, method, []Value{value}, node, ctx)

	case types.PropAccessMethod:
		method := classInfo.LookupClassMethod(propInfo.WriteSpec)
		if method == nil {
			return e.newError(node, "class property '%s' setter method '%s' not found", propInfo.Name, propInfo.WriteSpec)
		}
		return e.executeClassPropertyMethod(classInfo, method, []Value{value}, node, ctx)

	case types.PropAccessExpression:
		return e.evalClassPropertyExpressionWrite(classInfo, propInfo, value, node, ctx)

	default:
		return e.newError(node, "class property '%s' has no write access", propInfo.Name)
	}
}

// evalClassPropertyExpressionWrite executes an expression-based class property
// setter (an assignment or call statement) with class variables, metaclass Self,
// and the implicit `Value` bound.
func (e *Evaluator) evalClassPropertyExpressionWrite(
	classInfo runtime.IClassInfo,
	propInfo *types.PropertyInfo,
	value Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	stmt, ok := propInfo.WriteExpr.(ast.Statement)
	if !ok {
		return e.newError(node, "class property '%s' has invalid write statement type", propInfo.Name)
	}

	ctx.PushEnv()
	defer ctx.PopEnv()

	e.bindClassPropertyExprSelf(classInfo, propInfo, propInfo.WriteOwner, ctx)
	ctx.DefineVariable("Value", value)

	result := e.Eval(stmt, ctx)
	if isError(result) {
		return result
	}

	return value
}

func (e *Evaluator) executeClassPropertyMethod(
	classInfo runtime.IClassInfo,
	callable *runtime.MethodMetadata,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	method := runtime.MethodDeclaration(callable)
	if method == nil {
		return e.newError(node, "property method has no executable declaration")
	}
	// Bare names in an inherited accessor belong to its declaring class, then to
	// its unit, never to the caller's scope. Class variables hide constants.
	defining := definingClassOf(classInfo, method)
	ctx.PushEnvWithParent(ctx.UnitEnv(method.Body))
	defer ctx.PopEnv()
	e.bindClassConstantsForMethod(defining, ctx)
	ctx.PushEnv()
	defer ctx.PopEnv()

	receiver := classInfo
	if callable.IsStatic {
		receiver = defining
	}
	if self, err := e.typeSystem.CreateClassValue(receiver.GetName()); err == nil {
		if meta, ok := self.(ClassMetaValue); ok {
			ctx.Env().Define("Self", meta)
			ctx.Env().Define("__CurrentClass__", meta)
		}
	}
	ctx.Env().Define("__CurrentMethod__", &runtime.StringValue{Value: method.Name.Value})
	ctx.Env().Define("__CurrentMethodClass__", &runtime.StringValue{Value: defining.GetName()})
	e.bindClassVarsForProperty(defining, ctx)

	if len(args) > 0 && len(method.Parameters) > 0 {
		ctx.DefineVariable(method.Parameters[0].Name.Value, args[0])
	}

	if method.ReturnType != nil {
		returnType, err := e.ResolveTypeFromAnnotation(method.ReturnType, ctx)
		if err != nil {
			return e.newError(node, "failed to resolve return type: %v", err)
		}
		defaultVal := e.GetDefaultValue(returnType, ctx)
		ctx.DefineVariable("Result", defaultVal)
		ctx.Env().Define(method.Name.Value, e.newResultAlias(ctx.Env()))
	}

	result := e.Eval(method.Body, ctx)
	if failure := finishRoutine(result, ctx); failure != nil {
		return failure
	}

	if method.ReturnType != nil {
		returnValue := e.extractReturnValue(ctx)
		return e.scopedResult(returnValue, ctx)
	}

	if len(args) > 0 {
		return args[0]
	}
	return e.nilValue()
}

func (e *Evaluator) bindClassVarsForProperty(classInfo runtime.IClassInfo, ctx *ExecutionContext) {
	for _, cls := range classInfoHierarchy(classInfo) {
		ctx.Env().BindClassVars(cls.GetClassVarsMap(), nil)
		// A nil class variable has no dynamic type. Its declaration can
		// still select a class helper in a nested property expression.
		if typ := cls.GetClassType(); typ != nil && e.SemanticInfo() == nil && e.typeSystem != nil {
			for name, field := range typ.ClassVars {
				if declared, ok := types.GetUnderlyingType(field).(*types.ClassType); ok {
					ctx.Env().BindDeclaredClass(name, e.lookupVisibleClass(declared.Name, ctx))
				}
			}
		}
	}
}

func (e *Evaluator) setClassVarValue(classInfo runtime.IClassInfo, name string, value Value) bool {
	fields, key := classVarSlot(classInfo, name)
	if fields == nil {
		return false
	}
	e.storeStaticField(fields, key, value)
	return true
}

func classVarSlot(classInfo runtime.IClassInfo, name string) (map[string]Value, string) {
	if classInfo == nil {
		return nil, ""
	}
	_, owner := classInfo.LookupClassVar(name)
	if owner == nil {
		return nil, ""
	}

	classVars := owner.GetClassVarsMap()
	if _, exists := classVars[name]; exists {
		return classVars, name
	}
	for existingName := range classVars {
		if ident.Equal(existingName, name) {
			return classVars, existingName
		}
	}
	return nil, ""
}

func (e *Evaluator) newResultAlias(env *runtime.Environment) Value {
	getter := func() (Value, error) {
		val, ok := env.Get("Result")
		if !ok {
			return &runtime.NilValue{}, nil
		}
		return val.(Value), nil
	}
	setter := func(val Value) error {
		return env.Set("Result", val)
	}
	return runtime.NewReferenceValue("Result", getter, setter).FromVariable(env)
}

// executeRecordIndexedPropertyRead executes a record indexed property getter method.
//
// This is the evaluator-owned replacement for oopEngine.ExecuteRecordPropertyRead.
// Instead of creating a synthetic AST call and binding temp vars in the interpreter's
// environment, we resolve the getter method directly and call it with the indices as args.
func (e *Evaluator) executeRecordIndexedPropertyRead(record Value, propInfoAny any, indices []Value, node ast.Node, ctx *ExecutionContext) Value {
	recVal, ok := record.(RecordInstanceValue)
	if !ok {
		return e.newError(node, "indexed property read requires a record value")
	}
	propInfo, ok := propInfoAny.(*types.RecordPropertyInfo)
	if !ok {
		return e.newError(node, "internal error: expected *types.RecordPropertyInfo for indexed property read")
	}
	if propInfo.ReadField == "" {
		return e.newError(node, "default property is write-only")
	}
	methodDecl, found := recVal.GetRecordMethod(propInfo.ReadField)
	if !found {
		return e.newError(node, "default property read accessor '%s' is not a method", propInfo.ReadField)
	}
	return e.callRecordMethod(recVal, methodDecl, indices, node, ctx)
}

func classInfoHierarchy(classInfo runtime.IClassInfo) []runtime.IClassInfo {
	if classInfo == nil {
		return nil
	}

	var reversed []runtime.IClassInfo
	for current := classInfo; current != nil; current = current.GetParent() {
		reversed = append(reversed, current)
	}

	hierarchy := make([]runtime.IClassInfo, 0, len(reversed))
	for idx := len(reversed) - 1; idx >= 0; idx-- {
		hierarchy = append(hierarchy, reversed[idx])
	}
	return hierarchy
}

// callClassAccessor selects the original virtual slot and retains the dynamic
// metaclass for Self and implicit property reads in the accessor body.
func (e *Evaluator) callClassAccessor(class runtime.IClassInfo, ownerName, name string, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	owner := e.typeSystem.LookupClass(ownerName)
	if owner == nil {
		return e.newError(node, "property accessor owner '%s' not found", ownerName)
	}
	method := owner.LookupClassMethod(name)
	if method == nil {
		return e.newError(node, "class property accessor '%s' not found", name)
	}
	method = inheritedPropertyGetter(owner, class, method)
	value, err := e.typeSystem.CreateClassValue(class.GetName())
	if err != nil {
		return e.newError(node, "%s", err)
	}
	meta, ok := value.(ClassMetaValue)
	if !ok {
		return e.newError(node, "property accessor requires a class receiver")
	}
	return e.executeClassMethodDirect(meta, method, args, node, ctx)
}
