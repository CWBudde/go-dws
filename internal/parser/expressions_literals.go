package parser

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// parseIntegerLiteral parses an integer literal.
// PRE: cursor is on INT
// POST: cursor is on INT (unchanged)
func (p *Parser) parseIntegerLiteral() ast.Expression {
	currentToken := p.cursor.Current()

	lit := &ast.IntegerLiteral{
		BaseNode: ast.BaseNode{
			Token:  currentToken,
			EndPos: p.endPosFromToken(currentToken),
		},
	}

	literal := currentToken.Literal

	var (
		value int64
		err   error
	)

	switch {
	case len(literal) > 0 && literal[0] == '$':
		// Hexadecimal with $ prefix (Pascal style)
		value, err = strconv.ParseInt(strings.ReplaceAll(literal[1:], "_", ""), 16, 64)
	case len(literal) > 1 && (literal[0:2] == "0x" || literal[0:2] == "0X"):
		// Hexadecimal with 0x/0X prefix
		value, err = strconv.ParseInt(strings.ReplaceAll(literal[2:], "_", ""), 16, 64)
	case strings.HasPrefix(literal, "%"), strings.HasPrefix(literal, "0b"), strings.HasPrefix(literal, "0B"):
		// DWScript interprets all 64 bits as a signed two's-complement value.
		start := 2
		if literal[0] == '%' {
			start = 1
		}
		var bits uint64
		bits, err = strconv.ParseUint(strings.ReplaceAll(literal[start:], "_", ""), 2, 64)
		value = int64(bits)
	default:
		value, err = strconv.ParseInt(strings.ReplaceAll(literal, "_", ""), 10, 64)
	}

	if err != nil {
		msg := fmt.Sprintf("could not parse %q as integer", literal)
		p.addError(msg, ErrInvalidExpression)
		return nil
	}

	lit.Value = value
	return lit
}

// parseFloatLiteral parses a floating-point literal.
// POST: cursor is FLOAT (unchanged)
func (p *Parser) parseFloatLiteral() ast.Expression {
	currentToken := p.cursor.Current()

	lit := &ast.FloatLiteral{
		BaseNode: ast.BaseNode{
			Token:  currentToken,
			EndPos: p.endPosFromToken(currentToken),
		},
	}

	value, err := strconv.ParseFloat(strings.ReplaceAll(currentToken.Literal, "_", ""), 64)
	if err != nil {
		msg := fmt.Sprintf("could not parse %q as float", currentToken.Literal)
		p.addError(msg, ErrInvalidExpression)
		return nil
	}

	lit.Value = value
	return lit
}

// parseStringLiteral parses a string literal.
// POST: cursor is STRING or FunctionMacro (unchanged)
func (p *Parser) parseStringLiteral() ast.Expression {
	currentToken := p.cursor.Current()
	endPos := p.endPosFromToken(currentToken)
	if currentToken.Type == lexer.FunctionMacro {
		currentToken.Type = lexer.STRING
		if p.routineName != "" {
			currentToken.Literal = p.routineName
		}
	}

	// The lexer has already processed the string (quote removal and
	// unescaping of doubled quotes), so the token literal is the final value.
	// Unescaping again here would corrupt strings whose value legitimately
	// contains consecutive quotes (e.g. heredoc/triple-quoted strings).
	value := currentToken.Literal

	return &ast.StringLiteral{
		BaseNode: ast.BaseNode{
			Token:  currentToken,
			EndPos: endPos,
		},
		Value: value,
	}
}

// parseBooleanLiteral parses a boolean literal.
// POST: cursor is TRUE or FALSE (unchanged)
func (p *Parser) parseBooleanLiteral() ast.Expression {
	currentToken := p.cursor.Current()
	return &ast.BooleanLiteral{
		BaseNode: ast.BaseNode{
			Token:  currentToken,
			EndPos: p.endPosFromToken(currentToken),
		},
		Value: currentToken.Type == lexer.TRUE,
	}
}

// parseNilLiteral parses a nil literal.
// PRE: cursor is NIL
// POST: cursor is NIL (unchanged)
func (p *Parser) parseNilLiteral() ast.Expression {
	return &ast.NilLiteral{
		BaseNode: ast.BaseNode{
			Token:  p.cursor.Current(),
			EndPos: p.endPosFromToken(p.cursor.Current()),
		},
	}
}

// parseNullIdentifier parses the Null keyword as an identifier.
// Null is a built-in constant, so we parse it as an identifier.
// PRE: cursor is NULL
// POST: cursor is NULL (unchanged)
func (p *Parser) parseNullIdentifier() ast.Expression {
	tok := p.cursor.Current()
	return &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token:  tok,
			EndPos: p.endPosFromToken(tok),
		},
		Value: tok.Literal, // "Null" (preserves original casing)
	}
}

// parseUnassignedIdentifier parses the Unassigned keyword as an identifier.
// Unassigned is a built-in constant, so we parse it as an identifier.
// PRE: cursor is UNASSIGNED
// POST: cursor is UNASSIGNED (unchanged)
func (p *Parser) parseUnassignedIdentifier() ast.Expression {
	tok := p.cursor.Current()
	return &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token:  tok,
			EndPos: p.endPosFromToken(tok),
		},
		Value: tok.Literal, // "Unassigned" (preserves original casing)
	}
}

// parseCharLiteral parses a character literal (#65, #$41).
// PRE: cursor is CHAR
// POST: cursor is CHAR (unchanged)
func (p *Parser) parseCharLiteral() ast.Expression {
	tok := p.cursor.Current()
	lit := &ast.CharLiteral{
		BaseNode: ast.BaseNode{
			Token:  tok,
			EndPos: p.endPosFromToken(tok),
		},
	}

	// Parse the character value from the token literal
	// Token literal can be: "#65" (decimal) or "#$41" (hex)
	literal := tok.Literal
	if len(literal) < 2 || literal[0] != '#' {
		msg := fmt.Sprintf("invalid character literal format: %q", literal)
		p.addError(msg, ErrInvalidExpression)
		return nil
	}

	var value int64
	var err error

	if len(literal) >= 3 && literal[1] == '$' {
		// Hex format: #$41
		value, err = strconv.ParseInt(literal[2:], 16, 32)
	} else {
		// Decimal format: #65
		value, err = strconv.ParseInt(literal[1:], 10, 32)
	}

	if err != nil {
		msg := fmt.Sprintf("could not parse %q as character literal", literal)
		p.addError(msg, ErrInvalidExpression)
		return nil
	}

	lit.Value = rune(value)
	return lit
}
