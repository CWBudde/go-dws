package evaluator

import (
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
	switch ident.Normalize(fn.Name.Value) {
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
		return e.newError(fn, "unknown RTTI routine %q", fn.Name.Value)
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
			row := e.rttiRecord("TRTTIRawAttribute")
			row.SetRecordField("FType", e.rttiType(owner.Class.GetClassType(), ctx))
			row.SetRecordField("FAttribute", instance)
			attrs.AppendElement(row)
		}
	}
	return attrs
}
