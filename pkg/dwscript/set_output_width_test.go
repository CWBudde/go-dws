package dwscript

import "testing"

func TestSetOutputWidth(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, script, want string }{
		{"enum", `
			type T = (a, b, c);
			var s: set of T := [c, a];
			PrintLn(s);
			PrintLn(JSON.Stringify(s));
		`, "[a, c]\n[\"a\",\"c\"]\n"},
		{"range only", `
			var s: set of Integer := [4294967298..4294967296];
			PrintLn(s);
			PrintLn(JSON.Stringify(s));
		`, "[4294967296, 4294967297, 4294967298]\n[4294967296,4294967297,4294967298]\n"},
		{"endpoint pairs", `
			var s: set of Integer := [Low(Integer)..Low(Integer)+1, High(Integer)..High(Integer)-1];
			PrintLn(s);
			PrintLn(JSON.Stringify(s));
		`, "[-9223372036854775808, -9223372036854775807, 9223372036854775806, 9223372036854775807]\n" +
			"[-9223372036854775808,-9223372036854775807,9223372036854775806,9223372036854775807]\n"},
		{"at limit with overlaps", `
			var s: set of Integer := [0..65535, 32768, 65535..1];
			PrintLn(Length(JSON.Stringify(s)));
		`, "382107\n"},
		{"over limit in total", `
			var s: set of Integer := [65538, 32769..65536, 0..32767];
			PrintLn(s);
			try
				PrintLn(JSON.Stringify(s));
			except
				on E: Exception do PrintLn(E.Message);
			end;
		`, "[0..32767, 32769..65536, 65538]\nset expansion exceeds 65536 members\n"},
		{"mixed wide range", `
			var s: set of Integer := [1, 0..4294967296];
			PrintLn(s);
			try
				PrintLn(JSON.Stringify(s));
			except
				on E: Exception do PrintLn(E.Message);
			end;
		`, "[0..4294967296]\nset expansion exceeds 65536 members\n"},
		{"full domain", `
			var s: set of Integer := [High(Integer)..Low(Integer)];
			PrintLn(s);
			try
				PrintLn(JSON.PrettyStringify(s));
			except
				on E: Exception do PrintLn(E.Message);
			end;
		`, "[-9223372036854775808..9223372036854775807]\nset expansion exceeds 65536 members\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(tc.script)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("got %.200q, want %q", result.Output, tc.want)
			}
		})
	}
}
