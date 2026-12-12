package parser

import (
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// Called after 'type Name =' has already been parsed.
//
//
// Syntax:
//   - type TColor = (Red, Green, Blue);          // unscoped enum
//   - type TEnum = (One = 1, Two = 5);           // unscoped enum with values
//   - type TEnum = enum (One, Two);              // scoped enum
//   - type TFlags = flags (a, b, c);             // flags enum (scoped, power-of-2 values)

// Called after 'type Name =' has already been parsed.
// Current token should be '(' or 'enum' or 'flags'.
//
// Syntax:
//   - type TColor = (Red, Green, Blue);          // unscoped enum
//   - type TEnum = (One = 1, Two = 5);           // unscoped enum with values
//   - type TEnum = enum (One, Two);              // scoped enum
//   - type TFlags = flags (a, b, c);             // flags enum (scoped, power-of-2 values)
//
// PRE: cursor is LPAREN (or after ENUM/FLAGS, will advance to LPAREN)
// POST: cursor is SEMICOLON
//
//nolint:gocyclo // Enum parser handling values and explicit indices
func (p *Parser) parseEnumDeclaration(nameIdent *ast.Identifier, typeToken lexer.Token, scoped bool, flags bool) *ast.EnumDecl {
	builder := p.StartNode()
	cursor := p.cursor

	enumDecl := &ast.EnumDecl{
		BaseNode: ast.BaseNode{Token: typeToken}, // The 'type' token
		Name:     nameIdent,
		Values:   []ast.EnumValue{},
		Scoped:   scoped,
		Flags:    flags,
	}

	// Expect '('
	if cursor.Peek(1).Type != lexer.LPAREN {
		p.addExpectedStop(lexer.LPAREN)
		return nil
	}
	cursor = cursor.Advance() // move to '('
	p.cursor = cursor

	// Parse enum values using SeparatedList combinator
	cursor = cursor.Advance() // move to first value
	p.cursor = cursor

	// Check for empty enum
	if cursor.Current().Type == lexer.RPAREN {
		p.addError("enum declaration cannot be empty", ErrInvalidSyntax)
		return nil
	}

	count := p.SeparatedList(SeparatorConfig{
		Sep:           lexer.COMMA,
		Term:          lexer.RPAREN,
		AllowEmpty:    false,
		AllowTrailing: true,
		RequireTerm:   true,
		ParseItem: func() bool {
			// Parse enum value name
			// Allow identifiers and some keywords (like True, False) as enum value names
			valueName := ""
			if p.curTokenIs(lexer.IDENT) {
				valueName = p.cursor.Current().Literal
			} else if p.curTokenIs(lexer.TRUE) || p.curTokenIs(lexer.FALSE) {
				// Allow boolean keywords as enum value names
				valueName = p.cursor.Current().Literal
			} else {
				p.addExpectedStopCurrent(lexer.IDENT)
				return false
			}

			enumValue := ast.EnumValue{
				Name:    valueName,
				NamePos: p.cursor.Current().Pos,
				Value:   nil, // Default to implicit value
			}

			// Check for optional 'deprecated' keyword (must come before the value assignment, if any)
			if p.peekTokenIs(lexer.DEPRECATED) {
				p.nextToken() // move to 'deprecated'
				enumValue.IsDeprecated = true

				// Check for optional deprecation message string
				if p.peekTokenIs(lexer.STRING) {
					p.nextToken() // move to string
					enumValue.DeprecatedMessage = p.cursor.Current().Literal
				}
			}

			// Check for explicit value: Name [deprecated] = Value
			if p.peekTokenIs(lexer.EQ) {
				p.nextToken() // move to '='
				enumValue.ValueSeparatorPos = p.cursor.Current().Pos
				p.nextToken() // move to value expression

				// Parse expression (Ord('A'), 1+2, etc.) instead of just integer
				expr := p.parseExpression(LOWEST)
				if expr == nil {
					p.addError("expected constant expression for enum value", ErrInvalidExpression)
					return false
				}
				enumValue.ValueExpr = expr
				enumValue.AfterValuePos = p.foundToken().Pos

				// Backward compatibility: populate Value field for simple cases
				if intLit, ok := expr.(*ast.IntegerLiteral); ok {
					// Positive integer literal
					val := int(intLit.Value)
					enumValue.Value = &val
				} else if unary, ok := expr.(*ast.UnaryExpression); ok {
					// Handle negative integers: -5
					if unary.Operator == "-" {
						if intLit, ok := unary.Right.(*ast.IntegerLiteral); ok {
							val := -int(intLit.Value)
							enumValue.Value = &val
						}
					}
				}
			}

			enumDecl.Values = append(enumDecl.Values, enumValue)
			return true
		},
	})
	cursor = p.cursor

	// Check if parsing succeeded
	if count == -1 {
		// ReadEnumeration checks each initializer before reading the next
		// name. Preserve completed elements for analysis up to the stop.
		if p.stopped() && len(enumDecl.Values) > 0 {
			builder.Finish(enumDecl)
			return enumDecl
		}
		return nil
	}

	// Expect semicolon after closing paren, except for an enum synthesized from
	// an inline `set of (a, b)` in a type position, where the type expression
	// continues after the closing paren (`= []`, `)`, `;`, …).
	if !p.parsingInlineEnum {
		if cursor.Peek(1).Type != lexer.SEMICOLON {
			p.addExpected(lexer.SEMICOLON)
			return nil
		}
		cursor = cursor.Advance() // move to SEMICOLON
		p.cursor = cursor
	}

	// End position is at the semicolon
	decl := builder.Finish(enumDecl).(*ast.EnumDecl)
	return decl
}
