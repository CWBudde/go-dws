package dwscript

import (
	"bytes"
	"testing"
)

func TestEngine_SliceBounds(t *testing.T) {
	const array = "var a: array of Integer := [10, 20]; "
	for _, tt := range []struct{ name, script, want string }{
		{"copy", "Print(Copy('abcd', 2, High(Integer)));", "bcd"},
		{"string copy", "Print('abcd'.Copy(2, High(Integer)));", "bcd"},
		{"string bounds", `Print(Copy('', 1, High(Integer))); Print(''.Copy(1, High(Integer)));
			Print(Copy('abcd', 0, 2)); Print(Copy('abcd', Low(Integer), 1));
			Print(Copy('abcd', High(Integer), 1)); Print(Copy('abcd', 1, -1));
			Print('abcd'.Copy(1, 0)); Print('abcd'.Copy(High(Integer), 1));
			Print('abcd'.Copy(Low(Integer), 1)); Print('abcd'.Copy(0, 1)); Print('abcd'.Copy(-1, 2));`, "aaab"},
		{"wide index", "Print(Copy('abcd', 4294967297, 1)); Print('abcd'.Copy(4294967297, 1));", ""},
		{"wide count", "Print('abcd'.TrimLeft(4294967296)); Print('abcd'.TrimRight(4294967296));", ""},
		{"trim", "Print('abcd'.Trim(1, High(Integer)));", ""},
		{"array copy", array + "var b := a.Copy(1, High(Integer)); PrintLn(b.Length); Print(b[0]);", "1\n20"},
		{"delete", array + "a.Delete(1, High(Integer)); PrintLn(a.Length); Print(a[0]);", "1\n10"},
		{"zero count", array + "a.Delete(0, 0); var b := a.Copy(1, 0); Print(a.Length); Print(b.Length);", "20"},
		{"empty", "var a: array of Integer; var b := a.Copy(); Print(b.Length);", "0"},
		{"copy errors", array + `var b: array of Integer;
			try b := a.Copy(Low(Integer), 1); except Print('L'); end;
			try b := a.Copy(High(Integer), 1); except Print('H'); end;
			try b := a.Copy(0, -1); except Print('N'); end;`, "LHN"},
		{"positive lower bound", "var a: array [2..3] of Integer := [10,20]; var b := Slice(a, Low(Integer), 3); Print(Length(b));", "1"},
		{"negative lower bound", "var a: array [-2..-1] of Integer := [10,20]; var b := Slice(a, -1, High(Integer)); Print(Length(b));", "1"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var output bytes.Buffer
			engine, err := New(WithOutput(&output))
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
			if !result.Success || output.String() != tt.want {
				t.Fatalf("result=%+v output=%q, want %q", result, output.String(), tt.want)
			}
		})
	}
}
