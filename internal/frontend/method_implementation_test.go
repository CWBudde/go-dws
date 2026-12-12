package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_MethodImplementationDiagnostics(t *testing.T) {
	for _, name := range []string{"method_implem2", "method_implem7", "class_missing_decl"} {
		t.Run(name, func(t *testing.T) {
			source := fixtureSource(t, name+".pas")
			assertDiagnostics(t, source, name+".pas", fixtureExpectation(t, name+".txt"))
			got := Compile(source, name+".pas", semantic.HintsLevelPedantic)
			if got.Diagnostics[0].Stop != (name == "method_implem7") {
				t.Fatalf("unexpected stop status for %s", name)
			}
		})
	}
	t.Run("undeclared method retains body", func(t *testing.T) {
		assertDiagnostics(t, `type TDemo = class end;
procedure TDemo.Unknown;
begin
  Missing;
end;`, "undeclared.pas", []string{
			`Syntax Error: "Unknown" is not a method of class "TDemo" [line: 2, column: 17]`,
			`Syntax Error: Unknown name "Missing" [line: 4, column: 3]`,
		})
	})
	t.Run("inherited member is not declared locally", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class procedure Run; virtual; abstract; end;
type TDerived = class(TBase) end;
procedure TDerived.Run;
begin
end;`, "inherited.pas", []string{
			`Syntax Error: "Run" is not a method of class "TDerived" [line: 3, column: 20]`,
		})
	})
	t.Run("ordinary local routine remains valid", func(t *testing.T) {
		assertDiagnostics(t, `type TDemo = class procedure Run; end;
procedure TDemo.Run;
begin
  procedure Local;
  begin
  end;
  Local;
end;`, "nested.pas", nil)
	})
}
