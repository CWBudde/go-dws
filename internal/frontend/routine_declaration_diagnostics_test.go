package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/printer"
)

// TestCompile_RoutineDeclarationDiagnostics pins DWScript's exact sentences,
// anchors and ordering for overload and forward-declaration errors (PLAN.md §4
// F7). Each case mirrors a fixture under testdata/fixtures.
func TestCompile_RoutineDeclarationDiagnostics(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			// OverloadsFail/default_params: capitalized sentences; the duplicate
			// is anchored after the directives (the `begin`), the ambiguity at
			// the declaration keyword.
			name: "overload sentences and anchors",
			source: `procedure Test; overload;
begin
end;

procedure Test(a : Integer = 0); overload;
begin
end;

procedure Test1(a : String; b : Integer); overload;
begin
end;

procedure Test1(a : String; b : Integer); overload;
begin
end;
`,
			want: []string{
				`Syntax Error: Overload of "Test" will be ambiguous with a previously declared version [line: 5, column: 1]`,
				`Syntax Error: There is already a method with name "Test1" [line: 14, column: 1]`,
			},
		},
		{
			// OverloadsFail/overload_missing: the directive sentence names the
			// kind of the set's first overload.
			name: "missing overload directive",
			source: `procedure Test(i : Integer); overload;
begin
end;

procedure Test(s : String; t : String); overload;
begin
end;

function Test(s : String) : String;
begin
end;
`,
			want: []string{
				`Syntax Error: Overloaded procedure "Test" must be marked with the "overload" directive [line: 9, column: 1]`,
			},
		},
		{
			// FailureScripts/forward_missing1.
			name: "unimplemented forwards",
			source: `function Test1 : String; forward;
procedure Test2; forward;

PrintLn('hello');
`,
			want: []string{
				`Syntax Error: The function "Test1" was forward declared but not implemented [line: 1, column: 10]`,
				`Syntax Error: The function "Test2" was forward declared but not implemented [line: 2, column: 11]`,
			},
		},
		{
			// OverloadsFail/forwards and overload_func_ptr_param: reported after
			// every other error, sorted by name, overloads latest-first; a
			// missing directive is reported before default-parameter ambiguity
			// and leaves the forward unimplemented.
			name: "forward ordering",
			source: `procedure Zeta; forward;
procedure Test(s : String); overload; forward;
function Test(i : Integer) : String; overload; forward;
procedure Alpha; forward;

function Test(i : Integer = 0) : String;
begin
end;
`,
			want: []string{
				`Syntax Error: Overloaded procedure "Test" must be marked with the "overload" directive [line: 6, column: 1]`,
				`Syntax Error: The function "Alpha" was forward declared but not implemented [line: 4, column: 11]`,
				`Syntax Error: The function "Test" was forward declared but not implemented [line: 3, column: 10]`,
				`Syntax Error: The function "Test" was forward declared but not implemented [line: 2, column: 11]`,
				`Syntax Error: The function "Zeta" was forward declared but not implemented [line: 1, column: 11]`,
			},
		},
		{
			// FailureScripts/forward_multiple1.
			name: "duplicate forward",
			source: `procedure Proc1; forward;
procedure Proc1; forward;

procedure Proc1;
begin
end;
`,
			want: []string{
				`Syntax Error: There is already a forward declaration of this function [line: 2, column: 18]`,
			},
		},
		{
			// FailureScripts/declaration_mismatch2: a mismatched implementation
			// still implements its forward.
			name: "mismatched implementation binds",
			source: `procedure Test1; forward;

procedure Test1(i : Integer);
begin
end;
`,
			want: []string{
				`Syntax Error: Expected 0 parameters (instead of 1) [line: 4, column: 1]`,
			},
		},
		{
			// FailureScripts/class_external: `forward` on an external routine
			// leaves nothing to implement.
			name:   "external forward",
			source: "procedure Ext; external; forward;\n",
			want:   nil,
		},
		{
			// FailureScripts/property_write3: an unknown name in an expression
			// is a compiler stop upstream, so the end-of-program check never runs.
			name: "compiler stop skips forward check",
			source: `procedure Proc1; forward;

PrintLn(bug);
`,
			want: []string{
				`Syntax Error: Unknown name "bug" [line: 3, column: 9]`,
			},
		},
		{
			// AssociativeFail/contains.
			name: "nil spelling",
			source: `var s : array [String] of Boolean;
PrintLn(nil in s);
`,
			want: []string{
				`Syntax Error: Incompatible types: "nil" and "String" [line: 2, column: 13]`,
			},
		},
		{
			// FailureScripts/incorrect_type1: the declared type's own spelling.
			name: "parameter type spelling",
			source: `procedure Log(AStr : string);
begin
end;

Log(1.5);
`,
			want: []string{
				`Syntax Error: Argument 0 expects type "String" instead of "Float" [line: 5, column: 5]`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Compile(tt.source, "test.pas", semantic.HintsLevelPedantic)
			var got []string
			for _, d := range result.DiagnosticStrings() {
				if !strings.HasPrefix(d, "Hint:") {
					got = append(got, d)
				}
			}
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Fatalf("diagnostics mismatch\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}

// TestCompile_UnitInterfaceForwards checks that routines declared in a unit's
// interface but never implemented are reported (OverloadsFail/forwards_unit),
// and that interface externals are not.
func TestCompile_UnitInterfaceForwards(t *testing.T) {
	source := `unit test;

interface

procedure Test; overload;
procedure Test(s : String); overload;
function Ext(v : Variant) : Integer; external;

implementation

procedure Test;
begin
end;

end.`
	result := Compile(source, "test.pas", semantic.HintsLevelPedantic)
	got := result.DiagnosticStrings()
	want := []string{
		`Syntax Error: The function "Test" was forward declared but not implemented [line: 6, column: 11]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diagnostics mismatch\n got: %q\nwant: %q", got, want)
	}
}

// TestCompile_CompilerStopDropsDeferredForwards pins that a parser compiler stop
// suppresses the unimplemented-forward check entirely, not just the diagnostics
// positioned after the stop. Upstream raises ECompileError at AddCompilerStop,
// which unwinds past TSymbolTable.Initialize, where the check lives.
func TestCompile_CompilerStopDropsDeferredForwards(t *testing.T) {
	source := `procedure P; forward;
Length(1);
PrintLn(1 + );
`
	result := Compile(source, "test.dws", semantic.HintsLevelPedantic)
	got := result.DiagnosticStrings()
	want := []string{
		`Syntax Error: Invalid argument type [line: 2, column: 8]`,
		`Syntax Error: Expression expected [line: 3, column: 13]`,
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("diagnostics mismatch\n got: %q\nwant: %q", got, want)
	}
}

// TestCompile_CompilerStopKeepsUnitDiagnostics pins that the main source's stop
// position is not applied to diagnostics of an imported unit: they belong to
// another source, so their line and column are not comparable.
func TestCompile_CompilerStopKeepsUnitDiagnostics(t *testing.T) {
	dir := t.TempDir()
	unit := `unit MyUnit;
interface
implementation
procedure Bad;
begin
  Undefined1 := 1;
end;
end.
`
	if err := os.WriteFile(filepath.Join(dir, "MyUnit.pas"), []byte(unit), 0o600); err != nil {
		t.Fatalf("writing unit: %v", err)
	}
	source := `uses MyUnit;
PrintLn(1 + );
`
	result := CompileWithOptions(source, Options{
		Filename:        filepath.Join(dir, "main.dws"),
		UnitSearchPaths: []string{dir},
		HintsLevel:      semantic.HintsLevelPedantic,
	})
	got := strings.Join(result.DiagnosticStrings(), "\n")
	if !strings.Contains(got, `Unknown name "Undefined1" [line: 6, column: 3]`) {
		t.Fatalf("unit diagnostic dropped by the main file's stop position: %q", got)
	}
}

func TestCompile_PlainRoutineNameConflict(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "func_external.pas"), "", fixtureExpectation(t, "func_external.txt"))
	assertDiagnostics(t, "procedure Pick; begin end;\nprocedure pICK; begin Missing; end;", "", []string{
		`Syntax Error: Name "pICK" already exists [line: 2, column: 11]`,
		`Syntax Error: Unknown name "Missing" [line: 2, column: 23]`,
	})
}

func TestCompile_OrdinaryForwardHeaders(t *testing.T) {
	for _, name := range []string{"declaration_mismatch1", "declaration_mismatch2", "default_params2"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("case insensitive and equivalent constant", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(X: Integer = 1+2); forward; procedure P(x: Integer = 3); begin end; P();", "", nil)
	})
	t.Run("parameter diagnostic priority and original body scope", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(var value: Integer; text: String); forward;
procedure P(other: String; var text: Integer);
  begin PrintLn(value); PrintLn(text); end;`, "", []string{
			`Syntax Error: Parameter 0 - Name "value" expected [line: 3, column: 3]`,
			`Syntax Error: Parameter 1 - Type "String" expected (instead of "Integer") [line: 3, column: 3]`,
		})
	})
	t.Run("count mismatch checks body and preserves calls", func(t *testing.T) {
		assertDiagnostics(t, `procedure P(x: Integer); forward;
procedure P;
begin PrintLn(x); end;
P(1);`, "", []string{
			`Syntax Error: Expected 1 parameters (instead of 0) [line: 3, column: 1]`,
		})
	})
	t.Run("before local declarations", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(x: Integer); forward;\nprocedure P(y: Integer); {header}\nvar i: Integer; begin i := x; PrintLn(i); end;", "", []string{
			`Syntax Error: Parameter 0 - Name "x" expected [line: 3, column: 1]`,
		})
	})
}

