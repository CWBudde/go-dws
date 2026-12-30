package bytecode_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/bytecode"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/testutil/backendcheck"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Keep the original source controls on both VM paths. Fixed expectations
// prevent shared frontend or runtime changes from moving the reference too.
func checkVMParity(t *testing.T, cases []equivalence.Case) {
	t.Helper()
	t.Run("evaluator", func(t *testing.T) {
		engine, err := dwscript.New(dwscript.WithOutput(nil))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range cases {
			t.Run(tc.Name, func(t *testing.T) {
				got, err := engine.Eval(tc.Source)
				if want := tc.Failure; want != nil {
					var report *dwscript.CompileError
					if got != nil || !errors.As(err, &report) || report.Stage != want.Phase || len(report.Errors) == 0 {
						t.Fatalf("got %+v, %v, want %+v", got, err, want)
					}
					d := report.Errors[0]
					if d.Message != want.Message || d.Line != want.Line || d.Column != want.Column {
						t.Errorf("got %+v, want %+v", d, want)
					}
					return
				}
				if err != nil || !got.Success || got.Output != tc.Output {
					t.Errorf("got %+v, %v, want %q", got, err, tc.Output)
				}
			})
		}
	})
	t.Run("memory", func(t *testing.T) { backendcheck.CheckCases(t, bytecode.Target(), cases) })
	t.Run("reload", func(t *testing.T) { backendcheck.CheckCases(t, bytecode.ReloadTarget(), cases) })
}

func TestBytecodeDisassemblerOutput(t *testing.T) {
	result := frontend.CompileWithOptions("var x: Integer := 42; PrintLn(IntToStr(x));", frontend.Options{})
	module, err := lower.Lower(result)
	if err != nil {
		t.Fatal(err)
	}
	program, err := bytecode.Compile(module)
	if err != nil {
		t.Fatal(err)
	}
	var listing strings.Builder
	if err := program.Disassemble(&listing); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"const 42", "global g0", "store r", "load r", "\"inttostr\"", "\"println\"", "return"} {
		if !strings.Contains(listing.String(), part) {
			t.Errorf("missing %q in %s", part, listing.String())
		}
	}
}

func TestVMParityBasic(t *testing.T) {
	checkVMParity(t, []equivalence.Case{
		{Name: "PrintLn basic", Source: `PrintLn('Hello, World!');`, Output: "Hello, World!\n"},
		{Name: "Multiple PrintLn", Source: `PrintLn('Line 1'); PrintLn('Line 2'); PrintLn('Line 3');`, Output: "Line 1\nLine 2\nLine 3\n"},
		{Name: "Integer variables", Source: `var x: Integer := 42;
PrintLn(IntToStr(x));`, Output: "42\n"},
		{Name: "String variables", Source: `var s: String := 'test';
PrintLn(s);`, Output: "test\n"},
		{Name: "Arithmetic", Source: `var a: Integer := 10;
var b: Integer := 20;
var c: Integer := a + b;
PrintLn(IntToStr(c));`, Output: "30\n"},
		{Name: "If statement", Source: `var x: Integer := 10;
if x > 5 then
	PrintLn('Greater')
else
	PrintLn('Less or equal');`, Output: "Greater\n"},
		{Name: "While loop", Source: `var i: Integer := 0;
while i < 3 do begin
	PrintLn(IntToStr(i));
	i := i + 1;
end;`, Output: "0\n1\n2\n"},
		{Name: "String functions", Source: `var s: String := 'Hello';
PrintLn(IntToStr(Length(s)));
PrintLn(Copy(s, 2, 3));`, Output: "5\nell\n"},
		{Name: "Ord", Source: `PrintLn(IntToStr(Ord('A')));`, Output: "65\n"},
		{Name: "Compiler directives", Source: `{$define ACTIVE}
{$ifdef ACTIVE}
	PrintLn('enabled');
{$else}
	PrintLn('disabled');
{$endif}`, Output: "enabled\n"},
		{Name: "Type conversion", Source: `var x: Integer := 42;
PrintLn(IntToStr(x));
var y: Integer := StrToInt('100');
PrintLn(IntToStr(y));`, Output: "42\n100\n"},
		{Name: "Integer bitwise AND", Source: `var a: Integer := 5 and 3;
PrintLn(IntToStr(a));
var b: Integer := 12 and 10;
PrintLn(IntToStr(b));`, Output: "1\n8\n"},
		{Name: "Integer bitwise OR", Source: `var a: Integer := 5 or 3;
PrintLn(IntToStr(a));
var b: Integer := 12 or 10;
PrintLn(IntToStr(b));`, Output: "7\n14\n"},
		{Name: "Integer bitwise complex", Source: `var result: Integer := (5 and 3) or 2;
PrintLn(IntToStr(result));`, Output: "3\n"},
		{Name: "Boolean short-circuit AND", Source: `var flag: Boolean := False;
flag := False and (1 div 0 = 1);
if flag then
	PrintLn('ERROR')
else
	PrintLn('OK');`, Output: "OK\n"},
		{Name: "Boolean short-circuit OR", Source: `var flag: Boolean := True;
flag := True or (1 div 0 = 1);
if flag then
	PrintLn('OK')
else
	PrintLn('ERROR');`, Output: "OK\n"},
		{Name: "Boolean AND with comparisons", Source: `var flag: Boolean := (2 > 1) and (3 < 4);
if flag then
	PrintLn('true')
else
	PrintLn('false');`, Output: "true\n"},
		{Name: "Boolean OR with comparisons", Source: `var flag: Boolean := (2 > 1) or (3 > 4);
if flag then
	PrintLn('true')
else
	PrintLn('false');`, Output: "true\n"},
		{Name: "For loop", Source: `var i:Integer; for i:=1 to 3 do PrintLn(IntToStr(i));`, Output: "1\n2\n3\n"},
		{Name: "Function call", Source: `function Add(a,b: Integer): Integer; begin Result:=a+b; end; PrintLn(IntToStr(Add(5,7)));`, Output: "12\n"},
	})
}

// The two integer targets only passed in the parser-only compiler. The
// checked frontend requires an object or boolean comparison here.
func TestVMParityIsExpressions(t *testing.T) {
	checkVMParity(t, []equivalence.Case{
		{Name: "is True basic", Source: `var x: Boolean := True;
if x is True then
	PrintLn('True')
else
	PrintLn('False');`, Output: "True\n"},
		{Name: "is False basic", Source: `var x: Boolean := False;
if x is False then
	PrintLn('False')
else
	PrintLn('Not false');`, Output: "False\n"},
		{Name: "is with integer to boolean conversion", Source: `
				var x: Integer := 1;
				if x is True then
					PrintLn('Truthy')
				else
					PrintLn('Falsey');
			`, Failure: &equivalence.Diagnostic{Phase: equivalence.TypeChecking, Message: "Object expected", Line: 3, Column: 10}},
		{Name: "is with zero to boolean conversion", Source: `
				var x: Integer := 0;
				if x is False then
					PrintLn('Zero is falsey')
				else
					PrintLn('Zero is truthy');
			`, Failure: &equivalence.Diagnostic{Phase: equivalence.TypeChecking, Message: "Object expected", Line: 3, Column: 10}},
		{Name: "is True with precedence", Source: `var a: Boolean := True;
var b: Boolean := True;
if a is True and b is True then
	PrintLn('Both true')
else
	PrintLn('Not both true');`, Output: "Both true\n"},
	})
}
