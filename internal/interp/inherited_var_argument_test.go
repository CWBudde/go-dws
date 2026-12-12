package interp

import "testing"

func TestInheritedVarArgument(t *testing.T) {
	const prefix = `type C = class
 procedure Take(var x: Integer); begin Inc(x); end;
end;
type T = class(C)
 procedure Go; begin
  inherited Take(n);
 end;
end;
T.Create.Go;
PrintLn(n);`
	t.Run("constant", func(t *testing.T) {
		assertCompileError(t, "const n = 3;\n"+prefix, "Argument 0 (x) cannot be passed as Var-parameter [line: 7, column: 18]")
	})
	t.Run("variable", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, "var n := 3;\n"+prefix), "4\n")
	})
	t.Run("forwarded reference", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type C = class
 procedure Take(var x: Integer); virtual; begin Inc(x); end;
end;
type T = class(C)
 procedure Take(var x: Integer); override; begin inherited Take(x); end;
end;
type U = class(T) end;
var n := 3;
U.Create.Take(n);
PrintLn(n);`), "4\n")
	})
	t.Run("overload and index evaluated once", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
var values := [3];
var calls := 0;
function Index: Integer; begin Inc(calls); Result := 0; end;
type C = class
 procedure Take(s: String); overload; begin PrintLn('unexpected'); end;
 procedure Take(var x: Integer); overload; begin Inc(x); end;
end;
type T = class(C)
 procedure Go; begin inherited Take(values[Index()]); end;
end;
T.Create.Go;
PrintLn(values[0]);
PrintLn(calls);`), "4\n1\n")
	})
	t.Run("nearest override", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
var n := 3;
type C = class
 procedure Take(var x: Integer); virtual; begin Inc(x); end;
end;
type T = class(C)
 procedure Take(var x: Integer); override; begin Inc(x, 2); end;
end;
type U = class(T)
 procedure Go; begin inherited Take(n); end;
end;
U.Create.Go;
PrintLn(n);`), "5\n")
	})
	t.Run("class method", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
var n := 3;
type C = class
 class procedure Take(var x: Integer); begin Inc(x); end;
end;
type T = class(C)
 class procedure Go; begin inherited Take(n); end;
end;
T.Go;
PrintLn(n);`), "4\n")
	})
	t.Run("constructor", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type C = class
 constructor Create(var x: Integer); begin Inc(x); end;
end;
type T = class(C)
 constructor Create(var x: Integer); begin inherited Create(x); end;
end;
var n := 3;
T.Create(n);
PrintLn(n);`), "4\n")
	})
}
