package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestArraySearchAndConversion(t *testing.T) {
	for _, name := range []string{"array_in_func_ptr", "array_in_func_ptr2", "array_index_of", "array_index_of_static", "array_insert_var_in_float"} {
		t.Run(name, func(t *testing.T) {
			result, detail := runFixtureTest(filepath.Join(fixturesRoot, "ArrayPass", name+".pas"), false, semantic.HintsLevelPedantic)
			if result != testResultPassed {
				t.Fatalf("result=%v: %s", result, detail)
			}
		})
	}
}

func TestArraySearchBoundaries(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
 var a: array [3..5] of Integer = [7, 8, 7];
 PrintLn(a.IndexOf(7, 4));
 PrintLn(a.IndexOf(7, 6));
 var v: Variant := '2.5';
 var b: array of Float;
 b.Insert(0,v);
 v:='bad';
 try b.Insert(0,v); except PrintLn(b.Length); end;
 PrintLn(b[0]+1);
 `), "5\n-1\n1\n3.5\n")
}

func TestCallableClassVarReceiverOnce(t *testing.T) {
	assertOutput(t, runQuickwinScript(t, `
type TProc = procedure;
type TTest = class
  class var Callback: TProc;
end;
type TClassRef = class of TTest;
function Next: TClassRef;
begin
  PrintLn('next');
  Result := TTest;
end;
procedure Hello;
begin
  PrintLn('hello');
end;
TTest.Callback := @Hello;
Next().Callback();
`), "next\nhello\n")
}
