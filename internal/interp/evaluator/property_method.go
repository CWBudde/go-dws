package evaluator

import (
	"errors"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// A cast determines the static declaration at check time. Dispatch the
// selected accessor against the wrapped instance, including virtual methods.
func (e *Evaluator) propertyReceiver(binding *ast.PropertyBinding, write bool, ctx *ExecutionContext) Value {
	site := binding.Read
	receiver := e.Eval(site.Object, ctx)
	if binding.Mode == ast.PropertyReadExplicit {
		receiver = e.normalizeMemberReceiver(receiver, site.Object, site, ctx)
	}
	if cast, ok := receiver.(TypeCastAccessor); ok {
		receiver = cast.GetWrappedValue()
	}
	if isError(receiver) || ctx.Exception() != nil {
		return receiver
	}
	if receiver == nil || runtime.KindOf(receiver) == runtime.KindNil {
		return e.nilPropertyReceiver(binding, receiver, write)
	}
	if obj, ok := receiver.(*runtime.ObjectInstance); ok && obj.ExplicitlyFreed {
		return e.newError(site.Member, "Object already destroyed")
	}
	return receiver
}

// A class accessor needs its dynamic metaclass before evaluating the
// arguments. A helper class expression can also use its lexical class
// storage. An instance method may still accept nil Self.
func (e *Evaluator) nilPropertyReceiver(binding *ast.PropertyBinding, receiver Value, write bool) Value {
	prop := binding.Property
	owner, needsClass := prop.ReadOwner, prop.ClassReader
	if write {
		owner, needsClass = prop.WriteOwner, prop.ClassWriter
	}
	if binding.Helper != nil && prop.IsClassProperty && owner != "" {
		meta, err := e.typeSystem.CreateClassValue(owner)
		if err != nil {
			return e.newError(binding.Read.Member, "%s", err)
		}
		return meta
	}
	if needsClass {
		return e.newError(binding.Read.Member, "Object not instantiated")
	}
	return receiver
}

// evalPropertyMethod calls the accessor selected at the declaration. Its
// complete argument list has already been checked, including any index
// directive, the assigned expression and defaults. Keep the receiver live
// while capturing references, even if a later argument replaces its owner.
func (e *Evaluator) evalPropertyMethod(binding *ast.PropertyBinding, write bool, ctx *ExecutionContext) Value {
	site, call := binding.Read, binding.Method
	owner, method, failure := e.boundPropertyMethod(binding)
	if failure != nil {
		return failure
	}
	decl := runtime.MethodDeclaration(method)
	receiver := e.propertyReceiver(binding, write, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return receiver
	}
	ctx.HoldTemporary(receiver)
	args, err := e.prepareArgsForParameters(decl.Parameters, call.Arguments, ctx)
	if ctx.Exception() != nil {
		return e.nilValue()
	}
	if err != nil {
		var original *argumentValueError
		if errors.As(err, &original) {
			return original.value
		}
		return e.newError(site, "%s", err)
	}
	return e.invokeResolvedProperty(binding, owner, method, receiver, args, write, ctx)
}

func (e *Evaluator) invokeResolvedProperty(binding *ast.PropertyBinding, owner runtime.IClassInfo, method *runtime.MethodMetadata, receiver Value, args []Value, write bool, ctx *ExecutionContext) Value {
	site := binding.Read
	class := e.helperReceiverClassInfo(receiver)
	if class == nil {
		if method.IsVirtual || method.IsOverride || method.IsAbstract {
			return e.newError(site, "Object not instantiated")
		}
		class = owner
		if _, current, ok := currentClassMetaValue(ctx); ok {
			class = current.GetClassInfo()
		}
	}
	method = inheritedPropertyGetter(owner, class, method)
	invoke := func() Value {
		// Scalar class accessors share the class-property frame, which
		// binds bare class variables to their original storage.
		if binding.Property.IsClassProperty && !binding.Property.IsIndexed && !binding.Property.HasIndexValue && len(args) <= 1 {
			return e.executeClassPropertyMethod(class, method, args, site, ctx)
		}
		return e.invokePropertyMethod(receiver, class, method, args, site, ctx)
	}
	if !write {
		return e.withResolvedPropertyContext(binding.Property, site, ctx, invoke)
	}
	props := ctx.PropContext()
	saved := props.InPropertySetter
	props.InPropertySetter = true
	defer func() { props.InPropertySetter = saved }()
	return invoke()
}

func (e *Evaluator) boundPropertyMethod(binding *ast.PropertyBinding) (runtime.IClassInfo, *runtime.MethodMetadata, Value) {
	site, call := binding.Read, binding.Method
	if call.Owner == nil || e.typeSystem == nil {
		return nil, nil, e.newError(site, "missing property method owner")
	}
	owner := e.typeSystem.LookupClass(call.Owner.Name)
	if owner == nil {
		return nil, nil, e.newError(site, "property accessor owner '%s' not found", call.Owner.Name)
	}
	method := owner.LookupMethod(call.Name)
	if method == nil {
		method = owner.LookupClassMethod(call.Name)
	}

	if runtime.MethodDeclaration(method) == nil {
		return nil, nil, e.newError(site, "property accessor '%s' not found", call.Name)
	}
	return owner, method, nil
}

// Capturing one target also serves the Go extension for combined writes.
// Both accessors see the original receiver and the same caller locations.
func (e *Evaluator) evalBoundPropertyWrite(binding *ast.PropertyBinding, stmt *ast.AssignmentStatement, compound bool, ctx *ExecutionContext) Value {
	if !compound && binding.Method != nil {
		return e.evalPropertyMethod(binding, true, ctx)
	}
	site := binding.Read
	receiver := e.propertyReceiver(binding, true, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return receiver
	}
	ctx.HoldTemporary(receiver)
	var indices []Value
	if binding.Property.IsIndexed {
		var failure Value
		indices, failure = e.preparePropertyIndices(binding.Property, binding.Indices, site, ctx)
		if failure != nil || ctx.Exception() != nil {
			return failure
		}
	}
	target := &indexedTarget{
		read:  func() Value { return e.evalResolvedPropertyRead(binding, receiver, indices, ctx) },
		write: func(value Value) Value { return e.storeBoundProperty(binding, receiver, indices, value, stmt, ctx) },
	}
	if compound {
		return e.updateIndexedProperty(target, stmt, ctx)
	}
	value := e.evalCompositeRHS(stmt, ctx)
	if isError(value) || ctx.Exception() != nil {
		return value
	}
	return target.write(value)
}

func (e *Evaluator) storeBoundProperty(binding *ast.PropertyBinding, receiver Value, indices []Value, value Value, stmt *ast.AssignmentStatement, ctx *ExecutionContext) Value {
	prop := binding.Property
	if binding.Helper != nil {
		return e.boundHelperProperty(binding, receiver, indices, value, true, ctx)
	}
	if binding.Method != nil {
		owner, method, failure := e.boundPropertyMethod(binding)
		if failure != nil {
			return failure
		}
		args, failure := e.indexedAccessorArgs(prop, indices, stmt, value)
		if failure != nil {
			return failure
		}
		return e.invokeResolvedProperty(binding, owner, method, receiver, args, true, ctx)
	}
	if prop.IsIndexed {
		result, _ := e.executeIndexedPropertyExpressionWrite(receiver, prop, indices, value, stmt, ctx)
		return result
	}
	if meta, ok := receiver.(ClassMetaValue); ok {
		return e.evalClassPropertyWrite(meta.GetClassInfo(), prop, value, stmt, ctx)
	}
	return e.executePropertyWrite(receiver, prop, value, stmt, ctx)
}
