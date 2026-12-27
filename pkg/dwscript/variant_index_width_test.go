package dwscript

import (
	"errors"
	"strings"
	"testing"
)

// A Variant index must select the same slot for a read, a writable argument
// and a builtin that takes a variable. In particular, keep the conversion
// when the array element can own an interface via a Variant.
func TestVariantIndexConversions(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{"' 0 '", "10\n11\n12\n"},
		{"True", "20\n21\n22\n"},
		{"0.6", "20\n21\n22\n"},
		{"False", "10\n11\n12\n"},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			checkIndexScript(t, `
                var a: array of Integer := [10, 20];
                var i: Variant := `+tc.expr+`;
                procedure Bump(var v: Integer);
                begin
                    Inc(v);
                end;
                PrintLn(a[i]);
                Inc(a[i]);
                PrintLn(a[i]);
                Bump(a[i]);
                PrintLn(a[i]);
            `, tc.want)
		})
	}
	t.Run("one evaluation, nonzero lower bound", func(t *testing.T) {
		checkIndexScript(t, `
			var a: array[-2..-1] of Integer;
			function Index: Variant;
			begin
				PrintLn('index');
				Result := '-2';
			end;
			a[-2] := 10;
			Inc(a[Index()]);
			PrintLn(a[-2]);
		`, "index\n11\n")
	})
	t.Run("clear and swap", func(t *testing.T) {
		checkIndexScript(t, `
            var a: array of Variant;
            a.Add(10);
            a.Add(20);
            var i: Variant := '0';
            var j: Variant := True;
            Swap(a[i], a[j]);
            PrintLn(a[0]);
            VarClear(a[j]);
            PrintLn(VarIsEmpty(a[1]));
        `, "20\nTrue\n")
	})
}

func TestVariantIndexBounds(t *testing.T) {
	t.Run("resize while binding second slot", func(t *testing.T) {
		checkIndexScript(t, `
			var a: array of Integer := [10];
			var b: array of Integer := [20];
			var i: Variant := '0';
			function Shrink: Integer;
			begin
				a.Clear();
				Result := 0;
			end;
			try
				Swap(a[i], b[Shrink()]);
			except
				on E: Exception do begin
					if Pos('Upper bound exceeded! Index 0', E.Message) > 0 then PrintLn('caught')
					else PrintLn(E.Message);
				end;
			end;
			PrintLn(b[0]);
		`, "caught\n20\n")
	})
	for _, tc := range []struct{ expr, message string }{
		{"'4294967296'", "Upper bound exceeded! Index 4294967296"},
		{"4294967296.0", "Upper bound exceeded! Index 4294967296"},
		{"'-4294967296'", "Lower bound exceeded! Index -4294967296"},
		{"-4294967296.0", "Lower bound exceeded! Index -4294967296"},
		{"'9223372036854775807'", "Upper bound exceeded! Index 9223372036854775807"},
		{"'-9223372036854775808'", "Lower bound exceeded! Index -9223372036854775808"},
		{"'bad'", "Could not cast variant from String to Integer"},
		{"'9223372036854775808'", "Could not cast variant from String to Integer"},
		{"9223372036854775808.0", "Could not cast variant from Float to Integer"},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			const prefix = `
                var a: array of Integer := [10];
                function Probe: Integer;
                begin
                    PrintLn('evaluated later argument');
                    Result := 1;
                end;
                procedure WriteIt(var v: Integer; n: Integer);
                begin
                    v := 42;
                end;
                var i: Variant := `
			var script strings.Builder
			script.WriteString(prefix + tc.expr + ";\n")
			for _, op := range []string{"PrintLn(a[i])", "a[i] := 42", "Inc(a[i])", "WriteIt(a[i], Probe())"} {
				script.WriteString("try " + op + ` except
                    on E: Exception do begin
                        if Pos('` + tc.message + `', E.Message) = 1 then PrintLn('caught')
                        else PrintLn(E.Message);
                    end;
                end;
                PrintLn(a[0]);
                `)
			}
			checkIndexScript(t, script.String(), strings.Repeat("caught\n10\n", 4))
		})
	}
}

// Without a handler the script must still end with the index failure, not with
// the builtin or call that was abandoned because of it.
func TestVariantIndexUncaught(t *testing.T) {
	for _, tc := range []struct{ index, message string }{
		{"4294967296", "Upper bound exceeded! Index 4294967296"},
		{"'bad'", "Could not cast variant from String to Integer"},
	} {
		for _, op := range []string{"a[i] := 1", "Inc(a[i])", "Swap(a[0], a[i])", "WriteIt(a[i])", "Nested()"} {
			t.Run(tc.index+" "+op, func(t *testing.T) {
				for _, checked := range []bool{true, false} {
					engine, err := New(WithOutput(nil), WithTypeCheck(checked))
					if err != nil {
						t.Fatal(err)
					}
					_, err = engine.Eval(`
						var a: array of Integer := [10];
						var i: Variant := ` + tc.index + `;
						procedure WriteIt(var v: Integer);
						begin
							v := 42;
						end;
						procedure Nested;
						begin
							Inc(a[i]);
						end;
						` + op + `;`)
					var failure *RuntimeError
					if !errors.As(err, &failure) || !strings.HasPrefix(failure.Message, "ERROR: "+tc.message) {
						t.Errorf("type checking %t: got %v, want %q", checked, err, tc.message)
					}
				}
			})
		}
	}
}

func checkIndexScript(t *testing.T, script, want string) {
	t.Helper()
	for _, checked := range []bool{true, false} {
		engine, err := New(WithOutput(nil), WithTypeCheck(checked))
		if err != nil {
			t.Fatal(err)
		}
		result, err := engine.Eval(script)
		if err != nil {
			t.Errorf("type checking %t: %v", checked, err)
		} else if result.Output != want {
			t.Errorf("type checking %t: got %q, want %q", checked, result.Output, want)
		}
	}
}
