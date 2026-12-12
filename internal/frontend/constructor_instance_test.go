package frontend

import "testing"

func TestCompile_ConstructorOnInstance(t *testing.T) {
	t.Run("implicit and explicit receivers", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "constructor_on_instance.pas"), "", fixtureExpectation(t, "constructor_on_instance.txt"))
	})
	t.Run("calls with parentheses", func(t *testing.T) {
		assertDiagnostics(t, `type TDemo = class
  constructor Init(n : Integer); begin end;
  procedure Reset;
  begin
    Init(1);
    Self.Init(2);
  end;
end;
var o := TDemo.Init(3);
o.Init(4);`, "", []string{
			"Warning: Constructor invoked on instance outside of constructor [line: 5, column: 5]",
			"Warning: Constructor invoked on instance outside of constructor [line: 6, column: 10]",
			"Warning: Constructor invoked on instance outside of constructor [line: 10, column: 3]",
		})
	})
	t.Run("metaclass and constructor chaining", func(t *testing.T) {
		assertDiagnostics(t, `type TDemo = class
  constructor Init;
  begin
    Self.Create;
    Create();
  end;
end;
var cls : class of TDemo := TDemo;
var a := TDemo.Init;
var b := cls.Init();
var c := new TDemo;`, "", nil)
	})
}
