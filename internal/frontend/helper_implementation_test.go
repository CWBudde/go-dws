package frontend

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func assertCallableDiagnostics(t *testing.T, source string, want ...string) {
	t.Helper()
	for _, compatibility := range []bool{false, true} {
		result := CompileWithOptions(source, Options{
			HintsLevel: semantic.HintsLevelPedantic, DWScriptCompatibility: compatibility,
		})
		if got := result.DiagnosticStrings(); !slices.Equal(got, want) {
			t.Errorf("compatibility=%t\n%s\ngot %q\nwant %q", compatibility, source, got, want)
		}
	}
}

func TestCompile_HelperImplementationBySignature(t *testing.T) {
	const (
		decl = `type H = helper for Integer
 procedure Pick(x: Integer); overload;
 procedure Pick(x: String); overload;
end;
`
		intBody    = "procedure H.Pick(x: Integer); begin end;\n"
		strBody    = "procedure H.Pick(x: String); begin end;\n"
		missingInt = `Syntax Error: Method "Pick" of class "H" not implemented [line: 2, column: 12]`
		missingStr = `Syntax Error: Method "Pick" of class "H" not implemented [line: 3, column: 12]`
	)
	for _, tt := range []struct {
		name, source string
		want         []string
	}{
		{"integer only", decl + intBody, []string{missingStr}},
		{"string only", decl + strBody, []string{missingInt}},
		{"case", decl + "procedure h.pICK(x: Integer); begin end;", []string{missingStr}},
		{"both", decl + intBody + strBody, nil},
		{"reversed bodies", decl + strBody + intBody, nil},
		{"both missing", decl, []string{missingInt, missingStr}},
		{"duplicate", decl + intBody + intBody, []string{
			`Syntax Error: There is already a method with name "Pick" [line: 6, column: 29]`, missingStr,
		}},
		{"inline duplicate", "type H = helper for Integer procedure Pick(x: Integer); begin end; end;\n" + intBody, []string{
			`Syntax Error: There is already a method with name "Pick" [line: 2, column: 29]`,
		}},
		{"exemptions", `type H = helper for Integer
 procedure A; empty;
 procedure B; abstract;
 procedure C; external;
 procedure D; begin end;
end;`, nil},
		{"exempt sibling", `type H = helper for Integer
 procedure Pick(x: Integer); overload;
 procedure Pick(x: String); overload; empty;
end;`, []string{missingInt}},
		{"stop", decl + "SizeOf(Print(1));", []string{"Syntax Error: Invalid Operands [line: 5, column: 8]"}},
		{"unknown name", decl + "Missing;", []string{`Syntax Error: Unknown name "Missing" [line: 5, column: 1]`}},
		{"owners in symbol table order", decl + `type T = class procedure Last; end;
type G = helper for String procedure pICK; end;`, []string{
			`Syntax Error: Method "pICK" of class "G" not implemented [line: 6, column: 38]`,
			missingInt, missingStr,
			`Syntax Error: Method "Last" of class "T" not implemented [line: 5, column: 26]`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertCallableDiagnostics(t, tt.source, tt.want...)
		})
	}
}
