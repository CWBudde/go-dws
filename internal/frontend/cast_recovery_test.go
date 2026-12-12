package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_CastRecoveryFixtures(t *testing.T) {
	for _, name := range []string{"as_error", "object_relops", "as_invalid_right", "cast_string", "cast_base_type"} {
		t.Run(name, func(t *testing.T) {
			root := filepath.Join("..", "..", "testdata", "fixtures", "FailureScripts", name)
			source, err := os.ReadFile(root + ".pas")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(root + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			assertDiagnostics(t, string(source), name+".pas", strings.Split(strings.TrimSpace(string(want)), "\n"))
		})
	}
}

func TestCompile_CastRecoveryCategories(t *testing.T) {
	for _, tt := range []struct {
		source string
		want   []string
	}{
		{"var o: TObject;\nPrintLn(1=o);", []string{`Syntax Error: Object expected [line: 2, column: 10]`}},
		{"var c: TClass;\nPrintLn(1=c);", []string{`Syntax Error: Class reference expected [line: 2, column: 10]`}},
		{"var i: IInterface;\nPrintLn(1=i);", []string{`Syntax Error: Interface expected [line: 2, column: 10]`}},
		{"var c: TClass;\nPrintLn(c as 42);\nPrintLn(Missing);", []string{`Syntax Error: Class reference expected [line: 2, column: 11]`}},
		{"var o: TObject;\nPrintLn(o as Missing);\nPrintLn(AnotherMissing);", []string{`Syntax Error: Unknown name "Missing" [line: 2, column: 14]`}},
	} {
		t.Run(tt.source, func(t *testing.T) { assertDiagnostics(t, tt.source, "<test>", tt.want) })
	}
}

func TestCompile_CastTargetUnknownChildrenStop(t *testing.T) {
	for _, operator := range []string{"as", "is"} {
		t.Run(operator+" qualified", func(t *testing.T) {
			assertDiagnostics(t, "var o: TObject;\nPrintLn(o "+operator+" Missing.Target);\nPrintLn(Later);", "<test>", []string{`Syntax Error: Unknown name "Missing" [line: 2, column: 14]`})
		})
		t.Run(operator+" call argument", func(t *testing.T) {
			source := "var o: TObject;\nfunction Target(x: Integer): TClass; begin Result := TObject; end;\nPrintLn(o " + operator + " Target(Missing));\nPrintLn(Later);"
			assertDiagnostics(t, source, "<test>", []string{`Syntax Error: Unknown name "Missing" [line: 3, column: 21]`})
		})
	}
}

func TestCompile_CastQualifiedValueShadow(t *testing.T) {
	for _, namespace := range []string{"System", "Internal"} {
		for _, source := range []string{
			"type THolder = record TObject: Integer; end;\nvar System: THolder;\nvar Obj: TObject;\nPrintLn(Obj is System.TObject);\nPrintLn(Obj as System.TObject);",
			"type THolder = record TObject: Integer; end;\nprocedure Test(System: THolder);\nbegin var Obj: TObject;\nPrintLn(Obj is System.TObject);\nPrintLn(Obj as System.TObject);\nend;\nvar Holder: THolder; Test(Holder);",
		} {
			assertDiagnostics(t, strings.ReplaceAll(source, "System", namespace), "<test>", []string{
				`Syntax Error: Class reference expected [line: 4, column: 13]`,
				`Syntax Error: Class reference expected [line: 5, column: 13]`,
			})
		}
	}

}

func TestCompile_CastImportedNamespaceAndValueShadow(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Shapes.pas"), []byte("unit Shapes; interface type TTarget = class end; implementation end."), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, source string
		want         []string
	}{
		{"namespace", "uses Shapes;\nvar Obj: TObject;\nPrintLn(Obj is Shapes.TTarget);\nPrintLn(Obj as Shapes.TTarget);", nil},
		{"parameter shadows namespace", "uses Shapes;\ntype THolder = record TTarget: Integer; end;\nprocedure Test(Shapes: THolder);\nbegin var Obj: TObject;\nPrintLn(Obj is Shapes.TTarget);\nPrintLn(Obj as Shapes.TTarget);\nend;\nvar Holder: THolder; Test(Holder);", []string{
			`Syntax Error: Class reference expected [line: 5, column: 13]`,
			`Syntax Error: Class reference expected [line: 6, column: 13]`,
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			result := Compile(tt.source, filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
			got := result.DiagnosticStrings()
			if strings.Join(got, "\n") != strings.Join(tt.want, "\n") {
				t.Fatalf("diagnostics = %v; want %v", got, tt.want)
			}
		})
	}
}

func TestCompile_EmptyTypeCalls(t *testing.T) {
	for _, name := range []string{"invalid_cast", "invalid_cast2", "invalid_cast3", "func_ptr2"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("procedural value and nonempty casts", func(t *testing.T) {
		assertDiagnostics(t, `type TProc = procedure;
var callback: TProc;
callback();
PrintLn(Integer(1), String(2));`, "valid.pas", nil)
	})
	t.Run("alias and closing token", func(t *testing.T) {
		assertDiagnostics(t, "type TNumber = Integer;\nTNumber(\n  );\nMissing();", "alias.pas", []string{
			`Syntax Error: Expression expected [line: 3, column: 3]`,
		})
	})
	t.Run("procedural type recovers", func(t *testing.T) {
		assertDiagnostics(t, "type TProc = procedure;\nTProc();\nTProc();", "procedure.pas", []string{
			`Syntax Error: Function expected [line: 2, column: 1]`,
			`Syntax Error: Function expected [line: 3, column: 1]`,
		})
	})
}

func TestCompile_ScalarCastControls(t *testing.T) {
	assertDiagnostics(t, `
var v: Variant;
var s := String(42) + String(3.14) + String(v);
var b := Boolean(1) and Boolean(0.5) and Boolean(v);
var f := Float(1) + Float(v);
var i := Integer(True) + Integer(v);
`, "<test>", nil)
	assertDiagnostics(t, "type TFlag = Boolean;\nvar flag: TFlag;\nvar s := String(flag and True);", "<test>", []string{
		"Syntax Error: Simple type expected [line: 3, column: 17]",
	})
	assertDiagnostics(t, "type TRec = record X: Integer; end;\nvar v: Variant;\nvar r := TRec(v);\nMissing;", "<test>", []string{
		"Syntax Error: Invalid typecast [line: 3, column: 15]",
	})
}

func TestCompile_UnrelatedClassChecks(t *testing.T) {
	const name = "is_always_false"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
}
