package frontend

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCompile_RequiredParameterDefault(t *testing.T) {
	for _, name := range []string{"default_params1", "params1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("one error per group", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(a: Integer = 1; b, c: String; d: Integer); external;", "", []string{
			"Syntax Error: Default value required [line: 1, column: 41]",
			"Syntax Error: Default value required [line: 1, column: 53]",
		})
	})
	t.Run("rejected default still starts optional groups", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(var a: Integer = 1; b: String); external;", "", []string{
			"Syntax Error: var parameter cannot have a default value [line: 1, column: 28]",
			"Syntax Error: Default value required [line: 1, column: 42]",
		})
	})
	t.Run("valid grouped defaults", func(t *testing.T) {
		assertDiagnostics(t, "procedure P(a: Integer; b, c: String = ''); external;", "", nil)
	})
}

// Keep each parameter group on line two so every reader has the same
// diagnostic anchors. A comma-separated group shares one initializer.
func TestCompile_DefaultParameterForms(t *testing.T) {
	for _, form := range []struct{ name, header, tail string }{
		{"routine", "procedure P", "; external;"},
		{"pointer", "type P = procedure", ";"},
		{"nested pointer", "procedure Take(cb: procedure", "); external;"},
		{"method", "type T = class procedure P", "; begin end; end;"},
		{"constructor", "type T = class constructor Create", "; begin end; end;"},
		{"record", "type R = record i: Integer; procedure P", "; begin end; end;"},
		{"interface", "type I = interface procedure P", "; end;"},
		{"helper", "type H = helper for Integer procedure P", "; begin end; end;"},
		{"anonymous function", "var f := function", ": Integer begin Result:=1; end;"},
		{"anonymous procedure", "var f := procedure", " begin end;"},
		{"lambda", "var f := lambda", " => 1;"},
	} {
		t.Run(form.name, func(t *testing.T) {
			check := func(params string, want ...string) {
				t.Helper()
				assertCallableDiagnostics(t, form.header+"(\n"+params+")"+form.tail, want...)
			}
			check("a,b: Float = 2")
			check("a,b: Float = Random; c,d: Integer",
				"Syntax Error: Constant expression expected [line: 2, column: 20]",
				"Syntax Error: Default value required [line: 2, column: 34]")
			check("a,b: Integer = 1.5", `Syntax Error: Incompatible types: "Integer" and "Float" [line: 2, column: 14]`)
			check("a,b: array of const", "Syntax Error: open array parameter must be const [line: 2, column: 15]")
			check("const a,b: array of const")
			check("a,b: array of Variant")
			for _, modifier := range []string{"lazy", "var", "const"} {
				check(modifier+" a,b: Float = Random; c,d: Integer",
					fmt.Sprintf("Syntax Error: %s parameter cannot have a default value [line: 2, column: %d]", modifier, len(modifier)+13),
					fmt.Sprintf("Syntax Error: Constant expression expected [line: 2, column: %d]", len(modifier)+21),
					fmt.Sprintf("Syntax Error: Default value required [line: 2, column: %d]", len(modifier)+35))
			}
		})
	}
}

func TestCompile_DefaultParameterSites(t *testing.T) {
	const nonconstant = "Syntax Error: Constant expression expected [line: 2, column: 18]"
	assertCallableDiagnostics(t, "type P = procedure(a: Float = Random);",
		"Syntax Error: Constant expression expected [line: 1, column: 37]")
	assertCallableDiagnostics(t, "type P = function(\na: Float = Random): Integer of object;", nonconstant,
		"Hint: OF OBJECT modifier is legacy and ignored [line: 2, column: 32]")
	assertCallableDiagnostics(t, "type P = reference to procedure(\na: Float = Random);",
		"Hint: REFERENCE TO modifier is legacy and ignored [line: 1, column: 20]", nonconstant)
	assertCallableDiagnostics(t, "type P = function(a: Float): Float; var f: P := lambda(\na: Float = Random) => a;", nonconstant)
	assertCallableDiagnostics(t, "var f := procedure(a: Integer = 4) begin\nPrint(Missing); end;",
		`Syntax Error: Unknown name "Missing" [line: 2, column: 7]`)
	assertCallableDiagnostics(t, "type P = procedure(\na,b: Float = Missing);",
		`Syntax Error: Unknown name "Missing" [line: 2, column: 14]`)
	for _, owner := range []string{"record i: Integer;", "helper for Integer", "class"} {
		source := "type T = " + owner + " procedure P(a: Float); end; procedure T.P(\na: Float = Random); begin end;"
		assertCallableDiagnostics(t, source, nonconstant)
	}
	// Operator operands are types. The routine named by USES has the defaults.
	assertCallableDiagnostics(t, "operator + (Integer, Float = 3): Float uses F;",
		`Syntax Error: ")" expected [line: 1, column: 28]`)
	const op = "function F(a: String; b: Float = %s): String; begin Result := a; end; operator + (String, Float): String uses F;"
	assertCallableDiagnostics(t, fmt.Sprintf(op, "2"))
	assertCallableDiagnostics(t, fmt.Sprintf(op, "Random"), "Syntax Error: Constant expression expected [line: 1, column: 40]")
	assertCallableDiagnostics(t, `type H = helper for Integer procedure P(a: Float = Random); begin end; end;
var x := 1;
x.P();
H.P(x);`,
		"Syntax Error: Constant expression expected [line: 1, column: 58]",
		"Syntax Error: More arguments expected [line: 3, column: 3]",
		"Syntax Error: More arguments expected [line: 4, column: 3]")
}

func TestCompile_ImportedParameterDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, header, body string
		want               []string
	}{
		{"valid", "procedure P(a: Float = 2);", "procedure P(a: Float); begin end;", nil},
		{"interface", "procedure P(a: Float = Random);", "procedure P(a: Float); begin end;", []string{"Syntax Error: Constant expression expected [line: 3, column: 30, file: U]"}},
		{"implementation", "procedure P(a: Float);", "procedure P(a: Float = Random); begin end;", []string{"Syntax Error: Constant expression expected [line: 5, column: 30, file: U]"}},
		{"pointer", "type P = procedure(a: Float = Random);", "", []string{"Syntax Error: Constant expression expected [line: 3, column: 37, file: U]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			unit := "unit U;\ninterface\n" + tc.header + "\nimplementation\n" + tc.body + "\nend."
			if err := os.WriteFile(filepath.Join(dir, "U.pas"), []byte(unit), 0600); err != nil {
				t.Fatal(err)
			}
			for _, compat := range []bool{false, true} {
				res := CompileWithOptions("uses U;", Options{UnitSearchPaths: []string{dir}, DWScriptCompatibility: compat})
				if got := res.DiagnosticStrings(); !slices.Equal(got, tc.want) || res.HasFatalDiagnostics() != (len(tc.want) > 0) {
					t.Errorf("compatibility=%t: got %q, want %q", compat, got, tc.want)
				}
			}
		})
	}
}
