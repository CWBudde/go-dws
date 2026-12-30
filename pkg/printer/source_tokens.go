package printer

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Require a one-to-one token match, first for placing trivia on the printed
// program and then for checking the complete result, including inactive code.
func checkFormatTokens(before []lexer.Token, formatted string) ([]lexer.Token, error) {
	after, err := rawFormatTokens(formatted)
	if err != nil {
		return nil, fmt.Errorf("unsafe formatter output: %w", err)
	}
	if len(before) != len(after) {
		return nil, fmt.Errorf("formatter output changes the token count from %d to %d", len(before), len(after))
	}
	for i, tok := range before {
		got := after[i]
		if tok.Type != got.Type {
			return nil, fmt.Errorf("formatter output changes the token at %s from %s to %s", tok.Pos, tok.Type, got.Type)
		}
		if tok.Type.IsKeyword() && ident.Equal(tok.Literal, got.Literal) {
			continue
		}
		if tok.Literal != got.Literal {
			return nil, fmt.Errorf("formatter output changes the value of the %s token at %s", tok.Type, tok.Pos)
		}
	}
	return after, nil
}

// Scan without preprocessing so even directives that emit no tokens are
// visible. The lexer decodes strings, so equivalent quote styles compare equal.
func rawFormatTokens(source string) ([]lexer.Token, error) {
	l := lexer.New(source, lexer.WithRawComments())
	var tokens []lexer.Token
	for {
		tok := l.NextToken()
		if errs := l.Errors(); len(errs) > 0 {
			return nil, fmt.Errorf("%s at %s", errs[0].Message, errs[0].Pos)
		}
		switch tok.Type {
		case lexer.COMMENT:
			// Expression includes can depend on their line number, even in
			// branches that are inactive under the formatter's default defines.
			if strings.HasPrefix(tok.Literal, "{$") && strings.Contains(tok.Literal, "%") {
				body := lexer.New(tok.Literal[2:])
				name := body.NextToken().Literal
				if (ident.Equal(name, "i") || ident.Equal(name, "include")) && body.NextToken().Type == lexer.PERCENT {
					return nil, fmt.Errorf("cannot preserve expression include directive at %s", tok.Pos)
				}
			}
		case lexer.ILLEGAL:
			return nil, fmt.Errorf("invalid token %q at %s", tok.Literal, tok.Pos)
		}
		if tok.Type == lexer.EOF {
			return tokens, nil
		}
		tokens = append(tokens, tok)
	}
}
