package evaluator

import (
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// indexedClassPropertyKnown classifies without executing the receiver. Generic
// array/string assignments must retain their existing RHS-first evaluation.
func (e *Evaluator) indexedClassPropertyKnown(receiver ast.Expression, name string, ctx *ExecutionContext) bool {
	// TypeCastAccessor indexing needs a separate selected static-owner path.
	if call, ok := receiver.(*ast.CallExpression); ok && e.typeSystem != nil {
		if id, ok := call.Function.(*ast.Identifier); ok && e.typeSystem.HasClass(id.Value) {
			return false
		}
	}
	if class := e.indexedPropertyReceiverClass(receiver, ctx); class != nil {
		return classHasCapturableProperty(class, name)
	}
	if value, found := e.peekClassReceiver(receiver, ctx); found {
		if accessor, ok := value.(ObjectValue); ok {
			if named, ok := accessor.(PropertyAccessor); ok {
				if name == "" {
					return capturablePropertyMetadata(named.GetDefaultProperty())
				}
				prop := named.LookupProperty(name)
				return capturablePropertyMetadata(prop)
			}
		}
		if class, ok := value.(ClassMetaValue); ok && class.GetClassInfo() != nil {
			prop := class.GetClassInfo().LookupProperty(name)
			return capturablePropertyMetadata(prop)
		}
	}
	return e.uncheckedIndexedPropertyReceiverKnown(receiver, name, ctx)
}

func (e *Evaluator) indexedPropertyReceiverClass(receiver ast.Expression, ctx *ExecutionContext) *types.ClassType {
	if typ := e.resolvedExpressionType(receiver, ctx); typ != nil {
		switch typ := types.GetUnderlyingType(typ).(type) {
		case *types.ClassType:
			return typ
		case *types.ClassOfType:
			return typ.ClassType
		}
	}
	return nil
}

func classHasCapturableProperty(class *types.ClassType, name string) bool {
	if name != "" {
		prop, ok := class.GetProperty(name)
		return ok && capturableIndexedProperty(prop)
	}
	return capturableIndexedProperty(defaultClassProperty(class))
}

func defaultClassProperty(class *types.ClassType) *types.PropertyInfo {
	for current := class; current != nil; current = current.Parent {
		for _, prop := range current.Properties {
			if prop != nil && prop.IsDefault {
				return prop
			}
		}
	}
	return nil
}

func (e *Evaluator) uncheckedIndexedPropertyReceiverKnown(receiver ast.Expression, name string, ctx *ExecutionContext) bool {
	// An unchecked named routine still has a declared return annotation.
	function := receiver
	if call, ok := receiver.(*ast.CallExpression); ok {
		function = call.Function
	}
	if id, ok := function.(*ast.Identifier); ok && e.typeSystem != nil {
		declarations := e.typeSystem.LookupFunctions(id.Value)
		if local := e.lookupLocalFunctions(id.Value, ctx); local != nil {
			declarations = local.Decls
		}
		if value, found := ctx.Env().Get(id.Value); found {
			if callable, ok := value.(FunctionPointerCallable); ok {
				if decl, ok := callable.GetFunctionDecl().(*ast.FunctionDecl); ok {
					declarations = []*ast.FunctionDecl{decl}
				}
			}
		}
		if len(declarations) == 0 {
			return false
		}
		for _, decl := range declarations {
			annotation, ok := decl.ReturnType.(*ast.TypeAnnotation)
			if !ok {
				return false
			}
			class := e.typeSystem.LookupClass(annotation.Name)
			if class == nil {
				return false
			}
			var prop *runtime.PropertyInfo
			if name == "" {
				prop = class.GetDefaultProperty()
			} else {
				prop = class.LookupProperty(name)
			}
			if !capturablePropertyMetadata(prop) {
				return false
			}
		}
		return true
	}
	return false
}

// indexedTarget closes over one captured receiver and argument list. A plain
// assignment uses only write. A compound assignment first calls read, then
// evaluates the RHS, and passes the result to write using the same locations.
type indexedTarget struct {
	read        func() Value
	write       func(Value) Value
	writerByRef bool
}

func (e *Evaluator) captureIndexedPropertyTarget(target *ast.IndexExpression, stmt *ast.AssignmentStatement, ctx *ExecutionContext) (*indexedTarget, Value) {
	if binding := e.recordIndexBinding(target, ctx); binding != nil {
		record, err := e.prepareRecordIndex(target, binding, true, ctx)
		if err != nil || ctx.Exception() != nil {
			return nil, err
		}
		return &indexedTarget{
			writerByRef: record.writerByRef,
			read:        func() Value { return e.readRecordIndex(record, target, ctx) },
			write:       func(value Value) Value { return e.writeRecordIndex(record, value, stmt, ctx) },
		}, nil
	}
	if obj, prop, indices, handled, err := e.resolveInterfaceIndexedProperty(target, ctx); handled {
		if err != nil || ctx.Exception() != nil {
			return nil, err
		}
		return &indexedTarget{
			read:  func() Value { return e.readInterfaceIndexedProperty(obj, prop, indices, target, ctx) },
			write: func(value Value) Value { return e.writeInterfaceIndexedProperty(obj, prop, indices, value, stmt, ctx) },
		}, nil
	}
	return e.captureIndexedClassPropertyTarget(target, stmt, ctx)
}

// indexedClassPropertyTarget distinguishes a named writer (obj.Entries[i])
// from a default writer on a scalar member result (outer.Sub[i]). Neither
// classification may execute the receiver.
func (e *Evaluator) indexedClassPropertyTarget(target *ast.IndexExpression, ctx *ExecutionContext) (ast.Expression, string, []ast.Expression) {
	base, indices := propertyIndexGroup(target)
	if member, ok := base.(*ast.MemberAccessExpression); ok {
		if e.indexedClassPropertyKnown(member.Object, member.Member.Value, ctx) {
			return member.Object, member.Member.Value, indices
		}
	}
	if e.indexedClassPropertyKnown(base, "", ctx) {
		return base, "", indices
	}
	return nil, "", nil
}

// captureIndexedClassPropertyTarget retains the selected descriptor and caller
// storage through RHS evaluation. Unsupported targets remain on the old path.
func (e *Evaluator) captureIndexedClassPropertyTarget(target *ast.IndexExpression, stmt *ast.AssignmentStatement, ctx *ExecutionContext) (*indexedTarget, Value) {
	receiver, name, expressions := e.indexedClassPropertyTarget(target, ctx)
	if receiver == nil {
		return nil, nil
	}
	obj := e.Eval(receiver, ctx)
	obj = e.normalizeMemberReceiver(obj, receiver, target, ctx)
	if isError(obj) || ctx.Exception() != nil {
		return nil, obj
	}
	if runtime.KindOf(obj) == runtime.KindNil {
		return e.captureNilIndexedSetter(obj, receiver, name, expressions, target, ctx)
	}
	ctx.HoldTemporary(obj)
	descriptor := lookupIndexedPropertyDescriptor(obj, name)
	class, isClass := obj.(ClassMetaValue)
	var classProperty *runtime.PropertyInfo
	if isClass && class.GetClassInfo() != nil {
		classProperty = class.GetClassInfo().LookupProperty(name)
	}
	if classProperty != nil {
		prop, ok := unwrapPropertyInfo(classProperty.Impl)
		if !ok {
			return nil, e.newError(target, "invalid property info type")
		}
		indices, err := e.preparePropertyIndices(prop, expressions, target, ctx)
		if err != nil || ctx.Exception() != nil {
			return nil, err
		}
		return &indexedTarget{
			read: func() Value {
				result, _ := e.evalClassMetaIndexedPropertyValues(obj, class, name, indices, target, ctx)
				return result
			},
			write: func(value Value) Value {
				result, _ := e.evalClassMetaIndexedPropertyWriteDescriptor(obj, class, classProperty, indices, value, stmt, ctx)
				return result
			},
		}, nil
	}
	if descriptor == nil {
		return nil, e.newError(target, "indexed property '%s' not found", name)
	}
	prop, ok := unwrapPropertyInfo(descriptor.Impl)
	if !ok {
		return nil, e.newError(target, "invalid property info type")
	}
	indices, err := e.preparePropertyIndices(prop, expressions, target, ctx)
	if err != nil || ctx.Exception() != nil {
		return nil, err
	}
	return &indexedTarget{
		read: func() Value {
			return e.executeIndexedPropertyRead(obj, prop, indices, target, ctx)
		},
		write: func(value Value) Value {
			return e.evalIndexedPropertyAssignmentDescriptor(obj, descriptor, indices, value, stmt, ctx)
		},
	}, nil
}

// A nonvirtual indexed setter can be dispatched statically with nil Self.
// Evaluate the index arguments before the RHS, then enter the method with
// the original nil receiver so any field access still fails in the body.
func (e *Evaluator) captureNilIndexedSetter(obj Value, receiver ast.Expression, name string, expressions []ast.Expression, target *ast.IndexExpression, ctx *ExecutionContext) (*indexedTarget, Value) {
	class := e.staticClassInfoForNilReceiver(obj, receiver)
	if class == nil {
		return nil, e.newError(target, "%s", e.nilReceiverMessage(obj, receiver, ctx))
	}
	descriptor := indexedClassDescriptor(class, name)
	if descriptor == nil {
		return nil, e.newError(target, "indexed property '%s' not found", name)
	}
	prop, ok := unwrapPropertyInfo(descriptor)
	if !ok {
		return nil, e.newError(target, "invalid property info type")
	}
	indices, err := e.preparePropertyIndices(prop, expressions, target, ctx)
	if err != nil || ctx.Exception() != nil {
		return nil, err
	}
	return &indexedTarget{
		read: func() Value {
			method := class.LookupMethod(prop.ReadSpec)
			if method == nil || !isNonVirtualInstanceMethod(class, method) {
				return e.newError(target, "%s", e.nilReceiverMessage(obj, receiver, ctx))
			}
			return e.withResolvedPropertyContext(prop, target, ctx, func() Value {
				return e.executeInheritedPropertyGetter(obj, class, method, prop, target, indices, ctx)
			})
		},
		write: func(value Value) Value {
			return e.writeNilProperty(obj, receiver, class, prop, indices, value, target, ctx)
		},
	}, nil
}

func indexedClassDescriptor(class runtime.IClassInfo, name string) *runtime.PropertyInfo {
	if name == "" {
		return class.GetDefaultProperty()
	}
	return class.LookupProperty(name)
}

func (e *Evaluator) writeNilProperty(obj Value, receiver ast.Expression, class runtime.IClassInfo, prop *types.PropertyInfo, indices []Value, value Value, node ast.Node, ctx *ExecutionContext) Value {
	if class == nil {
		return e.newError(node, "%s", e.nilReceiverMessage(obj, receiver, ctx))
	}
	method := class.LookupMethod(prop.WriteSpec)
	if method == nil || !isNonVirtualInstanceMethod(class, method) {
		return e.newError(node, "%s", e.nilReceiverMessage(obj, receiver, ctx))
	}
	if !prop.IsIndexed {
		value = e.coerceTypedStorageValue(value, prop.Type, ctx)
		if isError(value) || ctx.Exception() != nil {
			return value
		}
	}
	args, err := e.indexedAccessorArgs(prop, indices, node, value)
	if err != nil {
		return err
	}
	propCtx := ctx.PropContext()
	saved := propCtx.InPropertySetter
	propCtx.InPropertySetter = true
	defer func() { propCtx.InPropertySetter = saved }()
	result := e.executeMethodWithClassInfo(obj, class, method, args, ctx)
	if isError(result) {
		return result
	}
	return value
}

// lookupIndexedPropertyDescriptor selects the named or default descriptor from
// the captured receiver, without evaluating any source expression.
func lookupIndexedPropertyDescriptor(obj Value, name string) *runtime.PropertyDescriptor {
	accessor, ok := obj.(PropertyAccessor)
	if !ok {
		return nil
	}
	if name == "" {
		return accessor.GetDefaultProperty()
	}
	return accessor.LookupProperty(name)
}

// peekClassReceiver reads plain storage only; properties and callable receivers
// are deliberately excluded because their evaluation can execute script code.
func (e *Evaluator) peekClassReceiver(expr ast.Expression, ctx *ExecutionContext) (Value, bool) {
	switch expr := expr.(type) {
	case *ast.Identifier:
		value, found := ctx.Env().Get(expr.Value)
		if found && value != nil {
			return value, true
		}
	case *ast.MemberAccessExpression:
		value, found := e.peekClassReceiver(expr.Object, ctx)
		if object, ok := value.(ObjectValue); found && ok {
			if !object.HasProperty(expr.Member.Value) {
				field := object.GetField(expr.Member.Value)
				return field, field != nil
			}
		}
	}
	return nil, false
}

func capturableIndexedProperty(prop *types.PropertyInfo) bool {
	// Indexed field writes have no supported evaluator dispatch. Leave their
	// historical path untouched until the independent field-writer slice.
	return prop != nil && prop.IsIndexed && prop.WriteKind != types.PropAccessField
}

func capturablePropertyMetadata(metadata any) bool {
	switch metadata := metadata.(type) {
	case *runtime.PropertyInfo:
		if metadata == nil {
			return false
		}
	case *runtime.PropertyDescriptor:
		if metadata == nil {
			return false
		}
	}
	prop, ok := unwrapPropertyInfo(metadata)
	return ok && capturableIndexedProperty(prop)
}
