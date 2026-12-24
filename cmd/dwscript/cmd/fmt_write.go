package cmd

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/printer"
)

// The printer can produce valid syntax with a different meaning. Require
// the same token sequence as well as a successful parse before writing.
func formatForWrite(source string, opts printer.Options) (string, error) {
	before, err := writeTokens(source)
	if err != nil {
		return "", err
	}
	formatted, err := formatSource(source, opts)
	if err != nil {
		return "", err
	}
	after, err := writeTokens(formatted)
	if err != nil {
		return "", fmt.Errorf("unsafe formatter output: %w", err)
	}
	if len(before) != len(after) {
		return "", fmt.Errorf("formatter output changes the token count from %d to %d", len(before), len(after))
	}
	for i, tok := range before {
		got := after[i]
		if tok.Type != got.Type {
			return "", fmt.Errorf("formatter output changes the token at %s from %s to %s", tok.Pos, tok.Type, got.Type)
		}
		if tok.Type.IsKeyword() && ident.Equal(tok.Literal, got.Literal) {
			continue
		}
		if tok.Literal != got.Literal {
			return "", fmt.Errorf("formatter output changes the value of the %s token at %s", tok.Type, tok.Pos)
		}
	}
	if _, err := parseFormatSource(formatted); err != nil {
		return "", fmt.Errorf("invalid formatter output: %w", err)
	}
	return formatted, nil
}

// Scan without preprocessing so even directives that emit no tokens are
// visible. The lexer decodes strings, so equivalent quote styles compare equal.
func writeTokens(source string) ([]lexer.Token, error) {
	if offset := strings.IndexByte(source, 0); offset >= 0 {
		return nil, fmt.Errorf("raw NUL at byte %d can truncate the source", offset)
	}
	l := lexer.New(source, lexer.WithRawComments())
	var tokens []lexer.Token
	for {
		tok := l.NextToken()
		if errs := l.Errors(); len(errs) > 0 {
			return nil, fmt.Errorf("%s at %s", errs[0].Message, errs[0].Pos)
		}
		switch tok.Type {
		case lexer.COMMENT:
			if strings.HasPrefix(tok.Literal, "{$") {
				return nil, fmt.Errorf("cannot preserve compiler directive at %s", tok.Pos)
			}
			return nil, fmt.Errorf("cannot preserve comment at %s", tok.Pos)
		case lexer.ILLEGAL:
			return nil, fmt.Errorf("invalid token %q at %s", tok.Literal, tok.Pos)
		}
		if tok.Type == lexer.EOF {
			return tokens, nil
		}
		tokens = append(tokens, tok)
	}
}
