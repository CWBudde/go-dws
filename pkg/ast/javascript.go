package ast

// JavaScriptStatement holds the literal fragments of a filter-only asm
// block and the checked DWScript references between them. The original
// token carries the entire source spelling, including both delimiters.
type JavaScriptStatement struct {
	Fragments []string
	Bindings  []Expression
	BaseNode
}

func (*JavaScriptStatement) statementNode() {}

// String returns the source text of the inline JavaScript.
func (s *JavaScriptStatement) String() string { return s.TokenLiteral() }
