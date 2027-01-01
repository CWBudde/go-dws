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
			class, ok := args[0].(interface{ GetClassInfo() runtime.IClassInfo })
			if !ok || class.GetClassInfo() == nil {
				return e.newError(fn, "class reference expected")
			}
			typ = class.GetClassInfo().GetClassType()
		}
		return e.rttiType(typ, ctx)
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
		return e.callRTTIMember(operation, member, args[1:], fn, ctx)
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
	ctx.RTTI.Classes = append(ctx.RTTI.Classes, runtime.ScriptClass{Decl: node, Class: class, Env: env, Unit: unit})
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
	for _, owner := range ctx.RTTI.Classes {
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
	ctx.RTTI.Members = make(map[*runtime.ObjectInstance]runtime.ScriptMember)
	for _, owner := range ctx.RTTI.Classes {
		members := publishedProperties(owner)
		slices.SortStableFunc(members, func(a, b runtime.ScriptMember) int {
			return strings.Compare(ident.Normalize(a.Property.Name), ident.Normalize(b.Property.Name))
		})
		for _, member := range members {
			attr := runtime.NewObjectInstance(e.typeSystem.LookupClass("RTTIPropertyAttribute"))
			ctx.RTTI.Members[attr] = member
			e.appendAttribute(attrs, owner.Class, attr, ctx)
		}
	}
	return attrs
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
	switch operation {
	case "symbolname":
		return &runtime.StringValue{Value: member.Property.Name}
	case "symboltype":
		return e.rttiType(member.Property.Type, ctx)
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

// Compare runtime class identity along the actual inheritance chain. Two
// units may each declare a private class of the same name.
func rttiReceiver(value Value, owner runtime.IClassInfo) *runtime.ObjectInstance {
	obj, ok := unwrapVariant(value).(*runtime.ObjectInstance)
	if !ok || obj == nil || obj.Destroyed {
		return nil
	}
	for c := obj.Class; c != nil; c = c.GetParent() {
		if c == owner {
			return obj
		}
	}
	return nil
}

// Dynamic calls need the same conversions as statically typed storage,
// followed by an explicit check when no conversion applies.
func (e *Evaluator) rttiArgument(value Value, target types.Type, node ast.Node, ctx *ExecutionContext) Value {
	inner := unwrapVariant(value)
	if converted, ok := e.TryImplicitConversion(inner, target, ctx); ok {
		return converted
	}
	if ctx.Exception() != nil {
		return e.nilValue()
	}
	if types.IsCompatible(runtime.LanguageType(inner), target) {
		return inner
	}
	return e.raiseNativeMethodError(fmt.Errorf("incompatible RTTI value, expected %s", target), node, ctx)
}
