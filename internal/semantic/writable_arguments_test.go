package semantic_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestWritableArgumentCompatibility(t *testing.T) {
	const (
		procedure = "procedure P(var v: Float); begin v := 1.5; end;\n"
		integer   = "var n: Integer := 7;\n"
		observe   = "PrintLn(n); PrintLn(VarType(n) = varInt64);"
		overload  = "procedure P(var v: Float); overload; begin v := 1.5; end;\n"
		routines  = `type TFunc = function(i: Integer): Integer;
type C = class function M(i: Integer): Integer; begin Result := i + 1; end; end;
function G(i: Integer): Integer; begin Result := i + 2; end;
`
		classes = "type Base = class end; type Child = class(Base) end;\n"
		storage = "Argument 0 (v) cannot be passed as Var-parameter"
	)
	for _, tc := range []struct {
		name, source, message string
		line, column          int
	}{
		{"integer to float", procedure + integer + "P(n); " + observe, storage, 3, 3},
		{"alias widening", "type Count = Integer; type RealNum = Float;\nprocedure P(var v: RealNum); begin v := 1.5; end;\nvar n: Count := 7;\nP(n);", storage, 4, 3},
		{"boxing", "procedure P(var v: Variant); begin v := 'x'; end;\n" + integer + "P(n);", storage, 3, 3},
		{"unboxing", procedure + "var n: Variant := 7;\nP(n);", storage, 3, 3},
		{"subclass", "type Base = class end; type Child = class(Base) end;\nprocedure P(var v: Base); begin v := new Base; end;\nvar n: Child;\nP(n);", `Syntax Error: Argument 0 expects type "Base" instead of "Child"`, 4, 3},
		{"array element", procedure + "var a: array of Integer := [7];\nP(a[0]);", storage, 3, 3},
		{"array conversion", "procedure P(var v: array of Float); begin v[0] := 1.5; end;\nvar a: array of Integer := [7];\nP(a);", storage, 3, 3},
		{"method", "type C = class " + procedure + "end; var obj := new C;\n" + integer + "obj.P(n);", storage, 4, 7},
		{"delegate", procedure + "type Callback = procedure(var slot: Float); var cb: Callback := @P;\n" + integer + "cb(n);", "Argument 0 (slot) cannot be passed as Var-parameter", 4, 4},
		{"overloaded", overload + "procedure P(v: String); overload; begin PrintLn(v); end;\n" + integer + "P(n);", `There is no overloaded version of "P" that can be called with these arguments`, 4, 1},
		{"method pointer variable", routines + "procedure P(s: String); overload; begin end;\nprocedure P(var f: TFunc); overload; begin end;\nvar o := new C; var m := @o.M;\nP(m);", `There is no overloaded version of "P" that can be called with these arguments`, 7, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			assertRejectedVarCall(t, tc.source, tc.message, tc.line, tc.column)
		})
	}

	for _, tc := range []struct{ name, source, want string }{
		{"value widening", "procedure P(v: Float); begin PrintLn(v + 0.5); end;\n" + integer + "P(n); " + observe, "7.5\n7\nTrue\n"},
		{"overload skips invalid var", overload + "procedure P(v: Variant); overload; begin PrintLn('value'); end;\n" + integer + "P(n); " + observe, "value\n7\nTrue\n"},
		{"overload uses declared slot type", `type Base = class end;
type Child = class(Base) end;
procedure P(var v: Base); overload; begin PrintLn('base'); v := new Base; end;
procedure P(var v: Child); overload; begin PrintLn('child'); v := nil; end;
var n: Base := new Child;
P(n); PrintLn(n <> nil);
var c: Child;
P(c); PrintLn(c = nil);`, "base\nTrue\nchild\nTrue\n"},
		{"routine address fills a var overload", routines + `procedure P(s: String); overload; begin PrintLn('string'); end;
procedure P(var f: TFunc); overload; begin PrintLn(f(1)); end;
var o := new C; P(@G); P(@o.M); P((@o.M));`, "3\n2\n2\n"},
		{"routine address ranks before boxing", routines + `procedure P(v: Variant); overload; begin PrintLn('variant'); end;
procedure P(var f: TFunc); overload; begin PrintLn(f(1)); end;
var o := new C; P(@o.M);`, "2\n"},
		{"method pointer variable keeps its own type", routines + `procedure P(v: Variant); overload; begin PrintLn('variant'); end;
procedure P(var f: TFunc); overload; begin PrintLn('var'); end;
var o := new C; var m := @o.M; P(m);`, "variant\n"},
		{"routine address in member overloads", routines + `type D = class(C)
  constructor Create(s: String); overload; begin PrintLn('string'); end;
  constructor Create(var f: TFunc); overload; begin PrintLn(f(10)); end;
  procedure P(s: String); overload; begin PrintLn('string'); end;
  procedure P(var f: TFunc); overload; begin PrintLn(f(20)); end;
  class procedure S(s: String); overload; begin PrintLn('string'); end;
  class procedure S(var f: TFunc); overload; begin PrintLn(f(30)); end;
  procedure Run; begin P(@M); S(@M); end;
end;
type H = helper for Integer
  procedure P(s: String); overload; begin PrintLn('string'); end;
  procedure P(var f: TFunc); overload; begin PrintLn(f(40)); end;
end;
type R = record
  x: Integer;
  procedure P(s: String); overload; begin PrintLn('string'); end;
  procedure P(var f: TFunc); overload; begin PrintLn(f(50)); end;
end;
var o := new C;
var d := new D(@o.M); d := D.Create(@o.M);
d.P(@o.M); D.S(@o.M); d.Run;
var n := 1; n.P(@o.M);
var r1: R; r1.P(@o.M);`, "11\n11\n21\n31\n21\n31\n41\n51\n"},
		{"declared slot type breaks a tie", classes + `procedure P(var x: Base); overload; begin PrintLn('var base'); x := nil; end;
procedure P(x: Child); overload; begin PrintLn('child'); end;
var n: Base := new Child; P(n); PrintLn(n = nil);`, "var base\nTrue\n"},
		{"alias storage", "type RealNum = Float;\n" + procedure + "var n: RealNum := 7.0; P(n); PrintLn(n);", "1.5\n"},
		{"variant storage", "procedure P(var v: Variant); begin v := 'x'; end; var n: Variant := 7; P(n); PrintLn(n);", "x\n"},
		{"delegate element", procedure + "var cb := @P; var a: array of Float := [7.0]; cb(a[0]); PrintLn(a[0]);", "1.5\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithOutput(&bytes.Buffer{}))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.source)
			if err != nil || result.Output != tc.want {
				t.Fatalf("got %v, error %v, want output %q", result, err, tc.want)
			}
		})
	}
}

