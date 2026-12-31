package frontend

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

// ReadName checks the spelling of the unit and calls FindLocal on its
// table. It never checks member spelling a second time. Lookup failure
// stops before reading arguments or the following directive.
func TestCompile_QualifiedBuiltinLookup(t *testing.T) {
	for _, tt := range []struct {
		name, source string
		want         []expectedMessage
	}{
		{"call", "Internal.Abs(-3);", nil},
		{"argument", "Default.PrintLn(Internal.Abs(-3));", nil},
		{"real", "var R: Float := Internal.Abs(-0.5);", nil},
		{"qualified procedure", "Default.PrintLn(Internal.IntToStr(3));", nil},
		{"type", "var I: System.Integer := Internal.Abs(-3);", nil},
		{"explicit units", "uses Internal, System; Print(Internal.Sin(0));", nil},
		{"mixed case", "iNtErNaL.aBs(-3);", []expectedMessage{hintAt(1, 1, `"iNtErNaL" does not match case of declaration ("Internal")`)}},
		{"member case", "Print(Internal.sIN(0));", nil},
		{"wrong unit", "System.Abs(-3);", []expectedMessage{stopAt(1, 8, `Unknown name "System.Abs"`)}},
		{"wrong unit nested", "PrintLn(sYstem.abS(Unknown)); {$HINT 'late'}", []expectedMessage{
			hintAt(1, 9, `"sYstem" does not match case of declaration ("System")`),
			stopAt(1, 16, `Unknown name "System.abS"`),
		}},
		{"member missing", "Internal. {note}\nNoSuch(Missing); Later;", []expectedMessage{stopAt(2, 1, `Unknown name "Internal.NoSuch"`)}},
		{"missing address", "var F := @System.Abs; Later;", []expectedMessage{stopAt(1, 18, `Unknown name "System.Abs"`)}},
		{"bare output", "var F := Internal.PrintLn;", []expectedMessage{stopAt(1, 19, `Unknown name "Internal.PrintLn"`)}},
		{"no fallback", "Internal.PrintLn(Unknown);", []expectedMessage{stopAt(1, 10, `Unknown name "Internal.PrintLn"`)}},
		{"no extension", "Internal.Map(Unknown);", []expectedMessage{stopAt(1, 10, `Unknown name "Internal.Map"`)}},
		{"special", "var F := @Internal.Low; Later;", []expectedMessage{stopAt(1, 20, `Unknown name "Internal.Low"`)}},
		{"shadowing global", "function Abs(x: Integer): Integer; begin Result := x+100; end; Print(Internal.Abs(-3));", nil},
		{"bare required", "var F := Internal.Sin;", []expectedMessage{syntaxAt(1, 19, "More arguments expected")}},
		{"empty required", "Internal.Sin();", []expectedMessage{syntaxAt(1, 10, "More arguments expected")}},
		{"stopped extra argument", "Internal.Abs(1, Missing); Later;", []expectedMessage{stopAt(1, 17, `Unknown name "Missing"`)}},
		{"method casing", "PrintLn((-3).abs);", []expectedMessage{hintAt(1, 14, `"abs" does not match case of declaration ("Abs")`)}},
		{"method helpers", "PrintLn(0.0.Sin()); PrintLn((-2).Sqr);", nil},
		{"missing argument", "Internal.Abs();", []expectedMessage{syntaxAt(1, 10, `There is no overloaded version of "Abs" that can be called with these arguments`)}},
		{"bare overload", "var X := Internal.Abs;", []expectedMessage{syntaxAt(1, 19, `There is no overloaded version of "Abs" that can be called with these arguments`)}},
		{"bad operand", "Internal.Abs('x');", []expectedMessage{syntaxAt(1, 10, `There is no overloaded version of "Abs" that can be called with these arguments`)}},
		{"known call unknown argument", "Internal.Abs(Missing); Later;", []expectedMessage{stopAt(1, 14, `Unknown name "Missing"`)}},
		{"argument shadow", "procedure P(Internal: Integer); begin Print(Internal.Abs); end; P(-4);", nil},
		{"typed reference", "type T = function(n: Integer): Integer; var F: T := Internal.Abs; Print(F(-4));", nil},
		{"typed address", "type T = function(n: Float): Float; var F: T := @Internal.Abs; Print(F(-0.25));", nil},
		{"method", "PrintLn((-3).Abs()); PrintLn((-1.5).Abs);", nil},
		{"parameterless", "PrintLn(Internal.Pi);", nil},
	} {
		t.Run(tt.name, func(t *testing.T) { checkOrderedMessages(t, tt.source, tt.want...) })
	}
}

