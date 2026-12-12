package ast

import (
	"bytes"

	"github.com/cwbudde/go-dws/pkg/token"
)

// ConstDecl represents a constant declaration statement.
// Constants are immutable values that can be used throughout the program.
// Examples:
//
//	const PI = 3.14;
//	const MAX_USERS: Integer = 1000;
//	const APP_NAME = 'MyApp';
//
// In classes:
//
//	const cPrivate = 1;
//	class const cPublic = 3;
type ConstDecl struct {
	Value             Expression
	Type              TypeExpression
	Name              *Identifier
	DeprecatedMessage string
	BaseNode
	Visibility   Visibility
	IsClassConst bool
	IsDeprecated bool
	// IsResourceString marks a declaration written with the `resourcestring`
	// keyword. Such constants must have a String value.
	IsResourceString bool
	// ResourceStringCheckPos is the token after a resourcestring initializer.
	ResourceStringCheckPos token.Position
	// ValueSeparatorPos is the '=' or ':=' before the constant expression.
	ValueSeparatorPos token.Position
	// ValueStartPos and ValueStartsWithParen preserve the first initializer token,
	// even when expression recovery discards the value before its type is known.
	ValueStartPos        token.Position
	ValueStartsWithParen bool
}

func (c *ConstDecl) End() token.Position {
	if c.EndPos.Line != 0 {
		return c.EndPos
	}
	return c.Token.Pos
}

func (cd *ConstDecl) statementNode() {}
func (cd *ConstDecl) String() string {
	var out bytes.Buffer

	if cd.IsClassConst {
		out.WriteString("class ")
	}
	out.WriteString("const ")
	out.WriteString(cd.Name.String())

	if cd.Type != nil {
		out.WriteString(": ")
		out.WriteString(cd.Type.String())
	}

	// Value is nil when parser recovery kept a typed constant whose
	// initializer was cut short by a compiler stop.
	if cd.Value != nil {
		out.WriteString(" = ")
		out.WriteString(cd.Value.String())
	}

	return out.String()
}
