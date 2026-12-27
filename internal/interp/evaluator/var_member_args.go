package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// memberStorageReference resolves a plain field or shared class variable
// for both builtins and var arguments. Properties keep their accessor path.
func (e *Evaluator) memberStorageReference(receiver Value, member *ast.MemberAccessExpression, ctx *ExecutionContext) *runtime.ReferenceValue {
	name := member.Member.Value
	if cast, ok := receiver.(TypeCastAccessor); ok {
		if obj, ok := cast.GetWrappedValue().(ObjectValue); ok && !obj.HasProperty(name) {
			return e.objectStorageReference(obj, name, cast.GetStaticTypeName())
		}
	}
	if obj, ok := receiver.(ObjectValue); ok {
		if obj.HasProperty(name) {
			return nil
		}
		return e.objectStorageReference(obj, name, e.staticClassNameOf(member.Object, ctx))
	}
	if record, ok := receiver.(*runtime.RecordValue); ok {
		if _, exists := record.GetRecordField(name); exists {
			return runtime.NewStorageReference(member.String(), func() (Value, error) {
				value, _ := record.GetRecordField(name)
				return value, nil
			}, func(value Value) error {
				record.SetRecordField(name, cloneIfCopyable(value))
				return nil
			}).WithOwner(record)
		}
		receiver = e.recordTypeValueOf(record, ctx)
	}
	if fields, key := staticMemberSlot(receiver, name); fields != nil {
		return e.staticFieldReference(fields, key)
	}
	return nil
}

// staticMemberSlot finds the declaring type's storage for a class variable.
func staticMemberSlot(receiver Value, name string) (map[string]Value, string) {
	switch owner := receiver.(type) {
	case ClassMetaValue:
		return classVarSlot(owner.GetClassInfo(), name)
	case *runtime.RecordTypeValue:
		if owner != nil {
			key := ident.Normalize(name)
			if _, ok := owner.ClassVars[key]; ok {
				return owner.ClassVars, key
			}
		}
	}
	return nil, ""
}

// implicitMemberReference follows the same lookup order as a bare read
// after lexical bindings have been ruled out.
func (e *Evaluator) implicitMemberReference(name string, ctx *ExecutionContext) *runtime.ReferenceValue {
	self, _ := ctx.Env().Get("Self")
	if obj, ok := self.(ObjectValue); ok {
		if ref := e.objectStorageReference(obj, name, currentMethodClassName(ctx)); ref != nil {
			return ref
		}
	}
	if _, meta, ok := currentClassMetaValue(ctx); ok {
		if fields, key := classVarSlot(meta.GetClassInfo(), name); fields != nil {
			return e.staticFieldReference(fields, key)
		}
	}
	return nil
}

// Capture the declaring class before entering the callee. A subclass can
// declare a distinct field with the same name.
func (e *Evaluator) objectStorageReference(obj ObjectValue, name, className string) *runtime.ReferenceValue {
	if !objectFieldDeclared(obj, name) {
		if fields, key := classVarSlot(e.classInfoForMethodSelf(obj), name); fields != nil {
			return e.staticFieldReference(fields, key)
		}
		return nil
	}

	return runtime.NewStorageReference(name, func() (Value, error) {
		if value := getFieldWithStaticClass(obj, name, className); value != nil {
			return value, nil
		}
		return &runtime.NilValue{}, nil
	}, func(value Value) error {
		if inst, ok := obj.(*runtime.ObjectInstance); ok {
			inst.SetFieldFromClass(name, value, className)
			return nil
		}
		if setter, ok := obj.(ObjectFieldSetter); ok {
			setter.SetField(name, value)
			return nil
		}
		return fmt.Errorf("object does not support field assignment")
	}).WithOwner(obj)
}

// prepareCapturedMemberArgument retains one receiver for a member var argument.
// Plain object fields remain live: writes through another alias or a later
// argument must be visible when the callee reads its var parameter.
func (e *Evaluator) prepareCapturedMemberArgument(member *ast.MemberAccessExpression, ctx *ExecutionContext) (Value, error) {
	receiver := e.resolveLValueContainer(member.Object, ctx)
	if err := argumentEvaluationError(receiver, ctx); err != nil {
		return nil, err
	}
	if ref, ok := receiver.(ReferenceAccessor); ok {
		value, err := ref.Dereference()
		if err != nil {
			return nil, err
		}
		receiver = value
	}
	ctx.HoldTemporary(receiver)
	if ref := e.memberStorageReference(receiver, member, ctx); ref != nil {
		return ref, nil
	}
	current, assign, err := e.evaluateResolvedMemberTarget(member, receiver, ctx, false)
	if err != nil {
		return nil, fmt.Errorf("var parameter requires a variable, got %T", member)
	}
	if err := argumentEvaluationError(current, ctx); err != nil {
		return nil, err
	}
	if ref, ok := current.(ReferenceAccessor); ok {
		return ref, nil
	}
	return ctx.TemporaryReference(member.String(), current, receiver, runtime.SetterCallback(assign)), nil
}

// objectFieldDeclared reports whether obj has a plain field of the given name,
// using class metadata so a declared but not yet initialized field counts.
func objectFieldDeclared(obj ObjectValue, fieldName string) bool {
	if obj.GetField(fieldName) != nil {
		return true
	}
	inst, ok := obj.(*runtime.ObjectInstance)
	return ok && inst.Class != nil && inst.Class.FieldExists(ident.Normalize(fieldName))
}
