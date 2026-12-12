package frontend

import "testing"

func TestCompile_DefaultConstructorDirective(t *testing.T) {
	t.Run("preserve diagnostics before fatal directive", func(t *testing.T) {
		const name = "default_constructor"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	t.Run("subclass may select its own default", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class
  constructor Init; default;
end;
type TInherited = class(TBase) end;
type TChild = partial class(TBase) end;
type TChild = partial class
  constructor Make(n: Integer); default;
end;
constructor TBase.Init; begin end;
constructor TChild.Make(n: Integer); begin PrintLn(n); end;
new TBase;
new TInherited;
new TChild(42);`, "child.pas", nil)
	})
	t.Run("keep the first default and both named constructors", func(t *testing.T) {
		assertDiagnostics(t, `type TExample = class
  constructor First; default;
  constructor Second(n: Integer); default;
end;
constructor TExample.First; begin end;
constructor TExample.Second(n: Integer); begin PrintLn(n); end;
new TExample;
TExample.Second(42);`, "duplicate.pas", []string{
			`Syntax Error: Class "TExample" already has "First" as default constructor [line: 3, column: 35]`,
		})
	})
}
