package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// analyzeAttributes uses the same constructor lookup as a new expression.
// DWScript resolves [Audit] to AuditAttribute first if it is an attribute class.
func (a *Analyzer) analyzeAttributes(name *ast.Identifier) {
	if name == nil || len(name.Attributes) == 0 {
		return
	}
	base := a.getClassType("TCustomAttribute")
	for _, attr := range name.Attributes {
		expr, ok := attr.(*ast.NewExpression)
		if !ok {
			a.analyzeExpression(attr)
			a.addStructuredError(NewGenericError(attr.Pos(), "Attribute constructor expected"))
			continue
		}
		call := *expr
		call.Token.Literal = "new"
		pos := expr.OperandPos
		if expr.ClassName != nil {
			pos = expr.ClassName.Token.Pos
			if short := a.getClassType(expr.ClassName.Value + "Attribute"); types.IsSubclassOf(short, base) {
				target := *expr.ClassName
				target.Value = short.Name
				call.ClassName = &target
			}
		}
		typ := a.analyzeNewExpression(&call)
		class, isClass := types.GetUnderlyingType(typ).(*types.ClassType)
		if !isClass || !types.IsSubclassOf(class, base) {
			a.addStructuredError(NewGenericError(pos, "Subclass of TCustomAttribute expected"))
			continue
		}
		// The synthetic "new" is local to checking. Bind the real source
		// node so specializations and imported units keep both the selected
		// constructor and the spelling used by the formatter.
		a.semanticInfo.SetResolvedType(expr, class)
		if binding, ok := a.semanticInfo.GetOverload(&call); ok {
			a.semanticInfo.SetOverload(expr, binding)
		}
	}
}
