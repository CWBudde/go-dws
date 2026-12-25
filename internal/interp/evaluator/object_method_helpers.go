package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (e *Evaluator) executeObjectMethodDirect(
	self Value,
	methodDecl any,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	classInfo := e.classInfoForMethodSelf(self)
	if classInfo == nil {
		return e.newError(node, "method execution requires class context")
	}
	callable := classMethodMetadata(classInfo, methodDecl)
	if callable == nil || callable.Declaration == nil {
		return e.newError(node, "invalid method declaration type")
	}
	method := callable.Declaration

	if method.IsClassMethod {
		// The receiver already identifies the class. Looking it up by its
		// display name can select a different unit's class.
		if concrete, ok := classInfo.(*runtime.ClassInfo); ok {
			return e.executeClassMethodDirect(&runtime.ClassValue{ClassInfo: concrete}, method, args, node, ctx)
		}
		return e.newError(node, "class method execution requires runtime class value")
	}

	return e.executeMethodWithClassInfo(self, classInfo, callable, args, ctx)
}

// executeMethodWithClassInfo executes a method body with an explicitly supplied
// class context. This allows non-virtual methods to run with a nil Self
// (DWScript permits calling non-virtual methods on nil references; the class
// context then comes from the receiver's static type).
func (e *Evaluator) executeMethodWithClassInfo(
	self Value,
	classInfo runtime.IClassInfo,
	callable *runtime.MethodMetadata,
	args []Value,
	ctx *ExecutionContext,
) Value {
	method := runtime.MethodDeclaration(callable)
	if method == nil {
		return e.newError(nil, "method has no executable declaration")
	}
	// Direct calls through an implicit Self or a stored method pointer
	// bypass named dispatch. Enter teardown here as well. An inherited
	// destructor runs inside the existing teardown of the derived object.
	if method.IsDestructor {
		if obj, ok := self.(*runtime.ObjectInstance); ok && obj.DestroyCallDepth == 0 {
			return e.runObjectDestructor(obj, callable, method, ctx, true)
		}
	}
	// A method may clear the very slot through which it was invoked.
	// Constructors start with no binding and destructors already own teardown.
	if mgr := ctx.RefCountManager(); mgr != nil && !callable.IsConstructor && !method.IsDestructor {
		if obj, ok := self.(*runtime.ObjectInstance); ok && obj.RefCount > 0 && obj.DestroyCallDepth == 0 {
			ctx.RetainTemporary(obj)
			defer mgr.ReleaseObject(obj)
		}
	}
	ctx.PushEnvWithParent(ctx.UnitEnv(method.Body))
	defer ctx.PopEnv()

	ctx.Env().Define("Self", self)
	ctx.Env().Define("__CurrentMethod__", &runtime.StringValue{Value: method.Name.Value})
	if defining := definingClassOf(classInfo, method); defining != nil {
		ctx.Env().Define("__CurrentMethodClass__", &runtime.StringValue{Value: defining.GetName()})
	}
	if concrete, ok := classInfo.(*runtime.ClassInfo); ok {
		ctx.Env().Define("__CurrentClass__", &runtime.ClassValue{ClassInfo: concrete})
	}
	e.bindClassConstantsForMethod(classInfo, ctx)

	result := e.callWithParent(method, args, ctx, ctx.Env())
	// Static and virtual constructors invoked on an object return that
	// same instance after the body succeeds.
	if callable.IsConstructor && !isError(result) && ctx.Exception() == nil {
		return self
	}
	return result
}

// methodDeclOwner is implemented by class infos that can report whether they
// (and not an ancestor) declare a given method declaration.
type methodDeclOwner interface {
	OwnsMethodDecl(fn *ast.FunctionDecl) bool
}

// definingClassOf walks the class hierarchy to find the class that declares
// the given method. `inherited` inside the method resolves relative to this
// class, not the receiver's dynamic class. Method implementations are
// propagated (pointer-shared) down to descendants during registration, so the
// HIGHEST ancestor owning the declaration is the true definer.
func definingClassOf(classInfo runtime.IClassInfo, method *ast.FunctionDecl) runtime.IClassInfo {
	var defining runtime.IClassInfo
	for current := classInfo; current != nil; current = current.GetParent() {
		owner, ok := current.(methodDeclOwner)
		if !ok {
			break
		}
		if owner.OwnsMethodDecl(method) {
			defining = current
		}
	}
	if defining == nil {
		return classInfo
	}
	return defining
}

