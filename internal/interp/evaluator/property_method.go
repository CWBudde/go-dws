package evaluator

import (
	"errors"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// evalPropertyMethod calls the accessor selected at the declaration. Its
// complete argument list has already been checked, including any index
// directive, the assigned expression and defaults. Keep the receiver live
// while capturing references, even if a later argument replaces its owner.
func (e *Evaluator) evalPropertyMethod(binding *ast.PropertyBinding, write bool, ctx *ExecutionContext) Value {
	site, call := binding.Read, binding.Method
	if call.Owner == nil || e.typeSystem == nil {
		return e.newError(site, "missing property method owner")
	}
	owner := e.typeSystem.LookupClass(call.Owner.Name)
	if owner == nil {
		return e.newError(site, "property accessor owner '%s' not found", call.Owner.Name)
	}
	method := owner.LookupMethod(call.Name)
	if method == nil {
		method = owner.LookupClassMethod(call.Name)
	}
	decl := runtime.MethodDeclaration(method)
	if decl == nil {
		return e.newError(site, "property accessor '%s' not found", call.Name)
	}
	receiver := e.Eval(site.Object, ctx)
	if binding.Mode == ast.PropertyReadExplicit {
		receiver = e.normalizeMemberReceiver(receiver, site.Object, site, ctx)
	}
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
	invoke := func() Value { return e.invokePropertyMethod(receiver, class, method, args, site, ctx) }
	if !write {
		return e.withResolvedPropertyContext(binding.Property, site, ctx, invoke)
	}
	props := ctx.PropContext()
	saved := props.InPropertySetter
	props.InPropertySetter = true
	defer func() { props.InPropertySetter = saved }()
	return invoke()
}
