package lexer

import "testing"

func TestRawComments(t *testing.T) {
	l := New("\"{$I x}\" {$IFDEF NEVER} 1 {$ENDIF} // keep", WithRawComments())
	for _, want := range []struct {
		text string
		kind TokenType
	}{
		{"{$I x}", STRING},
		{"{$IFDEF NEVER}", COMMENT},
		{"1", INT},
		{"{$ENDIF}", COMMENT},
		{"// keep", COMMENT},
		{"", EOF},
	} {
		if got := l.NextToken(); got.Type != want.kind || got.Literal != want.text {
			t.Fatalf("got %v, want %v %q", got, want.kind, want.text)
		}
	}
}
