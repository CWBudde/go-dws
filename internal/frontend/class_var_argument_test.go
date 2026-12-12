package frontend

import "testing"

func TestCompile_ClassVarArguments(t *testing.T) {
	t.Run("ancestor and descendant storage", func(t *testing.T) {
		const name = "var_object"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
	})
	const classes = `type TBase = class end;
type TChild = class(TBase) end;
`
	t.Run("value and const can widen while var accepts an alias", func(t *testing.T) {
		assertDiagnostics(t, classes+`type TAlias = TBase;
procedure Pass(a: TBase; const b: TBase; var c: TBase);
begin
  c := b;
end;
var child: TChild;
var base: TAlias;
Pass(child, child, base);`, "value.pas", nil)
	})
	t.Run("var type and storage checked separately", func(t *testing.T) {
		assertDiagnostics(t, classes+`procedure Reset(var obj: TBase);
begin
  obj := nil;
end;
Reset(TChild.Create);`, "temp.pas", []string{
			`Syntax Error: Argument 0 expects type "TBase" instead of "TChild" [line: 7, column: 7]`,
			`Syntax Error: Argument 0 (obj) cannot be passed as Var-parameter [line: 7, column: 7]`,
		})
	})
	t.Run("member call", func(t *testing.T) {
		assertDiagnostics(t, classes+`type THost = class
  procedure Reset(var obj: TBase);
  begin
    obj := nil;
  end;
end;
var host: THost;
var child: TChild;
host.Reset(child);`, "member.pas", []string{
			`Syntax Error: Argument 0 expects type "TBase" instead of "TChild" [line: 11, column: 12]`,
		})
	})
	t.Run("procedure pointer", func(t *testing.T) {
		assertDiagnostics(t, classes+`type TReset = procedure(var obj: TBase);
var reset: TReset;
var child: TChild;
reset(child);`, "pointer.pas", []string{
			`Syntax Error: Argument 0 expects type "TBase" instead of "TChild" [line: 6, column: 7]`,
		})
	})
}
