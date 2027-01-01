package evaluator

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Only the checked declarations in the installed unit can get here. Keep
// script values in the evaluator, including user exceptions and references.
func (e *Evaluator) callRTTI(fn *ast.FunctionDecl, args []Value, ctx *ExecutionContext) Value {
	if err := e.HostAccess().CheckHostUnit(units.RTTIName); err != nil {
		return e.newError(fn, "%s", err)
	}
	if ctx.RTTI == nil {
		return e.newError(fn, "System.RTTI is not installed")
	}
	operation := ident.Normalize(fn.Name.Value)
	switch operation {
	case "typeof":
		var typ types.Type
		if !runtime.IsNullish(args[0]) {
			class := e.rttiClass(args[0], ctx)
			if class == nil {
				return e.newError(fn, "class reference expected")
			}
			typ = class.GetClassType()
		}
		return e.rttiType(typ, ctx)
	case "attributespending":
		return &runtime.BooleanValue{Value: ctx.RTTI.Built < len(ctx.RTTI.Classes)}
	case "buildattributes":
		return e.buildAttributes(ctx)
	default:
		if len(args) == 0 {
			return e.newError(fn, "unknown RTTI routine %q", fn.Name.Value)
		}
		attr, isObject := args[0].(*runtime.ObjectInstance)
		member, ok := ctx.RTTI.Members[attr]
		if !isObject || !ok || attr.Destroyed {
			return e.raiseNativeMethodError(fmt.Errorf("invalid RTTI descriptor"), fn, ctx)
		}
		return e.callRTTIMember(operation, *member, args[1:], fn, ctx)
	}
}

func (e *Evaluator) trackScriptClass(node *ast.ClassDecl, class runtime.IClassInfo, env *runtime.Environment, ctx *ExecutionContext) {
	unit, _ := e.typeSystem.NodeUnit(node)
	if unit != "" {
		owner, found := e.UnitRegistry().GetUnit(unit)
		if !found || owner.Host {
			return
		}
	}
	if ctx.RTTI.ByType == nil {
		ctx.RTTI.ByType = make(map[*types.ClassType]runtime.IClassInfo)
	}
	ctx.RTTI.ByType[class.GetClassType()] = class
	owner := runtime.ScriptClass{Decl: node, Class: class, Env: env, Unit: unit}
	owner.Members = append(publishedProperties(owner), publishedMethods(node, class)...)
	ctx.RTTI.Classes = append(ctx.RTTI.Classes, owner)
}

func (e *Evaluator) rttiRecord(name string) *runtime.RecordValue {
	record := e.typeSystem.LookupRecord(name)
	return runtime.NewRecordValue(record.RecordType, record.Metadata)
}

func (e *Evaluator) rttiType(typ types.Type, ctx *ExecutionContext) *runtime.RecordValue {
	id := ctx.RTTI.TypeID(typ)
	name := ""
	if id != 0 {
		if c, ok := typ.(*types.ClassType); ok {
			name = genericname.Display(c.Name)
		} else {
			name = typ.String()
		}
	}
	value := e.rttiRecord("TRTTITypeInfo")
	value.SetRecordField("FID", &runtime.IntegerValue{Value: id})
	value.SetRecordField("FName", &runtime.StringValue{Value: name})
	return value
}

func (e *Evaluator) buildAttributes(ctx *ExecutionContext) Value {
	attrs := &runtime.ArrayValue{ArrayType: e.typeSystem.LookupArrayType("TRTTIRawAttributes")}
	// One temporary owns all completed entries while constructors can still
	// fail. The unit takes its own reference only after a successful return.
	ctx.HoldTemporary(attrs)
	r := ctx.RTTI
	for _, row := range r.Tags {
		attrs.AppendElement(row)
	}
	for _, owner := range r.Classes[r.Built:] {
		if len(owner.Decl.Name.Attributes) == 0 {
			continue
		}
		scope := ctx.Clone()
		scope.SetEnv(owner.Env)
		scope.SetCurrentUnit(owner.Unit)
		for _, expr := range owner.Decl.Name.Attributes {
			instance := e.Eval(expr, scope)
			if statementFailed(instance, scope) {
				return instance
			}
			e.appendAttribute(attrs, owner.Class, instance, ctx)
		}
	}
	// Only commit after every new constructor succeeded. An exception
	// preserves the old rows and allows the entire suffix to be retried.
	r.Built = len(r.Classes)
	r.Tags = attrs.Elements[:len(attrs.Elements):len(attrs.Elements)]
	e.appendPublishedMembers(attrs, ctx)
	return attrs
}

