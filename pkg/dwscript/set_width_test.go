package dwscript

import "testing"

func TestSetIntegerWidth(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, script, want string }{
		{"elements", `
			var s: set of Integer := [4294967297, High(Integer)];
			var small: set of Integer := [1];
			PrintLn(4294967297 in s);
			PrintLn(1 in s);
			PrintLn(High(Integer) in s);
			PrintLn(small <= s);
		`, "True\nFalse\nTrue\nFalse\n"},
		{"Integer alias", `
			type MyInt = Integer;
			var s: set of MyInt := [4294967296];
			PrintLn(s);
			s.Include(-4294967297);
			PrintLn(-4294967297 in s);
			PrintLn(4294967296 in s);
			PrintLn(0 in s);
		`, "[4294967296]\nTrue\nTrue\nFalse\n"},
		{"enum alias", `
			type TColor = (Red, Green);
			type TAlias = TColor;
			var s: set of TAlias;
			s.Include(Green);
			PrintLn(s);
		`, "[Green]\n"},
		{"negative elements", `
			var s: set of Integer := [Low(Integer), -4294967296];
			PrintLn(Low(Integer) in s);
			PrintLn(-4294967296 in s);
			PrintLn(0 in s);
			PrintLn(s = s);
		`, "True\nTrue\nFalse\nTrue\n"},
		{"negative range", `
			var span: set of Integer := [Low(Integer)+1..Low(Integer)];
			var values: set of Integer := [Low(Integer), Low(Integer)+1];
			PrintLn(Low(Integer) in span);
			PrintLn(Low(Integer)+2 in span);
			PrintLn(span = values);
			PrintLn(values <= span);
		`, "True\nFalse\nTrue\nTrue\n"},
		{"negative mutation", `
			var s: set of Integer := [0];
			Include(s, Low(Integer));
			s.Include(-4294967296);
			PrintLn(Low(Integer) in s);
			PrintLn(-4294967296 in s);
			s.Exclude(Low(Integer));
			Exclude(s, -4294967296);
			PrintLn(Low(Integer) in s);
			PrintLn(-4294967296 in s);
			PrintLn(0 in s);
		`, "True\nTrue\nFalse\nFalse\nTrue\n"},
		{"ranges", `
			var small: set of Integer := [1..3];
			var wide: set of Integer := [4294967299..4294967297];
			PrintLn(1 in small);
			PrintLn(4294967297 in small);
			PrintLn(4294967298 in wide);
			PrintLn(2 in wide);
			PrintLn(small = wide);
		`, "True\nFalse\nTrue\nFalse\nFalse\n"},
		{"exclude from overlapping ranges", `
			var s: set of Integer := [4294967296..4294967298, 4294967298..4294967296, 4294967297];
			Exclude(s, 4294967297);
			PrintLn(4294967296 in s);
			PrintLn(4294967297 in s);
			PrintLn(4294967298 in s);
			s.Include(4294967297);
			PrintLn(4294967297 in s);
		`, "True\nFalse\nTrue\nTrue\n"},
		{"exclude from Boolean union", `
			var s: set of Boolean := [False..False];
			var t: set of Boolean := [True];
			var w: set of Boolean := s + t;
			PrintLn(True in w);
			Exclude(w, True);
			PrintLn(True in w);
			PrintLn(False in w);
		`, "True\nFalse\nTrue\n"},
		{"exclude from String union", `
			var s: set of String := ['a'..'c'];
			var t: set of String := ['d'];
			var w: set of String := s + t;
			PrintLn('d' in w);
			w.Exclude('d');
			PrintLn('d' in w);
			PrintLn('c' in w);
		`, "True\nFalse\nTrue\n"},
		{"exclude endpoints", `
			var s: set of Integer := [High(Integer)..Low(Integer)];
			s.Exclude(Low(Integer));
			s.Exclude(High(Integer));
			PrintLn(Low(Integer) in s);
			PrintLn(Low(Integer)+1 in s);
			PrintLn(High(Integer)-1 in s);
			PrintLn(High(Integer) in s);
		`, "False\nTrue\nTrue\nFalse\n"},
		{"upper endpoint", `
			var span: set of Integer := [High(Integer)-1..High(Integer)];
			var values: set of Integer := [High(Integer)-1, High(Integer)];
			PrintLn(High(Integer) in span);
			PrintLn(span = values);
		`, "True\nTrue\n"},
		{"mutation", `
			var s: set of Integer := [1];
			Include(s, 4294967297);
			s.Exclude(1);
			PrintLn(4294967297 in s);
			PrintLn(1 in s);
			s.Include(1);
			Exclude(s, 4294967297);
			PrintLn(4294967297 in s);
			PrintLn(1 in s);
		`, "True\nFalse\nFalse\nTrue\n"},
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
