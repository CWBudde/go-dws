package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// checkInlineLoopName mirrors ReadFor's CheckName before the loop opens
// its own scope. Parameters stay local through nested blocks. Other outer
// declarations can only cause ambiguity within the same routine.
func (a *Analyzer) checkInlineLoopName(variable *ast.Identifier) {
	name, pos := variable.Value, variable.Pos()
	duplicate, ambiguous := false, false
	for scope := a.symbols; scope != nil; scope = scope.outer {
		if _, ok := scope.declarations.find(name); ok {
			if scope == a.symbols {
				duplicate = true
			} else {
				ambiguous = true
			}
		}
		if scope.routineBoundary {
			_, param := scope.parameters.find(name)
			_, internal := scope.internalParameters.find(name)
			duplicate = duplicate || param || internal
			break
		}
	}
	if duplicate {
		a.addStructuredError(NewGenericError(pos, fmt.Sprintf(`Name "%s" already exists`, name)))
	}
	if ambiguous {
		a.addHintAt(pos, `Name "%s" could be ambiguous in its scope context [line: %d, column: %d]`, name, pos.Line, pos.Column)
	}
}

// checkForControlVariable runs before either bound. A bad control variable
// stops compilation at :=, while reusing an enclosing loop variable only warns.
func (a *Analyzer) checkForControlVariable(stmt *ast.ForStatement) {
	name := stmt.Variable.Value
	pos := stmt.AssignPos
	if pos.Line == 0 {
		pos = stmt.Variable.Token.Pos
	}

	sym, ok := a.symbols.resolveIdentity(name, true)
	if !ok {
		if a.hasType(name) {
			a.addCompilerStop(NewGenericError(pos, "Variable expected"))
		}
		return // Preserve implicit loop variables.
	}
	_, routine := sym.Type.(*types.FunctionType)
	switch {
	case routine, sym.lookupOnly, sym.IsConst, sym.IsEnumTypeName, sym.IsRecordTypeName, sym.IsOverloadSet:
		a.addCompilerStop(NewGenericError(pos, "Variable expected"))
	case sym.methodScopeMember, sym.ClassFieldOwner != nil, !a.symbols.isRoutineLocal(name, sym):
		a.addCompilerStop(NewGenericError(pos, "For loop control variable must be simple local variable"))
	case sym.IsLoopVariable:
		a.warnForLoopVariableAssignment(pos)
	case sym.Type != nil:
		t := types.GetUnderlyingType(sym.Type)
		if t != types.VARIANT && (!types.IsOrdinalType(t) || t == types.STRING) {
			a.addCompilerStop(NewGenericError(pos, "Integer expected"))
		}
	}
}

// analyzeFor analyzes a for statement
func (a *Analyzer) analyzeFor(stmt *ast.ForStatement) {
	if stmt == nil {
		return
	}
	if stmt.InlineVar {
		if a.rejectResultDeclaration(stmt.Variable) {
			return
		}
		a.checkInlineLoopName(stmt.Variable)
	}
	// Create a new scope for the loop variable
	oldSymbols := a.symbols
	a.symbols = NewEnclosedSymbolTable(oldSymbols)
	defer func() { a.symbols = oldSymbols }()
	defer a.emitUnusedWarningsOnCompletion()

	if !stmt.InlineVar {
		a.checkForControlVariable(stmt)
	}

	// Analyze start expression first. Inline loop variables are visible to the
	// end/step expressions with the start expression's type.
	startType := a.analyzeExpression(stmt.Start)
	var loopVarType types.Type = types.INTEGER
	if startType != nil && (types.IsOrdinalType(startType) || types.GetUnderlyingType(startType) == types.VARIANT) {
		loopVarType = startType
	}
	if stmt.InlineVar {
		a.symbols.DefineLoopVariable(stmt.Variable.Value, loopVarType, stmt.Variable.Token.Pos)
	}

	endType := a.analyzeExpression(stmt.EndValue)

	// Check that both are ordinal types (Integer or Boolean)
	if startType != nil && !types.IsOrdinalType(startType) && types.GetUnderlyingType(startType) != types.VARIANT {
		a.addError("for loop start must be ordinal type, got %s at %s",
			startType.String(), stmt.Token.Pos.String())
	}
	if endType != nil && !types.IsOrdinalType(endType) && types.GetUnderlyingType(endType) != types.VARIANT {
		a.addError("for loop end must be ordinal type, got %s at %s",
			endType.String(), stmt.Token.Pos.String())
	}

	if stmt.Step != nil {
		a.analyzeForStep(stmt.Step, startType, stmt.Token.Pos)
	}

	if !stmt.InlineVar {
		a.symbols.RecordUsage(stmt.Variable.Value, stmt.Variable.Token.Pos)
		a.symbols.DefineLoopVariable(stmt.Variable.Value, loopVarType, stmt.Variable.Token.Pos)
	}

	// Set loop context before analyzing body
	oldInLoop := a.inLoop
	a.inLoop = true
	a.loopDepth++
	defer func() {
		a.inLoop = oldInLoop
		a.loopDepth--
	}()

	// Analyze body
	if empty, ok := stmt.Body.(*ast.EmptyStatement); ok {
		a.addHintAt(empty.Token.Pos, "Empty FOR loop [line: %d, column: %d]",
			empty.Token.Pos.Line, empty.Token.Pos.Column)
	}
	a.analyzeStatement(stmt.Body)
}

// A type error in the step is recoverable. Keep later parser diagnostics.
func (a *Analyzer) analyzeForStep(step ast.Expression, startType types.Type, pos lexer.Position) {
	stepType := a.analyzeExpression(step)
	if implicitType := a.getImplicitCallType(step); implicitType != nil {
		stepType = implicitType
	}

	if stepType != nil {
		underlyingStep := types.GetUnderlyingType(stepType)
		underlyingStart := types.GetUnderlyingType(startType)

		// Allow Integer steps for any ordinal loop and matching ordinal types.
		isOrdinalStep := types.IsOrdinalType(underlyingStep) &&
			underlyingStep.TypeKind() != "STRING" &&
			underlyingStep.TypeKind() != "BOOLEAN"
		if !isOrdinalStep {
			a.addStructuredError(NewGenericError(step.Pos(), "Integer expected"))
		} else if underlyingStep.TypeKind() != "INTEGER" && underlyingStart != nil &&
			underlyingStart.TypeKind() != underlyingStep.TypeKind() {
			a.addError("for loop step type %s is not compatible with loop variable type %s at %s",
				stepType.String(), startType.String(), pos.String())
		}
	}

	// Optional optimization: check constant step values at compile time
	if stepLiteral, ok := step.(*ast.IntegerLiteral); ok {
		if stepLiteral.Value <= 0 {
			a.addError("for loop step must be strictly positive, got %d at %s",
				stepLiteral.Value, pos.String())
		}
	} else if unaryExpr, ok := step.(*ast.UnaryExpression); ok {
		// Check for negative integer literals: -1, -5, etc.
		if unaryExpr.Operator == "-" {
			if innerLiteral, ok := unaryExpr.Right.(*ast.IntegerLiteral); ok {
				a.addError("for loop step must be strictly positive, got %d at %s",
					-innerLiteral.Value, pos.String())
			}
		}
	}
}