func (e *Evaluator) appendPublishedMembers(attrs *runtime.ArrayValue, ctx *ExecutionContext) {
	if ctx.RTTI.Members == nil {
		ctx.RTTI.Members = make(map[*runtime.ObjectInstance]*runtime.ScriptMember)
	}
	tables := make(map[runtime.IClassInfo][]*runtime.MethodMetadata)
	// A partial class can have several declaration blocks but only one
	// sorted member list. Emit it at the class's first appearance.
	grouped := make(map[runtime.IClassInfo][]*runtime.ScriptMember)
	for _, owner := range ctx.RTTI.Classes {
		for i := range owner.Members {
			grouped[owner.Class] = append(grouped[owner.Class], &owner.Members[i])
		}
	}
	for _, owner := range ctx.RTTI.Classes {
		members := grouped[owner.Class]
		delete(grouped, owner.Class)
		slices.SortStableFunc(members, func(a, b *runtime.ScriptMember) int {
			return strings.Compare(ident.Normalize(a.Name), ident.Normalize(b.Name))
		})
		for _, member := range members {
			kind := "RTTIPropertyAttribute"
			if member.Method != nil {
				kind = "RTTIMethodAttribute"
				table := e.rttiMethodTable(owner.Class, tables, ctx)
				member.Slot = int64(slices.Index(table, member.Method))
			}
			if member.Descriptor == nil {
				member.Descriptor = runtime.NewObjectInstance(e.typeSystem.LookupClass(kind))
				ctx.RTTI.Members[member.Descriptor] = member
			}
			e.appendAttribute(attrs, owner.Class, member.Descriptor, ctx)
		}
	}
}

func (e *Evaluator) appendAttribute(attrs *runtime.ArrayValue, owner runtime.IClassInfo, instance Value, ctx *ExecutionContext) {
	row := e.rttiRecord("TRTTIRawAttribute")
	row.SetRecordField("FType", e.rttiType(owner.GetClassType(), ctx))
	row.SetRecordField("FAttribute", instance)
	attrs.AppendElement(row)
}

// "published" grants public access. The parser also retains the original
// visibility sections, including transitions back to plain "public".
func isPublished(decl *ast.ClassDecl, name *ast.Identifier, visibility ast.Visibility) bool {
	if visibility != ast.VisibilityPublic || name == nil {
		return false
	}
	sections := decl.VisibilitySections
	i := sort.Search(len(sections), func(i int) bool { return sections[i].Pos.Offset > name.Pos().Offset })
	return i > 0 && sections[i-1].Specifier == "published"
}

func (e *Evaluator) callRTTIMember(operation string, member runtime.ScriptMember, args []Value, node ast.Node, ctx *ExecutionContext) Value {
	if operation != "symbolname" && operation != "symboltype" {
		isMethod := operation == "methodslot" || operation == "methodinfo" || operation == "invokemethod"
		if isMethod != (member.Method != nil) {
			return e.raiseNativeMethodError(fmt.Errorf("wrong RTTI descriptor kind"), node, ctx)
		}
	}
	switch operation {
	case "symbolname":
		return &runtime.StringValue{Value: member.Name}
	case "symboltype":
		return e.rttiType(member.Type(), ctx)
	case "methodinfo":
		return &runtime.IntegerValue{Value: member.Flags}
	case "methodslot":
		return &runtime.IntegerValue{Value: member.Slot}
	case "invokemethod":
		return e.invokeRTTIMethod(member, args[0], args[1], node, ctx)
	case "propertycapabilities":
		var mask int64
		if member.Property.ReadKind != types.PropAccessNone {
			mask |= 1
		}
		if member.Property.WriteKind != types.PropAccessNone {
			mask |= 2
		}
		return &runtime.IntegerValue{Value: mask}
	case "readproperty", "writeproperty":
		return e.accessRTTIProperty(member, args, node, ctx)
	default:
		return e.newError(node, "unknown RTTI operation %q", operation)
	}
}

