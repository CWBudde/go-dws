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

func TestCompile_ClassVarStorage(t *testing.T) {
	const decl = `const n = 3;
type C = class
 constructor Create(var VaLuE: Integer); begin Inc(VaLuE); end;
 procedure Take(var VaLuE: Integer); begin Inc(VaLuE); end;
end;
var obj: C;
`
	for _, tc := range []struct {
		name, source, pos string
	}{
		{"method", "obj.Take(n);", "7, column: 10"},
		{"constructor", "C.Create(n);", "7, column: 10"},
		{"new", "var obj2 := new C(n);", "7, column: 19"},
		{"const parameter", "procedure Run(const x: Integer); begin\nobj.Take(x); end;", "8, column: 10"},
		{"literal suppresses arity", "obj.Take(4, 5);", "7, column: 10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertDiagnostics(t, decl+tc.source, "", []string{
				"Syntax Error: Argument 0 (VaLuE) cannot be passed as Var-parameter [line: " + tc.pos + "]",
			})
		})
	}
	t.Run("implicit receiver checks storage once", func(t *testing.T) {
		assertDiagnostics(t, `type C = class
 procedure Take(var x: Integer); begin Inc(x); end;
 procedure Run; begin Take(2); end;
end;`, "", []string{"Syntax Error: Argument 0 (x) cannot be passed as Var-parameter [line: 3, column: 28]"})
	})
	t.Run("wrong type before storage", func(t *testing.T) {
		assertDiagnostics(t, decl+"obj.Take(True);", "", []string{`Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 7, column: 10]`})
	})
}
