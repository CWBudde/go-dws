package semantic

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func identifierLookaheadPos(identifier *ast.Identifier) token.Position {
	if identifier.NextTokenPos.IsValid() {
		return identifier.NextTokenPos
	}
	return identifier.End()
}

func (a *Analyzer) addPunctuationStop(pos token.Position, message string) {
	a.addCompilerStop(NewGenericError(pos, message))
}

// At EOF the scanner has read beyond the last token used by HotPos.
func (a *Analyzer) addEOFStop(anchor, cursor token.Position, message string) {
	err := NewGenericError(anchor, message)
	err.Cursor = cursor
	a.addCompilerStop(err)
}

func (a *Analyzer) addUnexpectedAddressOf(pos token.Position) {
	diagnostic := NewGenericError(pos, `unexpected "@"`)
	diagnostic.AfterChildren = true
	a.addStructuredError(diagnostic)
}
