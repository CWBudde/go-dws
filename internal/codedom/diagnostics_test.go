package codedom

import (
	"strings"
	"testing"
)

func TestOutlineMessages(t *testing.T) {
	const bad = "end;\n{$42}\nend;\na := ;"
	const want = "Syntax Error: Unexpected END [line: 1, column: 1]\n" +
		"Syntax Error: Switch name expected [line: 2, column: 1]\n" +
		"Syntax Error: Unexpected END [line: 3, column: 1]\n" +
		"Syntax Error: Expression expected [line: 4, column: 6]\n"
	tree := Parse(bad)
	if got := tree.ErrorsOnly(); got != want {
		t.Errorf("errors only %q, want %q", got, want)
	}
	for _, text := range []string{tree.Verbose(), tree.Compact()} {
		if !strings.HasPrefix(text, want+"Main") || !strings.Contains(text, "Token :=") {
			t.Errorf("lost order or recovery tokens:\n%s", text)
		}
	}
	for _, code := range []string{"", "Unknown(Missing);", "type T=class F:Integer end", "{$I 'none.pas'}"} {
		if messages := Parse(code).ErrorsOnly(); messages != "" {
			t.Errorf("unexpected messages for %q: %s", code, messages)
		}
	}
}

func TestMalformedOutline(t *testing.T) {
	tree := Parse("a := ;")
	const message = "Syntax Error: Expression expected [line: 1, column: 6]\n"
	if tree.ErrorsOnly() != message || !strings.HasPrefix(tree.Compact(), message+"Main,") || !strings.HasPrefix(tree.Verbose(), message+"Main\n") {
		t.Fatalf("malformed assignment must not pass as empty: %q, %q, %q", tree.ErrorsOnly(), tree.Compact(), tree.Verbose())
	}
}

func TestSwitchArgumentMessages(t *testing.T) {
	const prefix = "Syntax Error: End of string constant not found (end of line)"
	for _, tc := range []struct{ name, code, want string }{
		{"only message", "{$I 'oops}", prefix + " [line: 1, column: 5]\n"},
		{"on following line", "π();\r\n  {$I 'oops}\r\na := ;",
			prefix + " [line: 2, column: 7]\nSyntax Error: Expression expected [line: 3, column: 6]\n"},
		{"inside multiline switch", "ok();\n  {$I\n  'oops}", prefix + " [line: 3, column: 3]\n"},
		{"quoted path", "ok();\n  {$I 'a file that does not exist.pas'}\nNext();", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := Parse(tc.code)
			if got := tree.ErrorsOnly(); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			for _, text := range []string{tree.Compact(), tree.Verbose()} {
				if !strings.HasPrefix(text, tc.want+"Main") || !strings.Contains(text, "Token switch <<{$I>>") ||
					!strings.Contains(text, "Token }") {
					t.Errorf("missing switch or message prefix: %q", text)
				}
			}
		})
	}
}