func (e *Evaluator) classInfoForMethodSelf(self Value) runtime.IClassInfo {
	switch val := self.(type) {
	case *runtime.ObjectInstance:
		return val.Class
	case *runtime.InterfaceInstance:
		if val.Object != nil {
			return val.Object.Class
		}
	}

	return nil
}

func (e *Evaluator) bindClassConstantsForMethod(classInfo runtime.IClassInfo, ctx *ExecutionContext) {
	for _, cls := range classInfoHierarchy(classInfo) {
		meta := cls.GetMetadata()
		if meta == nil || meta.Constants == nil {
			continue
		}
		for name, value := range meta.Constants {
			if runtimeValue, ok := value.(Value); ok {
				ctx.Env().Define(name, runtimeValue)
			}
		}
	}
}

func (e *Evaluator) executeClassMethodDirect(
	classMeta ClassMetaValue,
	methodDecl any,
	args []Value,
	node ast.Node,
	ctx *ExecutionContext,
) Value {
	classInfo := classMeta.GetClassInfo()
	if classInfo == nil {
		return e.newError(node, "class method execution requires class context")
	}
	callable := classMethodMetadata(classInfo, methodDecl)
	if callable != nil && callable.Native != nil {
		return e.executeNativeClassMethod(classInfo, callable, args, node, ctx)
	}
	method := runtime.MethodDeclaration(callable)
	if method == nil {
		return e.newError(node, "invalid class method declaration type")
	}

	classValue, ok := classMeta.(Value)
	if !ok {
		return e.newError(node, "class method execution requires runtime class value")
	}
	bindClassInfo := classInfo
	if defining := definingClassOf(classInfo, method); defining != nil {
		if callable.IsStatic {
			bindClassInfo = defining
			if concrete, ok := defining.(*runtime.ClassInfo); ok {
				classValue = &runtime.ClassValue{ClassInfo: concrete}
			}
		}
	}

	ctx.PushEnvWithParent(ctx.UnitEnv(method.Body))
	defer ctx.PopEnv()

	ctx.Env().Define("Self", classValue)
	ctx.Env().Define("__CurrentClass__", classValue)
	ctx.Env().Define("__CurrentMethod__", &runtime.StringValue{Value: method.Name.Value})
	if defining := definingClassOf(bindClassInfo, method); defining != nil {
		ctx.Env().Define("__CurrentMethodClass__", &runtime.StringValue{Value: defining.GetName()})
	}
	e.bindClassConstantsForMethod(bindClassInfo, ctx)

	return e.callWithParent(method, args, ctx, ctx.Env())
}

// currentMethodClassName returns the name of the class that declares the
// currently executing method, or "" when not in a method context. This is the
// static scope in which bare identifiers (implicit Self members) resolve,
// which matters for shadowed fields (a subclass redeclaring a parent's field
// name keeps both storage slots).
func currentMethodClassName(ctx *ExecutionContext) string {
	if ctx == nil || ctx.Env() == nil {
		return ""
	}
	if raw, ok := ctx.Env().Get("__CurrentMethodClass__"); ok {
		if strVal, ok := raw.(*runtime.StringValue); ok {
			return strVal.Value
		}
	}
	return ""
}

// staticClassNameOf returns the static class name of an object-valued
// expression, used to resolve shadowed fields against the reference's static
// type. Self resolves to the declaring class of the current method; other
// expressions use the semantic analyzer's type annotation. Returns "" when no
// static type is known (the caller then falls back to the dynamic class).
func (e *Evaluator) staticClassNameOf(expr ast.Expression, ctx *ExecutionContext) string {
	if identExpr, ok := expr.(*ast.Identifier); ok && ident.Equal(identExpr.Value, "Self") {
		return currentMethodClassName(ctx)
	}
	if e.SemanticInfo() != nil {
		if annot := e.SemanticInfo().GetType(expr); annot != nil {
			return annot.Name
		}
	}
	return ""
}

