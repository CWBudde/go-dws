package lexer

import (
	"slices"
	"testing"
)

func TestLiteralPieces(t *testing.T) {
	const code = "'a''b'#9\"φ\"#$0A#'indented';"
	for _, tc := range []struct {
		name string
		opts []LexerOption
		want []string
	}{
		{"compiler", nil, []string{"'a''b'#9\"φ\"#$0A#'indented'", ";"}},
		{"formatter", []LexerOption{WithRawComments()}, []string{"'a''b'#9\"φ\"#$0A#'indented'", ";"}},
		{"outline", []LexerOption{WithRawComments(), WithLiteralPieces()}, []string{"'a''b'", "#9", "\"φ\"", "#$0A", "#'indented'", ";"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := New(code, tc.opts...)
			var pieces []string
			for tok := l.NextToken(); tok.Type != EOF; tok = l.NextToken() {
				pieces = append(pieces, code[tok.Pos.Offset:tok.End().Offset])
			}
			if !slices.Equal(pieces, tc.want) || len(l.Errors()) > 0 {
				t.Errorf("scanned %q with errors %v, want %q", pieces, l.Errors(), tc.want)
			}
		})
	}
}
