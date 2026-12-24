package ast

import "github.com/cwbudde/go-dws/pkg/token"

// BaseNode provides shared storage and behavior for AST nodes that carry token
// information. Embedding this struct allows nodes to expose TokenLiteral, Pos,
// and End without reimplementing the same boilerplate in every type.
type BaseNode struct {
	Token  token.Token
	EndPos token.Position
}

// TokenLiteral returns the literal associated with the node's token.
func (n *BaseNode) TokenLiteral() string {
	return n.Token.Literal
}

// Pos returns the token's starting position. This is the default location used
// for error reporting when a node does not override Pos().
func (n *BaseNode) Pos() token.Position {
	return n.Token.Pos
}

// End returns the explicit node end, falling back to the token's source end.
func (n *BaseNode) End() token.Position {
	if n.EndPos.IsValid() {
		return n.EndPos
	}
	return n.Token.End()
}