func TestCompile_QualifiedBuiltinWritableArguments(t *testing.T) {
	for _, name := range []string{
		"DivMod", "Insert", "TryStrToInt", "TryStrToFloat", "DecodeDate", "DecodeTime", "Delete", "SetLength", "VarClear",
		"TryReadGlobalVar", "GlobalQueuePull", "GlobalQueuePop", "GlobalQueueFirst", "GlobalQueuePeek",
	} {
		t.Run(name, func(t *testing.T) {
			prefix := "Internal." + name + "("
			checkOrderedMessages(t, prefix+"Missing); {$HINT 'late'}",
				stopAt(1, len(prefix)+1, `Unknown name "Missing"`))
			checkOrderedMessages(t, "var f := @Internal."+name+";", syntaxAt(1, 10, `unexpected "@"`))
		})
	}
	checkOrderedMessages(t, "Internal.DivMod(1,2,3,4);",
		syntaxAt(1, 21, "Argument 2 (result) cannot be passed as Var-parameter"),
		syntaxAt(1, 23, "Argument 3 (remainder) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.DivMod(1,2,3,Missing); {$HINT 'late'}", stopAt(1, 23, `Unknown name "Missing"`))
	checkOrderedMessages(t, "Internal.DivMod(1+'x');",
		syntaxAt(1, 18, "Invalid Operands"), syntaxAt(1, 10, `There is no overloaded version of "DivMod" that can be called with these arguments`))
	checkOrderedMessages(t, "Internal.Insert('x','a',1);", syntaxAt(1, 21, "Argument 1 (S) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.TryStrToInt('1',3);", syntaxAt(1, 26, "Argument 1 (value) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.TryStrToFloat('2',2.0);", syntaxAt(1, 28, "Argument 1 (value) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.SetLength('abc',2);", syntaxAt(1, 20, "Argument 0 (S) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.Delete('abc',1,1);", syntaxAt(1, 17, "Argument 0 (S) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "var s := 'abc'; Internal.Delete(s,1);", syntaxAt(1, 26, "More arguments expected"))
	checkOrderedMessages(t, "Internal.TryStrToInt('ff',16,3);", syntaxAt(1, 30, "Argument 2 (value) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.TryStrToInt('x','y');", syntaxAt(1, 26, `Argument 1 expects type "Integer" instead of "String"`))
	checkOrderedMessages(t, "var s := 'a'; Internal.SetLength(s,'x');", syntaxAt(1, 36, `Argument 1 expects type "Integer" instead of "String"`))
	checkOrderedMessages(t, "Internal.VarClear(3);", syntaxAt(1, 19, `Argument 0 expects type "Variant" instead of "Integer"`))
	checkOrderedMessages(t, "Internal.DecodeDate(1.0,1,2,3);",
		syntaxAt(1, 25, "Argument 1 (y) cannot be passed as Var-parameter"),
		syntaxAt(1, 27, "Argument 2 (m) cannot be passed as Var-parameter"),
		syntaxAt(1, 29, "Argument 3 (d) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, "Internal.DecodeTime(1.0,1,2,3,4);",
		syntaxAt(1, 25, "Argument 1 (h) cannot be passed as Var-parameter"),
		syntaxAt(1, 27, "Argument 2 (m) cannot be passed as Var-parameter"),
		syntaxAt(1, 29, "Argument 3 (s) cannot be passed as Var-parameter"),
		syntaxAt(1, 31, "Argument 4 (ms) cannot be passed as Var-parameter"))
	checkOrderedMessages(t, `var a,b,c,d: Integer;
var x: Float;
var s: String;
var v: Variant;
Internal.DivMod(9,4,a,b);
Internal.TryStrToInt('12',a);
Internal.TryStrToInt('ff',16,b);
Internal.TryStrToFloat('2.5',x);
Internal.DecodeDate(1.0,a,b,c);
Internal.DecodeTime(1.0,a,b,c,d);
Internal.Insert('x',s,1);
Internal.Delete(s,1,1);
Internal.SetLength(s,2);
Internal.VarClear(v);`)
}

func TestCompile_QualifiedBuiltinImportedUnit(t *testing.T) {
	dir := t.TempDir()
	source := "unit Internal; interface function Abs(S: String): String; implementation function Abs(S: String): String; begin Result := S; end; end."
	if err := os.WriteFile(filepath.Join(dir, "Internal.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Filename: filepath.Join(dir, "Main.dws"), HintsLevel: semantic.HintsLevelPedantic}
	checkMessagesWithOptions(t, "uses Internal; Print(Internal.Abs('unit'));", opts)
	checkMessagesWithOptions(t, "uses Internal; Internal.Sin(0); Later;", opts, stopAt(1, 25, `Unknown name "Internal.Sin"`))
}
