package dwscript

import "testing"

func TestIntegerWidth_ArrayRanges(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`
		var a := [2147483647..2147483648];
		var b := [2147483648..2147483647];
		PrintLn(a[0]);
		PrintLn(a[1]);
		PrintLn(b[0]);
		PrintLn(b[1]);
	`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "2147483647\n2147483648\n2147483648\n2147483647\n" {
		t.Fatalf("range endpoints: %q", result.Output)
	}
}
