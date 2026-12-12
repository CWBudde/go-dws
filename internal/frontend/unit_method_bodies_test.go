package frontend

import "testing"

func TestCompile_UnitInterfaceMethodBodies(t *testing.T) {
	t.Run("inline and qualified record methods", func(t *testing.T) {
		const name = "interface_implementation"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})

	t.Run("class method then valid implementation section", func(t *testing.T) {
		assertDiagnostics(t, `unit Example;
interface
type TSample = class
  procedure Wrong;
  begin end;
  procedure Right;
end;
procedure Later;
implementation
procedure TSample.Right;
begin end;
procedure Later;
begin end;
end.`, "Example.pas", []string{
			`Syntax Error: Unexpected implementation in interface section [line: 5, column: 3]`,
		})
	})

	t.Run("record implementation in implementation section", func(t *testing.T) {
		assertDiagnostics(t, `unit Example;
interface
type TSample = record
  N: Integer;
  procedure Reset;
end;
implementation
procedure TSample.Reset;
begin end;
end.`, "Example.pas", nil)
	})
}
