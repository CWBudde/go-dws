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
