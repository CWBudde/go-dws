package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_AddressOfDiagnostics(t *testing.T) {
	for _, name := range []string{"field_init1", "dyn_array3", "func_ptr6", "at_integer"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("nested address operator stops at the second token", func(t *testing.T) {
		result := Compile("var p := @  @IntToStr; Missing;", "nested.pas", semantic.HintsLevelPedantic)
		if len(result.Diagnostics) != 1 || !result.Diagnostics[0].Stop || result.Diagnostics[0].Column != 13 {
			t.Fatalf("want a single stop at the second @, got %v", result.DiagnosticStrings())
		}
	})

	t.Run("routine values remain valid array elements", func(t *testing.T) {
		assertDiagnostics(t, `type TProc = procedure;
procedure Work; begin end;
var a: array of TProc;
var p: TProc := @Work;
a.Add(@Work);
a.Add(p);
a.Add(nil);`, "callbacks.pas", nil)
	})
}

func TestCompile_OverloadedConversionAddress(t *testing.T) {
	t.Run("case hint before ambiguity", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "func_ptr_constant_ambiguous.pas"), "", fixtureExpectation(t, "func_ptr_constant_ambiguous.txt"))
	})
	for _, tc := range []struct {
		name, source, want string
	}{
		{"stops at read", "var f := @StrToInt;\nAssigned(f); Missing;", `Syntax Error: Ambiguous matching overloads of "StrToInt" [line: 2, column: 10]`},
		{"call through unresolved address", "var f := @FloatToStr;\nPrintLn(f(1.0));", `Syntax Error: Ambiguous matching overloads of "FloatToStr" [line: 2, column: 9]`},
		{"no read", "var f := @IntToStr;", ""},
		{"optional arguments", "var f := @IntToHex; if Assigned(f) then PrintLn(f(5,1));", ""},
		{"typed single parameter", "type T = function(i: Integer): String; var f: T := @IntToStr; if Assigned(f) then PrintLn(f(5));", ""},
		{"typed two parameters", "type T = function(i,b: Integer): String; var f: T := @IntToStr; if Assigned(f) then PrintLn(f(5,2));", ""},
		{"typed read", "type T = function(i: Integer): String; var f := @IntToStr; var g: T := f; PrintLn(g(5));", ""},
		{"typed assignment preserves the original ambiguity", "type T = function(i: Integer): String; var f := @IntToStr; var g: T; g := f;\nAssigned(f);", `Syntax Error: Ambiguous matching overloads of "IntToStr" [line: 2, column: 10]`},
		{"shadowed builtin", "function IntToStr(i: Integer): String; begin Result := ''; end; var f := @IntToStr; Assigned(f);", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := Compile(tc.source, "", semantic.HintsLevelDisabled)
			if tc.want == "" {
				if len(result.Diagnostics) > 0 {
					t.Fatalf("unexpected diagnostics %v", result.DiagnosticStrings())
				}
			} else if len(result.Diagnostics) != 1 || !result.Diagnostics[0].Stop || result.DiagnosticStrings()[0] != tc.want {
				t.Fatalf("got %v, want compiler stop %q", result.DiagnosticStrings(), tc.want)
			}
		})
	}
}

func TestCompile_LocalDelegateUsage(t *testing.T) {
	// go-dws supports nested routine references, as in DWScript with
	// coAllowClosures. Initializing a delegate counts as a reference.
	const prefix = `type TProc = procedure;
procedure Global; begin end;
procedure Outer; begin
  procedure Inner; begin end;
`
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"bare local routine", "var p: TProc := Inner;", nil},
		{"explicit local address", "var p: TProc := @Inner;", nil},
		{"inferred local address", "var p := @Inner;", nil},
		{"captured from outer routine", "procedure Nested; begin var p: TProc := Inner; end; Nested;", nil},
		{"top-level reference", "Inner; var p: TProc := Global;", nil},
		{"uninitialized pointer remains unused", "Inner; var p: TProc;", []string{`Hint: Variable "p" declared but not used [line: 5, column: 12]`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertDiagnostics(t, prefix+tc.body+"\nend; Outer;", "", tc.want)
		})
	}
}
