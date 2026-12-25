package dwscript

import "testing"

func TestLoopIntegerWidth(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	// Bound the number of visits even if the loop counter wraps around.
	for _, tc := range []struct{ bounds, want string }{
		{"Low(Integer) to Low(Integer)", "-9223372036854775808\n"},
		{"High(Integer) downto High(Integer)", "9223372036854775807\n"},
		{"High(Integer)-1 to High(Integer)", "9223372036854775806\n9223372036854775807\n"},
		{"Low(Integer)+1 downto Low(Integer)", "-9223372036854775807\n-9223372036854775808\n"},
		{"Low(Integer) to High(Integer) step High(Integer)", "-9223372036854775808\n-1\n9223372036854775806\n"},
		{"High(Integer) downto Low(Integer) step High(Integer)", "9223372036854775807\n0\n-9223372036854775807\n"},
		{"High(Integer) to Low(Integer)", ""},
		{"Low(Integer) downto High(Integer)", ""},
		{"0 to 4294967296 step 4294967296", "0\n4294967296\n"},
		{"4294967296 downto 0 step 4294967296", "4294967296\n0\n"},
	} {
		t.Run(tc.bounds, func(t *testing.T) {
			result, err := engine.Eval(`
				var n := 0;
				for var i := ` + tc.bounds + ` do begin
					PrintLn(i);
					Inc(n);
					if n > 3 then break;
				end;
			`)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("got %q, want %q", result.Output, tc.want)
			}
		})
	}
}

func TestLoopStepWidth(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, loop := range []string{"for var i := 1 to 3", "for var i in 'abc'"} {
		t.Run(loop, func(t *testing.T) {
			result, err := engine.Eval("var s := -4294967295;\ntry\n" + loop + ` step s do Print(i);
				except
					on E: Exception do Print(E.Message);
				end;
			`)
			if err != nil {
				t.Fatal(err)
			}
			const want = "FOR loop STEP should be strictly positive: -4294967295 [line: 3, column: 1]"
			if result.Output != want {
				t.Fatalf("got %q, want %q", result.Output, want)
			}
		})
	}
	for _, step := range []string{"High(Integer)", "4294967297"} {
		t.Run(step, func(t *testing.T) {
			result, err := engine.Eval(`
				type T = (a = 3, b, c);
				var members : set of T := [a, c];
				var values := [5, 6, 7];
				var s := ` + step + `;
				for var i in values step s do Print(i);
				for var ch in 'xyz' step s do Print(ch);
				for var e in members step s do Print(Ord(e));
				var n := 0;
				for var e in T step s do begin
					Print(Ord(e));
					Inc(n);
					if n > 1 then break;
				end;
			`)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != "5x33" {
				t.Fatalf("got %q, want 5x33", result.Output)
			}
		})
	}
}

func TestOrdinalLoopControls(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`
		type T = (a = 2, b = 4, c = 6);
		for var e := c downto a step a do Print(Ord(e));
		for var ch := 'a' to 'c' do Print(ch);
		for var flag := False to True do Print(flag);
		var values: array of Integer;
		values.Add(1, 2);
		for var i in values do begin
			if i = 1 then values.Add(3);
			Print(i);
		end;
	`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "642abcFalseTrue123" {
		t.Fatalf("got %q, want 642abcFalseTrue123", result.Output)
	}
}

// TestUnsignedWordMembership checks the Integer range used by the
// Algorithms/aes_encryption fixture, including its out-of-range neighbors.
func TestUnsignedWordMembership(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`
		var words: array of Integer := [-1, 0, 1, 2147483648, 4294967295, 4294967296];
		for var word in words do
			PrintLn(word in [0x00000000..0xFFFFFFFF]);
	`)
	if err != nil {
		t.Fatal(err)
	}
	const want = "False\nTrue\nTrue\nTrue\nTrue\nFalse\n"
	if result.Output != want {
		t.Fatalf("got %q, want %q", result.Output, want)
	}
}

func TestMembershipIntegerWidth(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`
		var k := 4294967296;
		PrintLn(k in [0..1]);
		PrintLn(k not in [4294967296..4294967297]);
		PrintLn(0 in [k..k+1]);
		PrintLn(-k in [Low(Integer)..-1]);
		PrintLn(High(Integer) in [Low(Integer)..High(Integer)]);
		PrintLn(Low(Integer) in [Low(Integer)..High(Integer)]);
	`)
	if err != nil {
		t.Fatal(err)
	}
	const want = "False\nFalse\nFalse\nTrue\nTrue\nTrue\n"
	if result.Output != want {
		t.Fatalf("got %q, want %q", result.Output, want)
	}
}

func TestEnumRangeIntegerWidth(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`
		type T = (a, b);
		var k := 4294967296;
		case k of a..b: Print('bad'); end;
		case 1 of a..b: Print('ok'); end;
	`)
	if err != nil {
		t.Fatal(err)
	}
	if result.Output != "ok" {
		t.Fatalf("got %q, want ok", result.Output)
	}
}
