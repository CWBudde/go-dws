package evaluator

import (
	"errors"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/property"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// An incomplete binding is an error. Repeating lookup after evaluating
// part of it could execute the receiver, a getter or an argument twice.
func (e *Evaluator) validatePropertyBinding(b *ast.PropertyBinding, node ast.Node, write bool) Value {
	if b.Read == nil || b.Read.Member == nil || b.Read.Object == nil || b.Property == nil || e.typeSystem == nil ||
		b.Helper != nil && b.Helper.TargetType == nil {
		return e.newError(node, "missing property metadata")
	}
	for _, call := range []*ast.PropertyMethodBinding{b.Method, b.Getter} {
		if call == nil {
			continue
		}
		if call.Supplied < 0 || call.Supplied > len(call.Arguments) {
			return e.newError(node, "invalid argument count for property '%s'", b.Property.Name)
		}
		for _, arg := range call.Arguments {
			if arg == nil {
				return e.newError(node, "missing argument for property '%s'", b.Property.Name)
			}
		}
	}
	return e.checkPropertyDirection(b.Property, node, write)
}

func (e *Evaluator) checkPropertyDirection(prop *types.PropertyInfo, node ast.Node, write bool) Value {
	if prop.IsIndexed {
		if write && (prop.WriteKind == types.PropAccessField || prop.WriteKind == types.PropAccessNone && prop.WriteSpec != "") {
			return e.newError(node, "indexed property '%s' setter method '%s' not found", prop.Name, prop.WriteSpec)
		}
		if !write && (prop.ReadKind == types.PropAccessField || prop.ReadKind == types.PropAccessNone && prop.ReadSpec != "") {
			return e.newError(node, "indexed property '%s' getter method '%s' not found", prop.Name, prop.ReadSpec)
		}
	}
	if write && prop.WriteKind == types.PropAccessNone {
		return e.newError(node, readOnlyPropertyWriteMessage)
	}
	if !write && e.SemanticInfo() == nil && prop.ReadKind == types.PropAccessNone {
		return e.newError(node, "property '%s' is write-only", prop.Name)
	}
	return nil
}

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
	if _, meta := receiver.(ClassMetaValue); meta && e.SemanticInfo() == nil {
		prop := binding.Property
		shared, kind := prop.ClassReader, prop.ReadKind
		if write {
			shared, kind = prop.ClassWriter, prop.WriteKind
		}
		// In unchecked code an expression may use only lexical class
		// storage. An instance method or field needs an actual object.
		if !shared && !prop.IsClassProperty && kind != types.PropAccessExpression {
			return e.newError(site.Member, "instance required for property '%s'", prop.Name)
		}
	}
	if obj, ok := receiver.(*runtime.ObjectInstance); ok && obj.ExplicitlyFreed {
		return e.newError(property.ReceiverSite(site), "Object already destroyed")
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
	if needsClass || binding.Getter != nil && prop.ClassReader {
		return e.newError(property.ReceiverSite(binding.Read), "Object not instantiated")
	}
	// Virtual dispatch needs the object before any arguments. Either
	// side of a compound write may be the only virtual accessor.
	for _, call := range []*ast.PropertyMethodBinding{binding.Getter, binding.Method} {
		if call == nil {
			continue
		}
		_, method, failure := e.boundPropertyMethod(binding.Read, call)
		if failure != nil {
			return failure
		}
		if virtualPropertyMethod(method) {
			return e.newError(property.ReceiverSite(binding.Read), "Object not instantiated")
		}
	}
	return receiver
}

// evalPropertyMethod calls the accessor selected at the declaration. Its
// complete argument list has already been checked, including any index
// directive, the assigned expression and defaults. Keep the receiver live
// while capturing references, even if a later argument replaces its owner.
func (e *Evaluator) evalPropertyMethod(binding *ast.PropertyBinding, write bool, ctx *ExecutionContext) Value {
	site, call := binding.Read, binding.Method
	owner, method, failure := e.boundPropertyMethod(binding.Read, binding.Method)
	if failure != nil {
		return failure
	}
	decl := runtime.MethodDeclaration(method)
	receiver := e.propertyReceiver(binding, write, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return receiver
	}
	ctx.HoldTemporary(receiver)
	args, failure := e.propertyMethodArguments(site, owner, decl, call, nil, ctx)
	if failure != nil {
		return failure
	}
	return e.invokeResolvedProperty(binding, owner, method, receiver, args, write, ctx)
}

// A compound setter has already captured its indices, directive and
// computed value. Only trailing defaults remain to be evaluated.
func (e *Evaluator) propertyMethodArguments(site ast.Node, owner runtime.IClassInfo, decl *ast.FunctionDecl, call *ast.PropertyMethodBinding, prefix []Value, ctx *ExecutionContext) ([]Value, Value) {
	start := len(prefix)
	if start > call.Supplied {
		return nil, e.newError(site, "invalid property method argument count")
	}
	count := len(call.Arguments)
	if count != len(decl.Parameters) {
		return nil, e.newError(site, "wrong number of arguments: expected %d, got %d", len(decl.Parameters), count)
	}
	// Checked defaults have already been folded. In an unchecked
	// program only the supplied arguments belong to the caller.
	if e.SemanticInfo() == nil {
		count = call.Supplied
	}
	args, err := e.prepareArgsForParameters(decl.Parameters[start:count], call.Arguments[start:count], ctx)
	if start != 0 {
		args = append(prefix, args...)
	}
	if err == nil && count < len(decl.Parameters) {
		ctx.PushEnvWithParent(ctx.UnitEnv(decl.Body))
		defer ctx.PopEnv()
		e.bindClassConstantsForMethod(owner, ctx)
		args, err = e.EvaluateDefaultParameters(decl, args, ctx)
	}
	if ctx.Exception() != nil {
		return nil, e.nilValue()
	}
	if err != nil {
		var original *argumentValueError
		if errors.As(err, &original) {
			return nil, original.value
		}
		return nil, e.newError(site, "%s", err)
	}
	return args, nil
}

func virtualPropertyMethod(method *runtime.MethodMetadata) bool {
	return method.IsVirtual || method.IsOverride || method.IsAbstract
}

func (e *Evaluator) invokeResolvedProperty(binding *ast.PropertyBinding, owner runtime.IClassInfo, method *runtime.MethodMetadata, receiver Value, args []Value, write bool, ctx *ExecutionContext) Value {
	site := binding.Read
	class := e.helperReceiverClassInfo(receiver)
	if class == nil {
		if virtualPropertyMethod(method) {
			return e.newError(property.ReceiverSite(site), "Object not instantiated")
		}
		class = owner
		if _, current, ok := currentClassMetaValue(ctx); ok {
			class = current.GetClassInfo()
		}
	}
	method = inheritedPropertyGetter(owner, class, method)
	return e.invokePropertyAccessor(binding.Property, site, class, method, receiver, args, write, ctx)
}

// invokePropertyAccessor applies the same call and recursion rules to a
// checked member expression and a published property selected by RTTI.
func (e *Evaluator) invokePropertyAccessor(prop *types.PropertyInfo, site ast.Node, class runtime.IClassInfo,
	method *runtime.MethodMetadata, receiver Value, args []Value, write bool, ctx *ExecutionContext,
) Value {
	invoke := func() Value {
		// Scalar class accessors share the class-property frame, which
		// binds bare class variables to their original storage.
		if prop.IsClassProperty && !prop.IsIndexed && !prop.HasIndexValue && len(args) <= 1 {
			return e.executeClassPropertyMethod(class, method, args, site, ctx)
		}
		return e.invokePropertyMethod(receiver, class, method, args, site, ctx)
	}
	if !write {
		return e.withResolvedPropertyContext(prop, site, ctx, invoke)
	}
	props := ctx.PropContext()
	saved := props.InPropertySetter
	props.InPropertySetter = true
	defer func() { props.InPropertySetter = saved }()
	return invoke()
}

func (e *Evaluator) boundPropertyMethod(site *ast.MemberAccessExpression, call *ast.PropertyMethodBinding) (runtime.IClassInfo, *runtime.MethodMetadata, Value) {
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
	if failure := e.validatePropertyBinding(binding, stmt, true); failure != nil {
		return failure
	}
	if !compound && binding.Method != nil {
		return e.evalPropertyMethod(binding, true, ctx)
	}
	site := binding.Read
	receiver := e.propertyReceiver(binding, true, ctx)
	if isError(receiver) || ctx.Exception() != nil {
		return receiver
	}
	ctx.HoldTemporary(receiver)
	if compound && binding.Getter != nil && binding.Method != nil {
		return e.updatePropertyMethods(binding, receiver, stmt, ctx)
	}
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
		owner, method, failure := e.boundPropertyMethod(binding.Read, binding.Method)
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
	if prop.WriteKind == types.PropAccessField && (receiver == nil || runtime.KindOf(receiver) == runtime.KindNil) {
		return e.newError(property.ReceiverSite(binding.Read), "Object not instantiated")
	}
	return e.executePropertyWrite(receiver, prop, value, stmt, ctx)
}

// updatePropertyMethods shares caller operands, never accessor defaults.
// For example, P[] += x with index 7 can call Get(7, 4) and Put(7, sum, 9).
func (e *Evaluator) updatePropertyMethods(b *ast.PropertyBinding, receiver Value, stmt *ast.AssignmentStatement, ctx *ExecutionContext) Value {
	site := b.Read
	readOwner, reader, failure := e.boundPropertyMethod(site, b.Getter)
	if failure != nil {
		return failure
	}
	writeOwner, writer, failure := e.boundPropertyMethod(site, b.Method)
	if failure != nil {
		return failure
	}
	n := b.Getter.Supplied
	setter := runtime.MethodDeclaration(writer)
	if b.Method.Supplied != n+1 || len(setter.Parameters) != len(b.Method.Arguments) {
		return e.newError(site, "invalid property setter argument count")
	}
	args, failure := e.propertyMethodArguments(site, readOwner, runtime.MethodDeclaration(reader), b.Getter, nil, ctx)
	if failure != nil {
		return failure
	}
	// The last value operand must also live through the getter and RHS.
	// References keep their location and must not be dereferenced here.
	if n > 0 && n == len(args) && !setter.Parameters[n-1].ByRef {
		args[n-1] = captureOperand(args[n-1], true, ctx)
	}
	return e.updateIndexedProperty(&indexedTarget{
		read: func() Value {
			return e.invokeResolvedProperty(b, readOwner, reader, receiver, args, false, ctx)
		},
		write: func(value Value) Value {
			if setter.Parameters[n].ByRef {
				value = ctx.TemporaryReference("Value", value, nil, nil)
			}
			prefix := make([]Value, n+1)
			copy(prefix, args[:n])
			prefix[n] = value
			values, err := e.propertyMethodArguments(site, writeOwner, setter, b.Method, prefix, ctx)
			if err != nil {
				return err
			}
			return e.invokeResolvedProperty(b, writeOwner, writer, receiver, values, true, ctx)
		},
	}, stmt, ctx)
}
