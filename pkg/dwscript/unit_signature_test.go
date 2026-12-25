package dwscript

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newUnitSignatureEngine(t *testing.T, header, body string, output *bytes.Buffer) *Engine {
	t.Helper()
	dir := t.TempDir()
	source := "unit Probe;\ninterface\n" + header + "\nimplementation\n" + body + "\nend."
	if err := os.WriteFile(filepath.Join(dir, "Probe.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(WithUnitSearchPaths(dir), WithOutput(output))
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func TestEngine_UnitSignatureMismatch(t *testing.T) {
	const (
		value    = "procedure P(x: Integer);"
		byRef    = "procedure P(var x: Integer);"
		readOnly = "procedure P(const x: Integer);"
		lazy     = "procedure P(lazy x: Integer);"
		call     = "var n := 1; P(n);"
		write    = " begin x := 2; end;"
		empty    = " begin end;"
		mode     = "parameter 1 mode mismatch"
	)
	for _, tc := range []struct{ name, header, body, caller, want string }{
		{"constant mutation", value, byRef + write, "const n=1; P(n); PrintLn(n);", mode},
		{"value to var", value, byRef + write, call, mode},
		{"var to value", byRef, value + empty, call, mode},
		{"value to const", value, readOnly + empty, call, mode},
		{"const to value", readOnly, value + empty, call, mode},
		{"value to lazy", value, lazy + empty, call, mode},
		{"lazy to value", lazy, value + empty, call, mode},
		{"second mode", "procedure P(a: Integer; const b: Integer);", "procedure P(a: Integer; lazy b: Integer);" + empty, "P(1,2);", "parameter 2 mode mismatch"},
		{"order", "procedure P(a: Integer; b: String);", "procedure P(b: String; a: Integer);" + empty, "P(1,'x');", "parameter 1 type mismatch"},
		{"result", "function P: Integer;", "function P: Float;" + empty, "PrintLn(P());", "return type mismatch"},
		{"missing result", "function P: Integer;", "procedure P;" + empty, "PrintLn(P());", "return type mismatch"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := newUnitSignatureEngine(t, tc.header, tc.body, &bytes.Buffer{})
			program, err := engine.Compile("uses Probe; " + tc.caller)
			var compileErr *CompileError
			if program != nil || !errors.As(err, &compileErr) {
				t.Fatalf("expected compilation to reject the unit before execution, got program=%v error=%v", program != nil, err)
			}
			for _, diagnostic := range compileErr.Errors {
				if diagnostic.Severity == SeverityError && diagnostic.Line == 5 && diagnostic.Column > 0 && strings.Contains(diagnostic.Message, tc.want) {
					return
				}
			}
			t.Fatalf("want %q at implementation, got %+v", tc.want, compileErr.Errors)
		})
	}
}

func TestEngine_UnitSignatureOverloads(t *testing.T) {
	const header = `type TNumber = Integer;
function Pick(var x: TNumber): Integer; overload;
function Pick(const x: String): String; overload;
function Pick(lazy x: Boolean): Boolean; overload;`
	const body = `function Pick(lazy x: Boolean): Boolean; begin Result := not x; end;
function Pick(const x: String): String; begin Result := x + '!'; end;
function Pick(var x: Integer): TNumber; begin x += 1; Result := x; end;`
	var output bytes.Buffer
	engine := newUnitSignatureEngine(t, header, body, &output)
	program, err := engine.Compile("uses Probe; var n := 4; PrintLn(Pick(n)); PrintLn(n); PrintLn(Pick('ok')); PrintLn(Pick(false));")
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Run(program)
	if err != nil || !result.Success || output.String() != "5\n5\nok!\nTrue\n" {
		t.Fatalf("result=%+v error=%v output=%q", result, err, output.String())
	}
}

func TestUnitImplementationOnce(t *testing.T) {
	const (
		plain            = "procedure P;"
		number           = "procedure P(x: Integer); overload;"
		text             = "procedure P(x: String); overload;"
		headers          = number + "\n" + text
		empty            = " begin end;"
		forward          = plain + " forward;"
		numberBody       = number + empty
		textBody         = text + empty
		duplicateForward = "There is already a forward declaration of this function"
		lateForward      = "forward declaration for 'P' must come before implementation"
		duplicate        = `Name "P" already exists`
		overloaded       = `There is already a method with name "P"`
		missing          = `The function "P" was forward declared but not implemented`
	)
	type diagnostic struct {
		message      string
		line, column int
	}
	for _, tc := range []struct {
		name, header, body string
		want               []diagnostic
	}{
		{"duplicate", plain, plain + empty + "\n" + plain + empty, []diagnostic{{duplicate, 6, 11}}},
		{"duplicate with body error", plain, plain + empty + "\nprocedure P; begin PrintLn(Missing); end;",
			[]diagnostic{{duplicate, 6, 11}, {`Unknown name "Missing"`, 6, 28}}},
		{"forward only", plain, forward, []diagnostic{{duplicateForward, 5, 14}}},
		{"forward before body", plain, forward + "\n" + plain + empty, []diagnostic{{duplicateForward, 5, 14}}},
		{"forward after body", plain, plain + empty + "\n" + forward, []diagnostic{{lateForward, 6, 1}}},
		{"forward of second overload", headers, numberBody + "\n" + text + " forward;", []diagnostic{{duplicateForward, 7, 35}}},
		{"forward omits overload in set", headers, numberBody + "\nprocedure P(x: String); forward;",
			[]diagnostic{{`Overloaded procedure "P" must be marked with the "overload" directive`, 7, 1}, {missing, 4, 11}}},
		{"forward omits overload on lone header", text, "procedure P(x: String); forward;", []diagnostic{{duplicateForward, 5, 25}}},
		{"missing body", plain, "", []diagnostic{{missing, 3, 11}}},
		{"case insensitive", plain, plain + empty + "\nprocedure p;" + empty, []diagnostic{{`Name "p" already exists`, 6, 11}}},
		{"exported body", plain, plain + " export;" + empty, []diagnostic{{"BEGIN expected", 5, 14}}},
		{"exported duplicate", plain, plain + empty + "\n" + plain + " export;" + empty, []diagnostic{{duplicate, 6, 11}}},
		{"exported duplicate overload", number, numberBody + "\n" + number + " export;" + empty, []diagnostic{{overloaded, 6, 44}}},
		{"duplicate second overload", headers, numberBody + "\n" + textBody + "\n" + textBody, []diagnostic{{overloaded, 8, 35}}},
		{"duplicate and missing sibling", headers, textBody + "\n" + textBody, []diagnostic{{overloaded, 7, 35}, {missing, 3, 11}}},
		{"missing second overload", headers, numberBody, []diagnostic{{missing, 4, 11}}},
		{"reversed overloads", headers, textBody + "\n" + numberBody, nil},
		{"private routine", plain, "procedure Helper; begin end;\nprocedure P; begin Helper; end;", nil},
		{"private forward", plain, "procedure Helper; forward;\nprocedure P; begin Helper; end;\nprocedure Helper; begin end;", nil},
		{"private overload", number, numberBody + "\n" + textBody, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := newUnitSignatureEngine(t, tc.header, tc.body, &bytes.Buffer{})
			program, err := engine.Compile("uses Probe;")
			if tc.want == nil {
				if err != nil || program == nil {
					t.Fatalf("expected valid unit, got program=%v error=%v", program != nil, err)
				}
				return
			}
			var compileErr *CompileError
			if program != nil || !errors.As(err, &compileErr) {
				t.Fatalf("expected unit diagnostics %v, got program=%v error=%v", tc.want, program != nil, err)
			}
			if len(compileErr.Errors) != len(tc.want) {
				t.Fatalf("got %v, want %v", compileErr.Errors, tc.want)
			}
			for i, want := range tc.want {
				got := compileErr.Errors[i]
				if got.Severity != SeverityError || got.Message != want.message || got.Line != want.line || got.Column != want.column {
					t.Errorf("got %v, want %q at %d:%d", got, want.message, want.line, want.column)
				}
			}
		})
	}
}