// The TClass parameter of TypeOf can be supplied by an instance.
func (e *Evaluator) rttiClass(value Value, ctx *ExecutionContext) runtime.IClassInfo {
	switch v := unwrapTypeCast(unwrapVariant(value)).(type) {
	case ClassMetaValue:
		return v.GetClassInfo()
	case *runtime.TypeMetaValue:
		// Transparent aliases are represented as type values even when
		// assigned to TClass. Resolve the declared class before its name.
		switch t := types.GetUnderlyingType(v.TypeInfo).(type) {
		case *types.ClassType:
			return e.rttiClassInfo(t, ctx)
		case *types.ClassOfType:
			return e.rttiClassInfo(t.ClassType, ctx)
		}
	case *runtime.ObjectInstance:
		if v != nil && !v.Destroyed {
			return v.Class
		}
	}
	return nil
}

func (e *Evaluator) rttiClassInfo(typ *types.ClassType, ctx *ExecutionContext) runtime.IClassInfo {
	if typ == nil {
		return nil
	}
	if class := ctx.RTTI.ByType[typ]; class != nil {
		return class
	}
	// The built-in metaclass TClass refers to TObject, which has no
	// script declaration. Its runtime class is in the system registry.
	return e.typeSystem.LookupClass(typ.Name)
}

func derivesFromClass(class, owner runtime.IClassInfo) bool {
	for c := class; c != nil; c = c.GetParent() {
		if c == owner {
			return true
		}
	}
	return false
}

// Compare runtime class identity along the actual inheritance chain. Two
// units may each declare a private class of the same name.
func rttiReceiver(value Value, owner runtime.IClassInfo) *runtime.ObjectInstance {
	obj, ok := unwrapTypeCast(unwrapVariant(value)).(*runtime.ObjectInstance)
	if !ok || obj == nil || obj.Destroyed || !derivesFromClass(obj.Class, owner) {
		return nil
	}
	return obj
}

// Dynamic calls need the same conversions as statically typed storage,
// followed by an explicit check when no conversion applies.
func (e *Evaluator) rttiArgument(value Value, target types.Type, node ast.Node, ctx *ExecutionContext) Value {
	inner := unwrapTypeCast(unwrapVariant(value))
	underlying := types.GetUnderlyingType(target)
	switch t := underlying.(type) {
	case *types.FunctionPointerType:
		return e.rttiHandler(inner, t, false, node, ctx)
	case *types.MethodPointerType:
		return e.rttiHandler(inner, &t.FunctionPointerType, true, node, ctx)
	case *types.ClassOfType:
		if runtime.IsNullish(inner) {
			return e.nilValue()
		}
		class, ok := e.rttiClass(inner, ctx).(*runtime.ClassInfo)
		if !ok || !derivesFromClass(class, e.rttiClassInfo(t.ClassType, ctx)) {
			return e.raiseNativeMethodError(fmt.Errorf("incompatible RTTI class, expected %s", target), node, ctx)
		}
		return &runtime.ClassValue{ClassInfo: class}
	}
	// Scalar Variant conversions, such as a numeric string passed to an
	// Integer, require the box. Validate its payload if conversion fails.
	source := inner
	if isVariantOperand(value) {
		switch underlying {
		case types.INTEGER, types.FLOAT, types.BOOLEAN, types.STRING:
			source = value
		}
	}
	if converted, ok := e.TryImplicitConversion(source, target, ctx); ok {
		return converted
	}
	if ctx.Exception() != nil {
		return e.nilValue()
	}
	// Private classes in different units can have identical display names.
	// Check an exact script identity before the general name-based rules.
	compatible := types.IsCompatible(runtime.LanguageType(inner), target)
	if class, ok := underlying.(*types.ClassType); ok && !runtime.IsNullish(inner) {
		if owner := ctx.RTTI.ByType[class]; owner != nil {
			compatible = rttiReceiver(inner, owner) != nil
		}
	}
	if compatible {
		return inner
	}
	return e.raiseNativeMethodError(fmt.Errorf("incompatible RTTI value, expected %s", target), node, ctx)
}

// Check the original signature before a typed store can supply a missing
// one. An "of object" slot also needs a receiver unless it is being cleared.
func (e *Evaluator) rttiHandler(value Value, signature *types.FunctionPointerType, bound bool, node ast.Node, ctx *ExecutionContext) Value {
	handler, valid := value.(*runtime.FunctionPointerValue)
	if runtime.IsNullish(value) || handler != nil && handler.IsNil() {
		return &runtime.FunctionPointerValue{PointerType: signature}
	}
	if !valid || handler == nil || bound && !handler.HasSelfObject() || !ctx.RTTI.AcceptsHandler(signature, handler.PointerType) {
		return e.raiseNativeMethodError(fmt.Errorf("incompatible RTTI handler, expected %s", signature), node, ctx)
	}
	return handler
}
