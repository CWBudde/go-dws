package dwscript

import (
	"fmt"
	"testing"
)

// Native code can invoke a callback several times. Clearing the variable
// that supplied it must not release its captures between those calls.
func TestEngine_ClosureNativeCall(t *testing.T) {
	const prefix = interfaceFixture + `
 type TAct = procedure;
 type TMap = function(x: Integer): Integer;
 type TCompare = function(a, b: Integer): Integer;
 var act: TAct;
 var mapper: TMap;
 var compare: TCompare;
 var acts: array of TAct;
 `
	const mapping = `
 procedure Save;
 begin
   var item := Make();
   mapper := function(x: Integer): Integer
     begin mapper := nil; PrintLn(Assigned(item)); Result := 2 * x end;
 end;
 Save();
 var numbers: array of Integer := [3, 1];
 `
	for _, tc := range []struct{ name, source, want string }{
		{"array map", mapping + "numbers := numbers.Map(mapper); PrintLn(numbers[1]);", "True\nTrue\ndrop\n2\n"},
		{"builtin map", mapping + "var other := Map(numbers, mapper); PrintLn(numbers[1]);", "True\nTrue\ndrop\n1\n"},
		{"array sort", `
 procedure Save;
 begin
   var item := Make();
   compare := function(a, b: Integer): Integer
     begin compare := nil; if not Assigned(item) then PrintLn('gone'); Result := a - b end;
 end;
 Save();
 var numbers: array of Integer := [3, 1, 2];
 numbers.Sort(compare); PrintLn(numbers[0]);`, "drop\n1\n"},
		{"host", `
 procedure Save;
 begin
   var item := Make();
   act := lambda begin act := nil; PrintLn(Assigned(item)); end;
 end;
 Save(); PrintLn(Twice(act));`, "True\nTrue\nreturned\ndrop\n"},
		{"host array", `
 procedure Save;
 begin
   var item := Make();
   acts.Add(lambda begin acts.Clear(); PrintLn(Assigned(item)); end);
 end;
 Save(); PrintLn(TwiceAll(acts));`, "True\nTrue\nreturned\ndrop\n"},
	} {
		for _, checked := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/checked=%t", tc.name, checked), func(t *testing.T) {
				engine, err := New(WithOutput(nil), WithTypeCheck(checked))
				if err != nil {
					t.Fatal(err)
				}
				if err := engine.RegisterFunction("Twice", func(f func()) string { f(); f(); return "returned" }); err != nil {
					t.Fatal(err)
				}
				if err := engine.RegisterFunction("TwiceAll", func(fs []func()) string {
					for range 2 {
						for _, f := range fs {
							f()
						}
					}
					return "returned"
				}); err != nil {
					t.Fatal(err)
				}
				program, err := engine.Compile(prefix + tc.source + "PrintLn('done');")
				if err != nil {
					t.Fatal(err)
				}
				for run := 1; run <= 2; run++ {
					result, err := engine.Run(program)
					if err != nil {
						t.Fatal(err)
					}
					if got, want := result.Output, tc.want+"done\n"; got != want {
						t.Fatalf("run %d output %q, want %q", run, got, want)
					}
				}
			})
		}
	}
}
