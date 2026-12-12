package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_ClassOperatorDiagnostics(t *testing.T) {
	for _, name := range []string{"class_operator1", "class_operator2", "class_operator3", "class_operator4", "class_operator5", "in_operator3"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("bad binding arity stops before later statements", func(t *testing.T) {
		source := fixtureSource(t, "class_operator1.pas") + "\nMissing;"
		result := Compile(source, "arity.pas", semantic.HintsLevelPedantic)
		if len(result.Diagnostics) != 1 || !result.Diagnostics[0].Stop {
			t.Fatalf("expected one compiler stop, got %v", result.DiagnosticStrings())
		}
	})

	t.Run("object and class reference comparison", func(t *testing.T) {
		const declarations = "type T = class end; type TC = class of T; var c: TC; var o: T;\n"
		assertDiagnostics(t, declarations+"if o = c then PrintLn(1);", "comparison.pas", []string{
			"Syntax Error: Object expected [line: 2, column: 6]",
		})
		assertDiagnostics(t, declarations+"if c = nil then PrintLn(1); if o <> nil then PrintLn(1); if c = T then PrintLn(1);", "comparison.pas", nil)
	})
}
