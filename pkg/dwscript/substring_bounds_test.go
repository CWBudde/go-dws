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
