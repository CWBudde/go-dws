package frontend

import "testing"

func TestCompile_MethodCompletion(t *testing.T) {
	for _, name := range []string{"new_class3", "constructor_no_name", "inherited3"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	// TSymbolTable.Initialize visits TA before TZ. CheckMethodsImplemented
	// sorts missing methods by declaration position within each type.
	t.Run("table then declaration order after recoverable error", func(t *testing.T) {
		assertDiagnostics(t, `type TZ = class
  procedure Zed;
  procedure Alpha;
end;
type TA = class
  constructor Create;
end;
new TA(1);`, "order.pas", []string{
			`Syntax Error: Too many arguments [line: 8, column: 5]`,
			`Syntax Error: Method "Create" of class "TA" not implemented [line: 6, column: 15]`,
			`Syntax Error: Method "Zed" of class "TZ" not implemented [line: 2, column: 13]`,
			`Syntax Error: Method "Alpha" of class "TZ" not implemented [line: 3, column: 13]`,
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

func TestCompile_InlineFieldVisibility(t *testing.T) {
	t.Run("method_implem", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "method_implem.pas"), "", fixtureExpectation(t, "method_implem.txt"))
	})
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"local class", `procedure Test; begin
type T = class
  Early: Integer;
  procedure Run; begin
    PrintLn(Early);
    PrintLn(Late);
  end;
  Late: Integer;
end;
end;
Test;`, []string{
			`Syntax Error: Unknown name "Late" [line: 6, column: 13]`,
		}},
		{"bare assignment", "type T = class\nprocedure Run; begin Late := 1; end;\nLate: Integer; end;", []string{
			`Syntax Error: Unknown name "Late" [line: 2, column: 22]`,
		}},
		{"explicit self", "type T = class\nprocedure Run; begin PrintLn(Self.Late); end;\nLate: Integer; end;", []string{
			`Syntax Error: There is no accessible member with name "Late" for type T [line: 2, column: 35]`,
		}},
		{"same line", "type T = class procedure Run; begin PrintLn(Late); end; Late: Integer; end;", []string{
			`Syntax Error: Unknown name "Late" [line: 1, column: 45]`,
		}},
		{"earlier inherited and out of line", `type TBase = class Value: Integer; end;
type T = class(TBase)
  procedure Run;
  Extra: Integer;
  procedure Show; begin PrintLn(Value + Extra); end;
end;
procedure T.Run; begin Self.Extra := Value; end;`, nil},
		{"parameter shadows later field", "type T = class procedure Run(Late: String); begin PrintLn(Late); end; Late: Integer; end;", nil},
		{"restore field after inline body", `type T = class
  procedure Run; begin PrintLn('ok'); end;
  Late: Integer;
  procedure Show; begin PrintLn(Self.Late); end;
end;
var obj: T;
obj.Late := 1;`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertDiagnostics(t, tc.source, "", tc.want)
		})
	}
}

func TestCompile_AbstractMethodBodies(t *testing.T) {
	t.Run("method_implem8", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "method_implem8.pas"), "", fixtureExpectation(t, "method_implem8.txt"))
	})
	t.Run("empty", func(t *testing.T) {
		assertDiagnostics(t, "type T = class\n  procedure Run; virtual; abstract; empty;\nend;", "", []string{
			`Syntax Error: "T.Run" is declared "abstract", no implementation allowed [line: 2, column: 13]`,
		})
	})
	t.Run("body still checked", func(t *testing.T) {
		assertDiagnostics(t, "type T = class procedure Run; virtual; abstract; end;\nprocedure T.Run; begin Missing; end;", "", []string{
			`Syntax Error: "T.Run" is declared "abstract", no implementation allowed [line: 2, column: 13]`,
			`Syntax Error: Unknown name "Missing" [line: 2, column: 24]`,
		})
	})
	t.Run("concrete overload and override", func(t *testing.T) {
		assertDiagnostics(t, `type T = class
  procedure Run; overload; virtual; abstract;
  procedure Run(x: Integer); overload;
end;
procedure T.Run(x: Integer); begin PrintLn(x); end;
type TDerived = class(T)
  procedure Run; overload; override; begin end;
end;`, "", nil)
	})
}

func TestCompile_MethodImplementationHeader(t *testing.T) {
	for _, name := range []string{"method_implem4", "method_implem5", "nested_method", "declaration_mismatch3"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("omitted signature", func(t *testing.T) {
		assertDiagnostics(t, "type T = class function Read: Integer; end;\nfunction T.Read; begin Result := 1; end;", "", nil)
	})
	t.Run("wrong class qualifier", func(t *testing.T) {
		assertDiagnostics(t, "type T = class procedure Run; end;\nclass procedure T.Run; begin end;", "", []string{
			`Syntax Error: Declaration shouldn't start with "class" [line: 2, column: 19]`,
		})
	})
	t.Run("wrong keyword", func(t *testing.T) {
		assertDiagnostics(t, "type T = class procedure Run; end;\nmethod T.Run; begin end;", "", []string{
			`Syntax Error: Declaration should be "procedure" [line: 2, column: 13]`,
		})
	})
	t.Run("explicit list with no result preserves result scope", func(t *testing.T) {
		assertDiagnostics(t, "type T = class function Read: String; end;\nfunction T.Read(); begin Result := 'ok'; end;", "", []string{
			`Syntax Error: Function type expected [line: 2, column: 18]`,
			`Syntax Error: Result type should be "String" [line: 2, column: 18]`,
		})
	})
}

func TestCompile_RecordMethodCompletion(t *testing.T) {
	assertDiagnostics(t, fixtureSource(t, "record_missing_imple.pas"), "", fixtureExpectation(t, "record_missing_imple.txt"))
	const declarations = `type R = record
  procedure Run(i: Integer); overload;
  procedure Run(s: String); overload;
  class procedure Done;
end;
type T = class
  procedure Finish;
end;
`
	const bodies = `class procedure R.Done; begin end;
procedure R.run(s: String); begin end;
`
	assertDiagnostics(t, declarations+bodies, "", []string{
		`Syntax Error: Method "Run" of class "R" not implemented [line: 2, column: 13]`,
		`Syntax Error: Method "Finish" of class "T" not implemented [line: 7, column: 13]`,
	})
	assertDiagnostics(t, declarations+bodies+`procedure T.Finish; begin end;
procedure R.Run(i: Integer); begin end;`, "", nil)
	assertDiagnostics(t, declarations+"PrintLn(1,);", "", []string{
		`Syntax Error: Expression expected [line: 9, column: 11]`,
	})
}