// getFieldWithStaticClass reads a field honoring field-shadowing semantics
// when the receiver is a concrete object instance; otherwise it falls back to
// the plain dynamic lookup.
func getFieldWithStaticClass(objVal ObjectValue, name string, staticClassName string) Value {
	if objInst, ok := objVal.(*runtime.ObjectInstance); ok {
		return objInst.GetFieldFromClass(name, staticClassName)
	}
	return objVal.GetField(name)
}

// identifierIsInstanceMember reports whether name refers to an instance member
// (field, property, or method) of the class whose method is currently
// executing. Used to raise "Object not instantiated" when a method body runs
// with Self = nil and touches instance state.
func (e *Evaluator) identifierIsInstanceMember(name string, ctx *ExecutionContext) bool {
	_, classMeta, ok := currentClassMetaValue(ctx)
	if !ok || classMeta == nil {
		return false
	}
	classInfo := classMeta.GetClassInfo()
	if classInfo == nil {
		return false
	}
	if classInfo.FieldExists(ident.Normalize(name)) {
		return true
	}
	if classInfo.LookupProperty(name) != nil {
		return true
	}
	if method := classInfo.LookupMethod(name); method != nil && !method.IsClassMethod {
		return true
	}
	return false
}

func currentClassMetaValue(ctx *ExecutionContext) (Value, ClassMetaValue, bool) {
	if ctx == nil || ctx.Env() == nil {
		return nil, nil, false
	}

	if currentClassRaw, ok := ctx.Env().Get("__CurrentClass__"); ok {
		if classValue, classMeta, ok := classMetaValueFromRaw(currentClassRaw); ok {
			return classValue, classMeta, true
		}
	}

	if selfRaw, ok := ctx.Env().Get("Self"); ok {
		if classValue, classMeta, ok := classMetaValueFromRaw(selfRaw); ok {
			return classValue, classMeta, true
		}
	}

	return nil, nil, false
}

func classMetaValueFromRaw(raw any) (Value, ClassMetaValue, bool) {
	classValue, ok := raw.(Value)
	if !ok || classValue == nil {
		return nil, nil, false
	}

	if classMeta, ok := raw.(ClassMetaValue); ok && classMeta != nil {
		return classValue, classMeta, true
	}

	if obj, ok := raw.(ObjectValue); ok {
		if classMeta, ok := obj.GetClassType().(ClassMetaValue); ok && classMeta != nil {
			return classValue, classMeta, true
		}
	}

	return nil, nil, false
}

// classMethodMetadata bridges AST callbacks at the execution boundary to the
// canonical callable selected from the runtime class declaration.
func classMethodMetadata(classInfo runtime.IClassInfo, method any) *runtime.MethodMetadata {
	if callable, ok := method.(*runtime.MethodMetadata); ok {
		return callable
	}
	declaration, ok := method.(*ast.FunctionDecl)
	if !ok || declaration == nil {
		return nil
	}
	if concrete, ok := classInfo.(*runtime.ClassInfo); ok {
		if callable := concrete.CallableForDeclaration(declaration); callable != nil {
			return callable
		}
	}
	return runtime.MethodMetadataFromAST(declaration)
}

// staticClassPropertyOf resolves a class property against staticClassName rather
// than against the receiver's dynamic class. Class properties are not virtual, so
// `TBase(sub).ClassProp` must read TBase's declaration even when sub's dynamic
// class redeclares the same name. Returns nil when there is no static type
// information, when the static and dynamic declarations coincide, or when the
// member is not a class property (instance properties stay dynamically bound).
func (e *Evaluator) staticClassPropertyOf(objVal ObjectValue, name string, staticClassName string) *types.PropertyInfo {
	if staticClassName == "" || objVal == nil || ident.Equal(staticClassName, objVal.ClassName()) {
		return nil
	}
	staticClass := e.typeSystem.LookupClass(staticClassName)
	if staticClass == nil {
		return nil
	}
	staticProp := staticClass.LookupProperty(name)
	if staticProp == nil {
		return nil
	}
	pInfo, ok := unwrapPropertyInfo(staticProp.Impl)
	if !ok || !pInfo.IsClassProperty {
		return nil
	}
	return pInfo
}
