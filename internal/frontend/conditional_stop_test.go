package frontend

import (
	"strings"
	"testing"
)

func TestCompile_UnterminatedConditionalExpression(t *testing.T) {
	for _, tt := range []struct {
		name, source, want string
	}{
		{"standalone", "{$if )", "Syntax Error: Expression expected [line: 1, column: 6]"},
		{"parameter", "procedure Hello(s : {$if );", "Syntax Error: Expression expected [line: 1, column: 26]"},
		{"interface", "type\n   IIntf = Interface\n      procedure Hello(s : {$if );\n   end;", "Syntax Error: Expression expected [line: 3, column: 32]"},
		{"earlier message", "{$ERROR 'first'}\n{$IF\n  )", "Compile Error: first [line: 1, column: 3]\nSyntax Error: Expression expected [line: 3, column: 3]"},
		{"earlier stop", "var x := ;\n{$if );", "Syntax Error: Expression expected [line: 1, column: 10]"},
		{"skip end checks", "procedure P; forward;\n{$if );", "Syntax Error: Expression expected [line: 2, column: 6]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := CompileWithOptions(tt.source, Options{})
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
			if !result.HasParserStop() {
				t.Fatalf("expected a compiler stop, got %+v", result.Diagnostics)
			}
		})
	}
}

func TestCompile_UnterminatedConditionalBrace(t *testing.T) {
	for _, source := range []string{"{$if false}\n{$if )", "{$if true}\n{$if False"} {
		result := CompileWithOptions(source, Options{})
		if got, want := strings.Join(result.DiagnosticStrings(), "\n"), `Syntax Error: "}" expected [line: 2, column: 6]`; got != want {
			t.Fatalf("%q: got %q, want %q", source, got, want)
		}
	}
}