// Checked calls use the declared argument type. The unchecked evaluator has
// only the argument values and must retain its dynamic fallback.
func TestOverloadSelection_WithVarCandidates(t *testing.T) {
	const classes = "type TBase = class end; type TChild = class(TBase) end;\n"
	for _, tc := range []struct{ name, source, checkedOnly, checked string }{
		{"unrelated var overload", classes + `procedure P(var x: Integer); overload; begin PrintLn('int'); end;
procedure P(x: TBase); overload; begin PrintLn('base'); end;
procedure P(x: TChild); overload; begin PrintLn('child'); end;
var n: TBase := new TChild; P(n);`, `n := new TBase; P(n);
n := nil; P(n);`, "base\nbase\nbase\n"},
		{"var overload excluded by another argument", classes + `procedure P(var x: TBase; s: String); overload; begin PrintLn('var base'); end;
procedure P(x: TBase; i: Integer); overload; begin PrintLn('base'); end;
procedure P(x: TChild; i: Integer); overload; begin PrintLn('child'); end;
var n: TBase := new TChild; P(n, 1);`, `P(n, 'a');`, "base\nvar base\n"},
		{"method with unrelated var overload", classes + `type C = class
  procedure P(var x: Integer); overload; begin PrintLn('int'); end;
  procedure P(x: TBase); overload; begin PrintLn('base'); end;
  procedure P(x: TChild); overload; begin PrintLn('child'); end;
end;
var o := new C; var n: TBase := new TChild; o.P(n);`, "", "base\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, mode := range []struct {
				source, want string
				checked      bool
			}{{tc.source, "child\n", false}, {tc.source + tc.checkedOnly, tc.checked, true}} {
				engine, err := dwscript.New(dwscript.WithTypeCheck(mode.checked), dwscript.WithOutput(&bytes.Buffer{}))
				if err != nil {
					t.Fatal(err)
				}
				result, err := engine.Eval(mode.source)
				if err != nil || result.Output != mode.want {
					t.Errorf("typecheck=%t: got %v, error %v, want output %q", mode.checked, result, err, mode.want)
				}
			}
		})
	}
}

func assertRejectedVarCall(t *testing.T, source, message string, line, column int) {
	t.Helper()
	var output bytes.Buffer
	engine, err := dwscript.New(dwscript.WithOutput(&output))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(source)
	var compileErr *dwscript.CompileError
	if result != nil || output.Len() != 0 || !errors.As(err, &compileErr) || compileErr.Stage != "type checking" {
		t.Fatalf("want rejection before execution, got result %v, output %q, error %v", result, output.String(), err)
	}
	var count int
	for _, diagnostic := range compileErr.Errors {
		if diagnostic.IsError() {
			count++
			if diagnostic.Message != message || diagnostic.Line != line || diagnostic.Column != column {
				t.Errorf("got %v, want %q at %d:%d", diagnostic, message, line, column)
			}
		}
	}
	if count != 1 {
		t.Fatalf("want one error, got %v", err)
	}
}
