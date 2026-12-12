package interp

import "testing"

func TestOrdVariant(t *testing.T) {
	const source = `var v : Variant;
v := 42; PrintLn(Ord(v));
v := True; PrintLn(Ord(v));
v := False; PrintLn(Ord(v));
v := 'A'; PrintLn(Ord(v));
v := '😀'; PrintLn(Ord(v));
v := ''; PrintLn(Ord(v));
v := 2.5; PrintLn(Ord(v));
v := 3.5; PrintLn(Ord(v));
v := -1.6; PrintLn(Ord(v));`
	const want = "42\n1\n0\n65\n55357\n0\n2\n4\n-2\n"
	if got := runHelperScript(t, source); got != want {
		t.Errorf("Ord(Variant) = %q, want %q", got, want)
	}
}