func TestCompile_DuplicateParameterNames(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "params2.pas"), "", fixtureExpectation(t, "params2.txt"))
	assertDiagnostics(t, "procedure P(x: Integer; X: String); begin end;\nprocedure Q(X: Integer); begin end;\nP(1, 'ok');", "", []string{
		`Syntax Error: Name "X" already exists [line: 1, column: 25]`,
	})
	assertDiagnostics(t, "procedure P(x, X: Integer; x: Boolean); begin end;", "", []string{
		`Syntax Error: Name "X" already exists [line: 1, column: 16]`,
		`Syntax Error: Name "x" already exists [line: 1, column: 28]`,
	})
}

func TestCompile_ExternalDeclarations(t *testing.T) {
	t.Run("preserve diagnostics before malformed name", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "class_external.pas"), "", fixtureExpectation(t, "class_external.txt"))
	})
	t.Run("external owner and standalone routine", func(t *testing.T) {
		assertDiagnostics(t, `type THost = class external
  procedure Named; external 'hello';
  procedure Bare; external;
  procedure Implicit;
end;
procedure FreeProc; external;`, "", nil)
	})
	t.Run("ordinary owner after another directive", func(t *testing.T) {
		assertDiagnostics(t, `type TLocal = class
  class procedure P; static;
    external;
end;`, "", []string{
			`Syntax Error: "TLocal.P" is not external [line: 3, column: 5]`,
		})
	})
	t.Run("external forward hint", func(t *testing.T) {
		const source = "procedure Ext; external; forward;"
		assertDiagnostics(t, source, "", []string{
			`Hint: "forward" is meaningless for external functions [line: 1, column: 26]`,
		})
		if got := Compile(source, "", semantic.HintsLevelDisabled).DiagnosticStrings(); len(got) != 0 {
			t.Fatalf("hints disabled: %v", got)
		}
	})
}

