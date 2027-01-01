package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Fields are direct properties with an explicit storage owner. This also
// keeps a hidden base field distinct from a subclass field of the same name.
func publishedProperties(owner runtime.ScriptClass) []runtime.ScriptMember {
	var members []runtime.ScriptMember
	class := owner.Class.GetClassType()
	for _, field := range owner.Decl.Fields {
		if field.IsClassVar || !isPublished(owner.Decl, field.Name, field.Visibility) {
			continue
		}
		name := field.Name.Value
		typ, ok := class.GetField(name)
		if !ok {
			continue
		}
		prop := &types.PropertyInfo{Name: name, Type: typ,
			ReadKind: types.PropAccessField, ReadStorage: types.PropStorageField,
			ReadSpec: name, ReadOwner: class.Name,
		}
		if !field.ReadOnly {
			prop.WriteKind = types.PropAccessField
			prop.WriteSpec = name
			prop.WriteOwner = class.Name
		}
		members = append(members, runtime.ScriptMember{Owner: owner.Class, Name: prop.Name, Property: prop})
	}
	for _, decl := range owner.Decl.Properties {
		if decl.IsExternal || decl.IsClassProperty || !isPublished(owner.Decl, decl.Name, decl.Visibility) {
			continue
		}
		prop, ok := class.GetProperty(decl.Name.Value)
		if !ok || prop.IsIndexed {
			continue
		}
		members = append(members, runtime.ScriptMember{Owner: owner.Class, Name: prop.Name, Property: prop})
	}
	return members
}

func (e *Evaluator) accessRTTIProperty(member runtime.ScriptMember, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	prop := member.Property
	receiver := rttiReceiver(args[0], member.Owner)
	if receiver == nil {
		return e.raiseNativeMethodError(fmt.Errorf("invalid receiver for %s.%s", member.Owner.GetName(), prop.Name), node, ctx)
	}
	if len(args) == 1 {
		if prop.ReadKind == types.PropAccessNone {
			return e.raiseNativeMethodError(fmt.Errorf("property %q is write-only", prop.Name), node, ctx)
		}
		value := e.invokePublishedProperty(member, receiver, node, ctx)
		if statementFailed(value, ctx) {
			return value
		}
		return runtime.BoxVariant(value)
	}
	if prop.WriteKind == types.PropAccessNone {
		return e.raiseNativeMethodError(fmt.Errorf("property %q is read-only", prop.Name), node, ctx)
	}
	value := e.rttiArgument(args[1], prop.Type, node, ctx)
	if statementFailed(value, ctx) {
		return value
	}
	result := e.invokePublishedProperty(member, receiver, node, ctx, value)
	if statementFailed(result, ctx) {
		return result
	}
	return &runtime.StringValue{}
}

// Start lookup at the accessor's declared owner. A same-named method in a
// derived class can start an independent virtual chain.
func (e *Evaluator) invokePublishedProperty(member runtime.ScriptMember, receiver *runtime.ObjectInstance,
	site ast.Node, ctx *ExecutionContext, value ...Value,
) Value {
	prop := member.Property
	write := len(value) > 0
	name, ownerName := prop.ReadSpec, prop.ReadOwner
	if write {
		if prop.WriteKind != types.PropAccessMethod {
			return e.executePropertyWrite(receiver, prop, value[0], site, ctx)
		}
		name, ownerName = prop.WriteSpec, prop.WriteOwner
	} else if prop.ReadKind != types.PropAccessMethod {
		return e.executePropertyRead(receiver, prop, site, ctx)
	}

	args, failure := e.indexedAccessorArgs(prop, nil, site, value...)
	if failure != nil {
		return failure
	}
	for owner := member.Owner; owner != nil; owner = owner.GetParent() {
		if !ident.Equal(owner.GetName(), ownerName) {
			continue
		}
		method := owner.LookupMethod(name)
		if method == nil {
			method = owner.LookupClassMethod(name)
		}
		if method == nil {
			break
		}
		method = inheritedPropertyGetter(owner, receiver.Class, method)
		return e.invokePropertyAccessor(prop, site, receiver.Class, method, receiver, args, write, ctx)
	}
	return e.newError(site, "property accessor %s.%s not found", ownerName, name)
}
