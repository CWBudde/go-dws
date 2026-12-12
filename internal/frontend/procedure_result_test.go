package frontend

import "testing"

func TestCompile_ProcedureResult(t *testing.T) {
	t.Run("proc_with_result", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "proc_with_result.pas"), "", fixtureExpectation(t, "proc_with_result.txt"))
	})
	t.Run("interface and callable types", func(t *testing.T) {
		assertDiagnostics(t, `type I = interface
  procedure Run()
    : { result } Integer;
end;
type T = procedure: Integer;
var cb: procedure(): String;`, "", []string{
			"Syntax Error: No result type expected [line: 3, column: 5]",
			"Syntax Error: No result type expected [line: 5, column: 19]",
			"Syntax Error: No result type expected [line: 6, column: 20]",
		})
	})
	t.Run("procedures and result-bearing methods", func(t *testing.T) {
		assertDiagnostics(t, `type I = interface
  procedure Run;
  method Count: Integer;
end;
type T = procedure;
var cb: procedure();
function Count: Integer; begin Result := 1 end;
procedure Run; begin PrintLn(Count) end;`, "", nil)
	})
}
