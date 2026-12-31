package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func canRecoverPropertyCall(prop *types.PropertyInfo, first *ast.CallInterruption) bool {
	return first != nil && prop != nil && prop.IsReintroduce && !prop.IsIndexed
}

func (r propertyRequest) interruptedPropertyArgument() *ast.CallInterruption {
	if !r.called || !r.prop.IsReintroduce || r.prop.IsIndexed {
		return nil
	}
	switch call := r.root.(type) {
	case *ast.MethodCallExpression:
		if !call.Truncated {
			if len(call.Arguments) == 0 || isFunctionPointerType(r.prop.Type) {
				return nil
			}
			if call.Interruption == nil {
				return &ast.CallInterruption{First: call.FirstArgumentToken}
			}
		}
		return call.Interruption
	case *ast.CallExpression:
		if !call.Truncated && isFunctionPointerType(r.prop.Type) {
			return nil
		}
		return call.Interruption
	case *ast.InheritedExpression:
		if !call.Truncated && isFunctionPointerType(r.prop.Type) {
			return nil
		}
		return call.Interruption
	}
	return nil
}

// ReadPropertyExpr accepts only an immediate closing parenthesis. A
// mismatch is recoverable and leaves the token for the enclosing reader.
// The parser assumed a method call, so its argument expressions are never
// evaluated here, even when it managed to parse one completely.
func (a *Analyzer) recoverPropertyArgument(r propertyRequest, interrupted *ast.CallInterruption) {
	if interrupted.ByDirective {
		a.stopAnalysis()
	}
	first := interrupted.First
	pos := first.Pos
	if first.Type == token.EOF {
		pos = r.paren
	}
	a.reportMissingPropertyCloser(pos, first.Pos, interrupted.UnclosedGroup || a.inTruncatedArgument)
	switch first.Type {
	case token.SEMICOLON, token.END, token.EOF:
		// The parser left the boundary in place for the statement reader.
		return
	}
	if _, declaration := a.currentStatement.(*ast.VarDeclStatement); declaration {
		// ReadVarDeclBlock requires a semicolon even inside a block.
		semi := NewGenericError(pos, `";" expected`)
		semi.AfterChildren = true
		a.addStructuredError(semi)
		if first.Type == token.IDENT {
			// A name can start the next instruction.
			a.analyzeIdentifier(&ast.Identifier{BaseNode: ast.BaseNode{Token: first}, Value: first.Literal})
			return
		}
	}
	a.stopAtUnconsumedValue(first)
}

func (a *Analyzer) reportMissingPropertyCloser(pos, cursor token.Position, enclosed bool) {
	inner := NewGenericError(pos, `")" expected`)
	inner.Cursor = cursor
	a.addStructuredError(inner)
	if enclosed {
		// ReadArguments or ReadBracket independently requires its own closing parenthesis.
		outer := NewGenericError(pos, `")" expected`)
		outer.Cursor = cursor
		outer.PreserveDuplicate = true
		a.addCompilerStop(outer)
	}
}

// UnexpectedBlockTokenError names literal kinds in the compiler's token
// vocabulary. A statement list with required closers also names them.
func (a *Analyzer) stopAtUnconsumedValue(first token.Token) {
	name := first.Literal
	switch first.Type {
	case token.INT:
		name = "Integer Literal"
	case token.FLOAT:
		name = "Float Literal"
	case token.STRING, token.CHAR:
		name = "UnicodeString Literal"
	case token.IDENT:
		name = "name"
	case token.TRUE:
		name = "True"
	case token.FALSE:
		name = "False"
	case token.NIL:
		name = "nil"
	case token.SELF:
		name = "name"
	default:
		if first.Type.IsKeyword() {
			name = token.GetKeywordLiteral(name)
		}
	}
	if a.statementClosers == "" {
		a.addPunctuationStop(first.Pos, fmt.Sprintf(`Unexpected "%s"`, name))
	}
	found := `"` + name + `"`
	if first.Type == token.IDENT || first.Type == token.SELF {
		found = "identifier"
	}
	a.addPunctuationStop(first.Pos, a.statementClosers+" expected but "+found+" found")
}