func TestCompile_ExternalPropertyDirective(t *testing.T) {
	t.Run("named directive retained", func(t *testing.T) {
		const source = "function Item(i: Integer): String; external 'it''s' property;"
		result := Compile(source, "", semantic.HintsLevelPedantic)
		if got := result.DiagnosticStrings(); len(got) != 0 {
			t.Fatal(got)
		}
		rendered := printer.New(printer.DefaultOptions()).Print(result.Program)
		if !strings.Contains(rendered, "external 'it''s' property;") {
			t.Fatalf("lost external property directive in %q", rendered)
		}
		assertDiagnostics(t, rendered, "", nil)
	})
	t.Run("fixture", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "external_property.pas"), "", fixtureExpectation(t, "external_property.txt"))
	})
	t.Run("grouped parameters and missing result", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(a,b: Integer); external 'host'\n  property;\nprocedure Q; external;", "", []string{
			"Syntax Error: External properties require a type [line: 2, column: 3]",
			"Syntax Error: External properties can only have zero or one argument [line: 2, column: 3]",
		})
	})
	t.Run("zero or one parameter", func(t *testing.T) {
		assertDiagnostics(t, `function Count: Integer; external property;
function Item(i: Integer): String; external 'value' property;
type THost = class external
  function Number: Integer; external property;
end;`, "", nil)
	})
}
