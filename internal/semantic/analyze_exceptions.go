package semantic

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ============================================================================
// Exception Statement Analysis
// ============================================================================

// NewDelphiExceptionType builds DWScript's EDelphi wrapper with the same
// protected backing field and public property for analysis and execution.
func NewDelphiExceptionType(parent *types.ClassType) *types.ClassType {
	cls := types.NewClassType("EDelphi", parent)
	const field = "FExceptionClass"
	cls.Fields[field] = types.STRING
	cls.FieldVisibility[ident.Normalize(field)] = int(ast.VisibilityProtected)
	cls.Properties["ExceptionClass"] = &types.PropertyInfo{
		Name:        "ExceptionClass",
		Visibility:  int(ast.VisibilityPublic),
		Type:        types.STRING,
		ReadSpec:    field,
		WriteSpec:   field,
		ReadOwner:   cls.Name,
		WriteOwner:  cls.Name,
		ReadKind:    types.PropAccessField,
		WriteKind:   types.PropAccessField,
		ReadStorage: types.PropStorageField,
	}
	cls.AddConstructorOverload("Create", &types.MethodInfo{
		Signature:  &types.FunctionType{Parameters: []types.Type{types.STRING, types.STRING}, ReturnType: cls},
		Visibility: int(ast.VisibilityPublic),
	})
	return cls
}

// Analyze raise statement
func (a *Analyzer) analyzeRaiseStatement(stmt *ast.RaiseStatement) {
	// Bare raise (re-raise current exception)
	if stmt.Exception == nil {
		// Bare raise is only valid inside an exception handler
		if !a.inExceptionHandler {
			if stmt.ValidationPos.IsValid() && stmt.ValidationPos == stmt.Token.Pos {
				// An unfinished raise at EOF has no operand or terminator.
				pos := stmt.Token.Pos
				a.addError("Syntax Error: Expression expected [line: %d, column: %d]", pos.Line, pos.Column)
			} else {
				a.addError("Bare raise statement is only valid inside an exception handler at %s", stmt.Token.Pos.String())
			}
		}
		return
	}

	// Analyze the exception expression
	excType := a.analyzeExpression(stmt.Exception)
	if excType == nil {
		// Error already reported
		return
	}

	// Validate that the expression evaluates to an Exception type
	if !a.isExceptionType(excType) {
		pos := stmt.ValidationPos
		if !pos.IsValid() {
			pos = stmt.Exception.End()
		}
		a.addError("Syntax Error: Exception object expected [line: %d, column: %d]", pos.Line, pos.Column)
	}
}

// Analyze try statement
func (a *Analyzer) analyzeTryStatement(stmt *ast.TryStatement) {
	if stmt == nil {
		return
	}

	// Analyze try block
	if stmt.TryBlock != nil {
		a.withStatementClosers(`"except" or "finally"`, func() { a.analyzeBlock(stmt.TryBlock) })
	}

	// Analyze except clause if present
	if stmt.ExceptClause != nil {
		a.withStatementClosers(`"finally" or "end"`, func() { a.analyzeExceptClause(stmt.ExceptClause) })
	}

	// Analyze finally clause if present
	if stmt.FinallyClause != nil {
		a.withStatementClosers(`"end"`, func() { a.analyzeFinallyClause(stmt.FinallyClause) })
	}

	// Validate that at least one of except or finally is present
	if stmt.ExceptClause == nil && stmt.FinallyClause == nil && !isTruncatedBlock(stmt.TryBlock) {
		a.addError("try statement must have either except or finally clause")
	}
}

// Analyze except clause
func (a *Analyzer) analyzeExceptClause(clause *ast.ExceptClause) {
	// Track exception types to detect duplicates
	seenTypes := make(map[string]bool)

	// Analyze each exception handler
	for _, handler := range clause.Handlers {
		// Check for duplicate exception types before analyzing
		if handler.ExceptionType != nil {
			typeName := getTypeExpressionName(handler.ExceptionType)
			if seenTypes[typeName] {
				a.addError("duplicate exception handler for type '%s'", typeName)
			}
			seenTypes[typeName] = true
		}

		a.analyzeExceptionHandler(handler)
	}

	// Analyze else block if present
	if clause.ElseBlock != nil {
		a.analyzeBlock(clause.ElseBlock)
	}
}

// Analyze exception handler
func (a *Analyzer) analyzeExceptionHandler(handler *ast.ExceptionHandler) {
	// For bare except handlers (handler.ExceptionType == nil), we don't need to validate the type
	// Bare except catches all exceptions
	var excType types.Type
	if handler.ExceptionType != nil {
		var err error
		excType, err = a.resolveType(getTypeExpressionName(handler.ExceptionType))
		if err != nil {
			a.addError("unknown exception type '%s'", getTypeExpressionName(handler.ExceptionType))
			return
		}

		// ReadExcept checks BaseType.IsClassSymbol, so aliases and ordinary
		// classes are valid. A nonclass is an ordinary error: the reached
		// handler statement is still compiled with its declared variable type.
		if _, ok := types.GetUnderlyingType(excType).(*types.ClassType); !ok {
			a.addStructuredError(&SemanticError{
				Type:     ErrorTypeMismatch,
				Message:  "Class reference expected",
				Pos:      handler.ExceptionType.Pos(),
				Severity: SeverityError,
			})
		} else {
			a.semanticInfo.SetResolvedType(handler.ExceptionType, excType)
		}
	} else {
		// Bare except handler - catches all exceptions
		// Use Exception as the type for the scope
		if exceptionClass := a.getClassType("Exception"); exceptionClass != nil {
			excType = exceptionClass
		}
	}

	// Create new scope for exception variable
	oldSymbols := a.symbols
	a.symbols = NewEnclosedSymbolTable(a.symbols)

	// Add exception variable to scope as read-only
	if handler.Variable != nil {
		a.symbols.DefineReadOnly(handler.Variable.Value, excType, handler.Variable.Token.Pos)
	}

	// Set exception handler context for bare raise validation
	oldInExceptionHandler := a.inExceptionHandler
	a.inExceptionHandler = true

	// Analyze handler statement in exception variable scope
	if handler.Statement != nil {
		a.analyzeStatement(handler.Statement)
	}

	// Restore previous context and scope
	a.inExceptionHandler = oldInExceptionHandler
	a.symbols = oldSymbols
}

// Analyze finally clause
func (a *Analyzer) analyzeFinallyClause(clause *ast.FinallyClause) {
	if clause.Block != nil {
		// Set finally block context for control flow validation
		oldInFinallyBlock, oldInLoop := a.inFinallyBlock, a.inLoop
		a.inLoop = false
		a.inFinallyBlock = true

		a.analyzeBlock(clause.Block)

		// Restore previous context
		a.inFinallyBlock, a.inLoop = oldInFinallyBlock, oldInLoop
	}
}

// isExceptionType checks if a type is Exception or derived from Exception
func (a *Analyzer) isExceptionType(t types.Type) bool {
	classType, ok := t.(*types.ClassType)
	if !ok {
		return false
	}

	// Check if this is Exception or inherits from Exception
	for classType != nil {
		if classType.Name == "Exception" {
			return true
		}
		classType = classType.Parent
	}

	return false
}
