package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ============================================================================
// Basic Math Built-in Function Analysis
// ============================================================================

// analyzeAbs analyzes the Abs built-in function.
// Abs takes one numeric or Variant argument and returns the same type.
func (a *Analyzer) analyzeAbs(args []ast.Expression, callExpr *ast.CallExpression) types.Type {
	if len(args) != 1 {
		a.addNoOverloadedVersion("Abs", callNamePos(callExpr.Function, callExpr.Token.Pos))
		return types.INTEGER
	}
	return a.absResult(a.analyzeExpression(args[0]), callExpr)
}

// absResult preserves the scalar result type even when an imported overload
// makes the call go through the general (Variant) registry signature.
func (a *Analyzer) absResult(argType types.Type, callExpr *ast.CallExpression) types.Type {
	if argType != nil {
		underlying := types.GetUnderlyingType(argType)
		// A Variant operand is resolved to Integer or Float at runtime.
		if underlying == types.VARIANT {
			return types.VARIANT
		}
		if underlying != types.INTEGER && underlying != types.FLOAT {
			a.addNoOverloadedVersion("Abs", callNamePos(callExpr.Function, callExpr.Token.Pos))
			return types.INTEGER
		}
		return argType
	}
	return types.INTEGER
}

// analyzeMin analyzes the Min built-in function.
// Min takes two numeric arguments and returns the smaller value.
func (a *Analyzer) analyzeMin(args []ast.Expression, callExpr *ast.CallExpression) types.Type {
	if len(args) != 2 {
		a.addNoOverloadedVersion("Min", callNamePos(callExpr.Function, callExpr.Token.Pos))
		return types.INTEGER
	}
	arg1Type := a.analyzeExpression(args[0])
	arg2Type := a.analyzeExpression(args[1])

	if arg1Type != nil && arg2Type != nil {
		// Variant arguments are coerced at runtime.
		if arg1Type == types.VARIANT || arg2Type == types.VARIANT {
			return types.VARIANT
		}
		if (arg1Type != types.INTEGER && arg1Type != types.FLOAT) ||
			(arg2Type != types.INTEGER && arg2Type != types.FLOAT) {
			a.addNoOverloadedVersion("Min", callNamePos(callExpr.Function, callExpr.Token.Pos))
			return types.INTEGER
		}
		if arg1Type == types.INTEGER && arg2Type == types.INTEGER {
			return types.INTEGER
		}
		return types.FLOAT
	}
	return types.INTEGER
}

// analyzeMax analyzes the Max built-in function.
// Max takes two numeric arguments and returns the larger value.
func (a *Analyzer) analyzeMax(args []ast.Expression, callExpr *ast.CallExpression) types.Type {
	if len(args) != 2 {
		a.addNoOverloadedVersion("Max", callNamePos(callExpr.Function, callExpr.Token.Pos))
		return types.INTEGER
	}
	arg1Type := a.analyzeExpression(args[0])
	arg2Type := a.analyzeExpression(args[1])

	if arg1Type != nil && arg2Type != nil {
		// Variant arguments are coerced at runtime.
		if arg1Type == types.VARIANT || arg2Type == types.VARIANT {
			return types.VARIANT
		}
		if (arg1Type != types.INTEGER && arg1Type != types.FLOAT) ||
			(arg2Type != types.INTEGER && arg2Type != types.FLOAT) {
			a.addNoOverloadedVersion("Max", callNamePos(callExpr.Function, callExpr.Token.Pos))
			return types.INTEGER
		}
		if arg1Type == types.INTEGER && arg2Type == types.INTEGER {
			return types.INTEGER
		}
		return types.FLOAT
	}
	return types.INTEGER
}

// analyzeSqr analyzes the Sqr built-in function.
// Sqr takes one numeric argument and returns x*x, preserving type.
func (a *Analyzer) analyzeSqr(args []ast.Expression, callExpr *ast.CallExpression) types.Type {
	if len(args) != 1 {
		a.addNoOverloadedVersion("Sqr", callNamePos(callExpr.Function, callExpr.Token.Pos))
		return types.INTEGER
	}
	argType := a.analyzeExpression(args[0])
	if argType != nil {
		if argType != types.INTEGER && argType != types.FLOAT {
			a.addNoOverloadedVersion("Sqr", callNamePos(callExpr.Function, callExpr.Token.Pos))
			return types.INTEGER
		}
		return argType
	}
	return types.INTEGER
}

// analyzeDivMod analyzes the DivMod built-in procedure.
// DivMod(dividend, divisor: Integer; var quotient, remainder: Integer)
//
//nolint:unparam // returns the procedure's void result even after a diagnostic
func (a *Analyzer) analyzeDivMod(args []ast.Expression, callExpr *ast.CallExpression) types.Type {
	if len(args) != 4 {
		a.addStructuredError(NewNoOverloadMatchError(callNamePos(callExpr.Function, callExpr.Token.Pos), "DivMod"))
		return types.VOID
	}

	dividendType := a.analyzeExpression(args[0])
	if dividendType != nil && dividendType != types.INTEGER {
		a.addError("function 'DivMod' expects Integer as first argument, got %s at %s",
			dividendType.String(), callExpr.Token.Pos.String())
	}

	divisorType := a.analyzeExpression(args[1])
	if divisorType != nil && divisorType != types.INTEGER {
		a.addError("function 'DivMod' expects Integer as second argument, got %s at %s",
			divisorType.String(), callExpr.Token.Pos.String())
	}

	quotientType := a.analyzeExpression(args[2])
	if quotientType != nil && quotientType != types.INTEGER {
		a.addError("function 'DivMod' expects Integer as third argument, got %s at %s",
			quotientType.String(), callExpr.Token.Pos.String())
	}

	remainderType := a.analyzeExpression(args[3])
	if remainderType != nil && remainderType != types.INTEGER {
		a.addError("function 'DivMod' expects Integer as fourth argument, got %s at %s",
			remainderType.String(), callExpr.Token.Pos.String())
	}

	return types.VOID
}
