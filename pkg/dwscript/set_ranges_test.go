package dwscript

import "testing"

func TestSetIntegerRanges(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, script, want string }{
		{"comparison", `
			var a: set of Integer := [8..6, 5, 2..4, 3..6];
			var b: set of Integer := [2..8];
			var c: set of Integer := [2..4, 6..8];
			PrintLn(a = b);
			PrintLn(c <> b);
			PrintLn(a <= c);
			PrintLn(c <= a);
			PrintLn(b >= c);
			PrintLn(c >= b);
		`, "True\nTrue\nFalse\nTrue\nTrue\nFalse\n"},
		{"union", `
			var a: set of Integer := [4294967299..4294967297, 4294967301];
			var b: set of Integer := [4294967300, 4294967301..4294967302];
			var all: set of Integer := [4294967297..4294967302];
			PrintLn(a + b = all);
			PrintLn(4294967298 in (a + b));
			PrintLn(2 in (a + b));
			PrintLn(4294967300 in a);
		`, "True\nTrue\nFalse\nFalse\n"},
		{"difference", `
			var a: set of Integer := [-5..7, 10..12];
			var b: set of Integer := [-3..-1, 3, 5..10];
			var remaining: set of Integer := [-5, -4, 0..2, 4, 11, 12];
			PrintLn(a - b = remaining);
			PrintLn(0 in (a - b));
			PrintLn(5 in (a - b));
			PrintLn(a - a = b - b);
		`, "True\nTrue\nFalse\nTrue\n"},
		{"intersection", `
			var a: set of Integer := [1..4, 7..9, 12];
			var b: set of Integer := [4..7, 10..12];
			var shared: set of Integer := [4, 7, 12];
			PrintLn(a * b = shared);
			PrintLn(7 in (b * a));
			PrintLn(6 in (b * a));
		`, "True\nTrue\nFalse\n"},
		{"limits", `
			var a: set of Integer := [Low(Integer)..Low(Integer)+1, High(Integer)..High(Integer)-1];
			var ends: set of Integer := [Low(Integer), High(Integer)];
			var inner: set of Integer := [Low(Integer)+1, High(Integer)-1];
			PrintLn(a - ends = inner);
			PrintLn(a * ends = ends);
			PrintLn(a + ends = a);
		`, "True\nTrue\nTrue\n"},
		{"full integer domain", `
			var all: set of Integer := [Low(Integer)..High(Integer)];
			var negative: set of Integer := [Low(Integer)..-1];
			var nonnegative: set of Integer := [0..High(Integer)];
			PrintLn(all - nonnegative = negative);
			PrintLn(all * nonnegative = nonnegative);
			PrintLn(negative + nonnegative = all);
			PrintLn(negative = nonnegative);
		`, "True\nTrue\nTrue\nFalse\n"},
		{"variant integer mask", `
			var s: set of Integer := [0..2, 63..65, 4294967299];
			PrintLn(Variant(s));
		`, "-9223372036854775801\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(tc.script)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("got %q, want %q", result.Output, tc.want)
			}
		})
	}
}
