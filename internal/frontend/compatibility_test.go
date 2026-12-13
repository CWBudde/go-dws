package frontend

import (
	"fmt"
	"slices"
	"testing"
)

func TestCompatibilityLazyCallback(t *testing.T) {
	const source = `type TProc = procedure;
procedure Take(lazy action: TProc);
begin action(); end;`
	for _, strict := range []bool{false, true} {
		result := CompileWithOptions(source, Options{DWScriptCompatibility: strict})
		var want []string
		if strict {
			want = []string{"Syntax Error: Lazy parameter cannot be a function pointer [line: 2, column: 29]"}
		}
		if got := result.DiagnosticStrings(); !slices.Equal(got, want) {
			t.Fatalf("compatibility=%t: got %q, want %q", strict, got, want)
		}
	}
}

func TestCompatibilityLazyCallbackContexts(t *testing.T) {
	const prefix = "type TProc = procedure; "
	for _, tc := range []struct {
		decl   string
		column int
	}{
		{"procedure Take(lazy a,b: TProc); begin end;", 50},
		{"type TAlias = TProc; procedure Take(lazy x: TAlias); begin end;", 69},
		{"type T = class procedure Take(lazy x: TProc); begin end; end;", 63},
		{"type T = record procedure Take(lazy x: TProc); begin end; end;", 64},
		{"type T = interface procedure Take(lazy x: TProc); end;", 67},
		{"type T = procedure(lazy x: TProc);", 52},
		{"type H = helper for Integer procedure Take(lazy x: TProc); begin end; end;", 76},
		{"procedure Test(lazy x: Integer); begin end;", 0},
	} {
		t.Run(tc.decl, func(t *testing.T) {
			result := CompileWithOptions(prefix+tc.decl, Options{DWScriptCompatibility: true})
			var want []string
			if tc.column > 0 {
				want = []string{fmt.Sprintf("Syntax Error: Lazy parameter cannot be a function pointer [line: 1, column: %d]", tc.column)}
			}
			if got := result.DiagnosticStrings(); !slices.Equal(got, want) {
				t.Fatalf("got %q, want %q", got, want)
			}
		})
	}
}
