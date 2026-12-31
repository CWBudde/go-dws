package frontend

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_MethodOverloadAmbiguity(t *testing.T) {
	const ambiguous = `Syntax Error: Overload of "Pick" will be ambiguous with a previously declared version [line: 3, column: 3]`
	// ReadMethodDecl reports a conflicting overload and still adds it
	// to the type. Both bodyless declarations survive until initialization.
	const first = `Syntax Error: Method "Pick" of class "T" not implemented [line: 2, column: 13]`
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"duplicate class signature", `type T = class
  procedure Pick; overload; begin end;
  procedure Pick; overload; begin end;
end;`, []string{ambiguous}},
		{"class result only", `type T = class
  procedure Pick(x: Integer); overload; begin end;
  function Pick(y: Integer): Integer; overload; begin Result := y; end;
end;`, []string{ambiguous}},
		{"duplicate record signature", `type T = record
  procedure Pick; overload;
  procedure Pick; overload;
end;`, []string{ambiguous, "Syntax Error: Record has no field members [line: 4, column: 1]", first,
			`Syntax Error: Method "Pick" of class "T" not implemented [line: 3, column: 13]`}},
		{"record result only", `type T = record X: Integer;
  procedure Pick(x: Integer); overload;
  function Pick(y: Integer): Integer; overload;
end;`, []string{ambiguous, first,
			`Syntax Error: Method "Pick" of class "T" not implemented [line: 3, column: 12]`}},
		{"different parameter types", `type T = record X: Integer;
  procedure Pick(x: Integer); overload;
  procedure Pick(y: String); overload;
end;
procedure T.Pick(y: String); begin end;
procedure T.Pick(x: Integer); begin end;`, nil},
		{"qualified implementation", `type T = class
  procedure Pick(x: Integer); overload;
  procedure Pick(y: String); overload;
end;
procedure T.Pick(y: String); begin end;
procedure T.Pick(x: Integer); begin end;`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Compile(tc.source, "", semantic.HintsLevelDisabled)
			if got := res.DiagnosticStrings(); !slices.Equal(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
