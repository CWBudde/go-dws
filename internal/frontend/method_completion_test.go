package frontend

import "testing"

func TestCompile_MethodCompletion(t *testing.T) {
	for _, name := range []string{"new_class3", "constructor_no_name", "inherited3"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	t.Run("declaration order after recoverable error", func(t *testing.T) {
		assertDiagnostics(t, `type TZ = class
  procedure Zed;
  procedure Alpha;
end;
type TA = class
  constructor Create;
end;
new TA(1);`, "order.pas", []string{
			`Syntax Error: Too many arguments [line: 8, column: 5]`,
			`Syntax Error: Method "Zed" of class "TZ" not implemented [line: 2, column: 13]`,
			`Syntax Error: Method "Alpha" of class "TZ" not implemented [line: 3, column: 13]`,
			`Syntax Error: Method "Create" of class "TA" not implemented [line: 6, column: 15]`,
		})
	})
	t.Run("parser stop", func(t *testing.T) {
		assertDiagnostics(t, "type T = class constructor Create; end;\nnew T(1);\nPrintLn(1,);", "stop.pas", []string{
			`Syntax Error: Too many arguments [line: 2, column: 5]`,
			`Syntax Error: Expression expected [line: 3, column: 11]`,
		})
	})
}

func TestCompile_OverloadCompletion(t *testing.T) {
	t.Run("all missing", func(t *testing.T) {
		const name = "../OverloadsFail/overloads_not_implem"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), "overloads_not_implem.pas", fixtureExpectation(t, name+".txt"))
	})
	const decl = `type T = class
  procedure Run(x: Integer); overload;
  procedure Run(x: String); overload;
  procedure Run(x: Boolean); overload;
end;
`
	const middle = "procedure T.Run(x: String); begin end;\n"
	t.Run("same arity", func(t *testing.T) {
		assertDiagnostics(t, decl+middle, "partial.pas", []string{
			`Syntax Error: Method "Run" of class "T" not implemented [line: 2, column: 13]`,
			`Syntax Error: Method "Run" of class "T" not implemented [line: 4, column: 13]`,
		})
	})
	t.Run("all implemented out of order", func(t *testing.T) {
		assertDiagnostics(t, decl+middle+`procedure T.Run(x: Boolean); begin end;
procedure T.Run(x: Integer); begin end;`, "complete.pas", nil)
	})
	t.Run("constructors", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
  constructor Create(x: Integer); overload;
  constructor Create(x: String); overload;
end;
constructor T.Create(x: Integer); begin end;`, "ctor.pas", []string{
			`Syntax Error: Method "Create" of class "T" not implemented [line: 3, column: 15]`,
		})
	})
	t.Run("abstract sibling", func(t *testing.T) {
		assertDiagnostics(t, `type T = class abstract
  procedure Run(x: Integer); overload; virtual; abstract;
  procedure Run(x: String); overload;
end;`, "abstract.pas", []string{
			`Syntax Error: Method "Run" of class "T" not implemented [line: 3, column: 13]`,
		})
	})
	t.Run("contextual flags", func(t *testing.T) {
		assertDiagnostics(t, "type T = flags(A, B);\nprocedure P(flags: T); begin PrintLn(Ord(flags)); end;", "flags.pas", nil)
	})
}

func TestCompile_MethodCompletionOrder(t *testing.T) {
	const name = "../OverloadsFail/hide_virtual"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), "hide_virtual.pas", fixtureExpectation(t, name+".txt"))
	assertDiagnostics(t, `type I = interface procedure Run; end;
type T = class(I)
  procedure Run;
end;`, "interface.pas", []string{
		`Syntax Error: Method "Run" of class "T" not implemented [line: 3, column: 13]`,
	})
}

func TestCompile_LateMethodOverload(t *testing.T) {
	// ReadMethodDecl reads OVERLOAD before the virtual qualifier. An
	// out-of-order token starts a new member, stopping at its missing name.
	assertDiagnostics(t, `type T = class
  procedure Run; virtual; overload;
  procedure Later;
end;
Unknown();`, "late.pas", []string{
		`Syntax Error: Name expected [line: 2, column: 27]`,
	})
	assertDiagnostics(t, `type T = class
  procedure Run; overload; virtual; begin end;
end;`, "ordered.pas", nil)
}

func TestCompile_MethodOverloadSimple(t *testing.T) {
	const name = "../OverloadsFail/meth_overload_simple"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), "meth_overload_simple.pas", fixtureExpectation(t, name+".txt"))
}

func TestCompile_MissingMethodOverloadDirective(t *testing.T) {
	const name = "../OverloadsFail/overload_missing"
	assertDiagnostics(t, fixtureSource(t, name+".pas"), "overload_missing.pas", fixtureExpectation(t, name+".txt"))
}

func TestCompile_UnmatchedMethodOverload(t *testing.T) {
	const prefix = `type T = class
  procedure Run(x: String); overload;
  procedure Run(x: Integer); overload;
end;
`
	// Recovery uses the last declaration, leaving the other forward intact.
	// An implementation with different arguments must not add a new overload.
	assertDiagnostics(t, prefix+`procedure T.Run(x: Boolean); begin end;
var obj := new T;
obj.Run(True);`, "mismatch.pas", []string{
		`Syntax Error: There is no overloaded version of "Run" declared with these arguments [line: 5, column: 13]`,
		`Syntax Error: There is no overloaded version of "Run" that can be called with these arguments [line: 7, column: 5]`,
		`Syntax Error: Method "Run" of class "T" not implemented [line: 2, column: 13]`,
	})
	assertDiagnostics(t, prefix+`procedure T.Run; begin end;
procedure T.Run(x: String); begin end;`, "arity.pas", []string{
		`Syntax Error: There is no overloaded version of "Run" declared with these arguments [line: 5, column: 13]`,
	})
}

func TestCompile_UnmatchedOverloadRetainsBody(t *testing.T) {
	assertDiagnostics(t, `type T = class
  procedure Run(x: String); overload;
  procedure Run(x: Integer); overload;
end;
procedure T.Run(x: Boolean);
begin
  Missing;
end;`, "body.pas", []string{
		`Syntax Error: There is no overloaded version of "Run" declared with these arguments [line: 5, column: 13]`,
		`Syntax Error: Unknown name "Missing" [line: 7, column: 3]`,
	})
}
