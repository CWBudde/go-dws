package dwscript

import "testing"

func TestPosCharacterPositions(t *testing.T) {
	for _, tt := range []struct{ name, script, want string }{
		{"omitted offset", "var p := Pos('b', 'äbc'); Print(p); Print(Copy('äbc', p, 1));", "2b"},
		{"offset one", "var p := Pos('b', 'äbc', 1); Print(p); Print(Copy('äbc', p, 1));", "2b"},
		{"repeated", `var s := 'äb😀b';
			var p := Pos('b', s);
			PrintLn(p);
			Print(Pos('b', s, p + 1));`, "2\n4"},
		{"no match", "PrintLn(Pos('x', 'äbc')); Print(Pos('x', 'äbc', 1));", "0\n0"},
		{"supplementary", `var s := '😀🚀';
			var p := Pos('🚀', s);
			PrintLn(p);
			PrintLn(Pos('🚀', s, 1));
			Print(Copy(s, p, 1));`, "2\n2\n🚀"},
		{"empty needle", "PrintLn(Pos('', 'äbc')); Print(Pos('', 'äbc', 1));", "1\n0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			engine, err := New(WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(tt.script)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Success || result.Output != tt.want {
				t.Fatalf("success=%t output=%q, want success and %q", result.Success, result.Output, tt.want)
			}
		})
	}
}
