package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_ReservedSpecialNames(t *testing.T) {
	t.Run("declaration order", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "special_funcs3.pas"), "", fixtureExpectation(t, "special_funcs3.txt"))
	})
	t.Run("grouped declarations and case", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
  X, oRd: Integer;
end;
var Y, dEc: Integer;
procedure DebugBreak; begin end;`, "", []string{
			`Syntax Error: Name "oRd" is reserved [line: 2, column: 6]`,
			`Syntax Error: Name "dEc" is reserved [line: 4, column: 8]`,
			`Syntax Error: Name "DebugBreak" is reserved [line: 5, column: 11]`,
		})
	})
	t.Run("members and default", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
  F: Integer;
  property Assert: Integer read F;
  procedure Length;
end;
procedure T.Length; begin end;
type THost = class external
  Ord: Integer;
end;
function Default: Integer; begin Result := 0; end;`, "", nil)
	})
}

// During recovery the declared name still shadows the intrinsic. A later
// use, including a routine address or range bound, must not demand '('.
func TestCompile_ReservedNameRecovery(t *testing.T) {
	for _, tc := range []struct{ source, want string }{
		{"var Low: Integer := 3; PrintLn(Low);", `Syntax Error: Name "Low" is reserved [line: 1, column: 5]`},
		{"function Low: Integer; begin Result := 3; end; PrintLn(Low);", `Syntax Error: Name "Low" is reserved [line: 1, column: 10]`},
		{"type F = function(X: Integer): Integer; function Length(X: Integer): Integer; begin Result := X+1; end; var P: F := @Length; PrintLn(P(7));", `Syntax Error: Name "Length" is reserved [line: 1, column: 50]`},
		{"function Length: Integer; begin Result := 1; end; case 1 of Length..2: PrintLn(1); end;", `Syntax Error: Name "Length" is reserved [line: 1, column: 10]`},
		{"function Low: Integer; begin Result := 1; end; PrintLn(1 in [Low..2]);", `Syntax Error: Name "Low" is reserved [line: 1, column: 10]`},
		{"var Length := 3; Length := 4; Length += 1; PrintLn(Length);", `Syntax Error: Name "Length" is reserved [line: 1, column: 5]`},
		{"var Low: Integer := 3; var I := Low; PrintLn(I);", `Syntax Error: Name "Low" is reserved [line: 1, column: 5]`},
		{"function Low: Integer; begin Result := 3; end; var I := Low; PrintLn(I);", `Syntax Error: Name "Low" is reserved [line: 1, column: 10]`},
	} {
		t.Run(tc.source, func(t *testing.T) {
			got := Compile(tc.source, "", semantic.HintsLevelDisabled).DiagnosticStrings()
			if len(got) != 1 || got[0] != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestCompile_ForwardClassMember(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "class_not_defined.pas"), "", fixtureExpectation(t, "class_not_defined.txt"))
	assertDiagnostics(t, "type T = class; type T = class end; PrintLn(T.ClassName);", "", nil)
}
