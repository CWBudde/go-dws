package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// SetFilterScript installs the JavaScript language extension before
// analyzing a pas2js section or a unit that belongs to it.
func (a *Analyzer) SetFilterScript(enabled bool) {
	if !enabled || a.filterScript {
		return
	}
	a.filterScript = true
	object := types.NewClassType("JObject", a.getClassType("TObject"))
	object.IsExternal = true
	object.ExternalName = "Object"
	a.registerBuiltinType("JObject", object)
}

func (a *Analyzer) jsExternalClass(class *types.ClassType) bool {
	return class.IsExternal && (a.filterScript || a.semanticInfo.ConditionalDefined("JS_CODEGEN"))
}

// Script Variants can hold a JavaScript function or a method receiver.
// The host supplies the signature, but the arguments still need checking.
func (a *Analyzer) analyzeScriptCall(args []ast.Expression) types.Type {
	for _, arg := range args {
		a.analyzeExpression(arg)
	}
	return types.VARIANT
}

// externalPropertyReceiver commits the implicit zero-argument call only for
// a declared external property. Lookup must remain on the selected symbol,
// since a local or a host function can share the property's spelling.
func (a *Analyzer) externalPropertyReceiver(object ast.Expression, actual, preview types.Type) types.Type {
	id, ok := object.(*ast.Identifier)
	if !ok || actual == preview {
		return actual
	}
	class, ok := types.GetUnderlyingType(preview).(*types.ClassType)
	if !ok || !a.jsExternalClass(class) {
		return actual
	}
	sym, ok := a.symbols.Resolve(id.Value)
	if !ok || sym.externalProperty == nil || sym.IsOverloadSet {
		return actual
	}
	a.semanticInfo.SetUnitRoutine(id, sym.externalProperty)
	a.semanticInfo.SetImplicitCall(id)
	a.semanticInfo.SetResolvedType(id, preview)
	return class
}

// jsExternalVariantRead follows a property/index chain to a checked external
// method returning a Variant. In the JS profile this value can expose dynamic
// fields. Keep ordinary Variant variables and script results statically checked.
func (a *Analyzer) jsExternalVariantRead(object ast.Expression) bool {
	for {
		switch expr := object.(type) {
		case *ast.GroupedExpression:
			object = expr.Expression
		case *ast.IndexExpression:
			object = expr.Left
		case *ast.MemberAccessExpression:
			object = expr.Object
		case *ast.MethodCallExpression:
			class, ok := types.GetUnderlyingType(a.semanticInfo.GetResolvedType(expr.Object)).(*types.ClassType)
			if !ok || !a.jsExternalClass(class) || !class.HasMethod(expr.Method.Value) {
				return false
			}
			sig, ok := a.semanticInfo.GetResolvedType(expr.Method).(*types.FunctionType)
			return ok && types.GetUnderlyingType(sig.ReturnType) == types.VARIANT
		default:
			return false
		}
	}
}
