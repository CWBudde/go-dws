package lower_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runRuntimeFixture(t *testing.T, name string) {
	t.Helper()
	filename := filepath.Join("..", "..", "testdata", "fixtures", "SimpleScripts", name)
	src, err := os.ReadFile(filename + ".pas")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(filename + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	out := strings.ReplaceAll(string(want), "\r\n", "\n")
	if out != "" && !strings.HasSuffix(out, "\n") {
		out += "\n"
	}
	runUnitJS(t, checked(t, string(src)), out, "")
}

func TestLower_RuntimeCalls(t *testing.T) {
	for _, name := range []string{"assert", "assert_variant", "default_func", "swap1", "swap2", "swap_record", "swap_static_array"} {
		t.Run(name, func(t *testing.T) { runRuntimeFixture(t, name) })
	}
}

func TestLower_RuntimeSwapEvaluation(t *testing.T) {
	r := checked(t, `var i:=0;
 function Next:Integer; begin Result:=i; Inc(i) end;
 var a: array of Integer := [10,20];
 Swap(a[Next()],a[Next()]);
 Swap(a[0],a[0]);
 PrintLn(i); PrintLn(a[0]); PrintLn(a[1]);`)
	runUnitJS(t, r, "2\n20\n10\n", "")
}

func TestLower_RuntimeOrd(t *testing.T) {
	r := checked(t, `PrintLn(Ord(True)); PrintLn(Ord(False));
 var x: Variant;
 x := True; PrintLn(Ord(x));
 x := False; PrintLn(Ord(x));
 x := 9223372036854775807; PrintLn(Ord(x));
 x := 2.5; PrintLn(Ord(x));
 x := 3.5; PrintLn(Ord(x));
 x := ''; PrintLn(Ord(x));
 x := 'abc'; PrintLn(Ord(x));
 x := Chr(65536); PrintLn(Ord(x)); PrintLn(Ord(Chr(65536)));`)
	runUnitJS(t, r, "1\n0\n1\n0\n9223372036854775807\n2\n4\n0\n97\n55296\n65536\n", "")
}

func TestLower_RuntimeAssertVariant(t *testing.T) {
	r := checked(t, `var calls := 0;
 function Test(s:String):Variant; begin Inc(calls); Result:=s end;
 Assert(Test('-2'));
 try Assert(Test('false'), '') except on e:EAssertionFailed do PrintLn(e.Message) end;
 try Assert(Test('invalid')) except on e:EAssertionFailed do PrintLn(e.ClassName) end;
 PrintLn(calls);`)
	runUnitJS(t, r, "Assertion failed [line: 4, column: 6]\nEAssertionFailed\n3\n", "")
}
