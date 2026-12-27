package dwscript

import "testing"

func TestSubstringBounds(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ expr, want string }{
		{"SubStr(s, 2)", "é🌍z"},
		{"SubStr(s, 2, High(Integer))", "é🌍z"},
		{"SubStr(s, 3, 1)", "🌍"},
		{"SubStr(s, 0, 2)", ""},
		{"SubStr(s, Low(Integer), 2)", ""},
		{"SubStr(s, 4294967297, 1)", ""},
		{"SubStr(s, 1, 4294967297)", "aé🌍z"},
		{"SubStr(s, 1, -4294967295)", ""},
		{"SubStr(s, 1, Low(Integer))", ""},
		{"SubStr('', 1, High(Integer))", ""},
		{"MidStr(s, 2)", "é🌍z"},
		{"MidStr(s, 2, High(Integer))", "é🌍z"},
		{"CharAt(s, 4294967298)", ""},
		{"SubString(s, 2, 4)", "é🌍"},
		{"SubString(s, Low(Integer), 3)", "aé"},
		{"SubString(s, 1, Low(Integer))", ""},
		{"SubString(s, 4294967297, High(Integer))", ""},
		{"SubString(s, 2, 4294967297)", "é🌍z"},
		{"LeftStr(s, 4294967297)", "aé🌍z"},
		{"LeftStr(s, -4294967295)", ""},
		{"RightStr(s, 4294967297)", "aé🌍z"},
		{"RightStr(s, -4294967295)", ""},
		{"RightStr(s, 2)", "🌍z"},
		{"Copy(s, 2, High(Integer))", "é🌍z"},
		{"Copy(s, 4294967297, 1)", ""},
		{"Trim(s, 1, 1)", "é🌍"},
		{"Trim(s, High(Integer), High(Integer))", ""},
		{"Trim(s, 2, High(Integer))", ""},
		{"Trim(s, 2, 2)", ""},
		{"Trim(s, 4294967297, 0)", ""},
		{"Trim(s, Low(Integer), 1)", "aé🌍"},
		{"TrimLeft(s, 4294967297)", ""},
		{"TrimLeft(s, -4294967295)", "aé🌍z"},
		{"TrimRight(s, 4294967297)", ""},
		{"TrimRight(s, -4294967295)", "aé🌍z"},
		{"StrDeleteLeft(s, 4294967297)", ""},
		{"StrDeleteRight(s, 4294967297)", ""},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			result, err := engine.Eval("var s := 'aé🌍z'; Print('[' + " + tc.expr + " + ']');")
			if err != nil {
				t.Fatal(err)
			}
			if want := "[" + tc.want + "]"; result.Output != want {
				t.Fatalf("got %q, want %q", result.Output, want)
			}
		})
	}
}

func TestStringDeleteBounds(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ args, want string }{
		{"2, 2", "az"},
		{"4, 1", "aé🌍"},
		{"5, 1", "aé🌍z"},
		{"0, 2", "aé🌍z"},
		{"2, High(Integer)", "a"},
		{"1, 4294967297", ""},
		{"4294967297, 1", "aé🌍z"},
		{"High(Integer), High(Integer)", "aé🌍z"},
		{"2, -4294967295", "aé🌍z"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			result, err := engine.Eval("var s := 'aé🌍z'; Delete(s, " + tc.args + "); Print('[' + s + ']');")
			if err != nil {
				t.Fatal(err)
			}
			if want := "[" + tc.want + "]"; result.Output != want {
				t.Fatalf("got %q, want %q", result.Output, want)
			}
		})
	}
}
