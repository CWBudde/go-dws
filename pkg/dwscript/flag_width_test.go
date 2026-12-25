package dwscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestFlagOrdinalWidth(t *testing.T) {
	var names, prints, values []string
	for bit := 0; bit <= 62; bit++ {
		name := fmt.Sprintf("f%d", bit)
		names = append(names, name)
		prints = append(prints, "PrintLn(T."+name+");")
		values = append(values, fmt.Sprintf("%d\n", int64(1)<<bit))
	}
	declaration := "type T = flags(" + strings.Join(names, ",") + "); "
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"all powers", strings.Join(prints, "\n"), strings.Join(values, "")},
		{"rejected JSON move", `
			var a := JSON.Parse('[12]');
			var b := JSON.Parse('[{"key":"v"}]');
			try
				a[T.f32] := b[0];
			except
				on E: Exception do PrintLn('caught');
			end;
			PrintLn(JSON.Stringify(a));
			PrintLn(JSON.Stringify(b));
		`, "caught\n[12]\n[{\"key\":\"v\"}]\n"},
		{"out of bounds mutation", `
			var a: array[0..1] of Integer;
			a[0] := 12;
			try
				Inc(a[T.f32.Value]);
			except
				on E: Exception do PrintLn('caught');
			end;
			PrintLn(a[0]);
		`, "caught\n12\n"},
		{"bit operations", `
			var f: T := T.f62;
			PrintLn(f or T.f32);
			PrintLn(f and T.f32);
			PrintLn(f xor T.f31);
		`, "4611686022722355200\n0\n4611686020574871552\n"},
		{"ordinal loop", `
			var n := 0;
			for var f := T.f32 to T.f62 step 4611686014132420608 do begin
				PrintLn(f.Name);
				Inc(n);
				if n >= 3 then break;
			end;
		`, "f32\nf62\n"},
		{"set alias", `
			type TAlias = T;
			var s: set of TAlias := [T.f62, T.f31];
			PrintLn(s);
			for var f in s do PrintLn(f.Name);
		`, "[f31, f62]\nf31\nf62\n"},
		{"range and array", `
			var a: array of T := [T.f32, T.f62];
			PrintLn(a[1].Name);
			PrintLn(a.IndexOf(T.f62));
			PrintLn(a[1] in [T.f30..T.f32]);
			PrintLn(a[0] in [T.f30..T.f62]);
			PrintLn(T(4611686018427387904).Name);
		`, "f62\n1\nFalse\nTrue\nf62\n"},
		{"metadata", `
			var v: T := T.F62;
			PrintLn(v.Name);
			PrintLn(v.QualifiedName);
			PrintLn(v.Value);
			PrintLn(T.ByName('f62'));
			PrintLn(Integer(v));
			PrintLn(Ord(v));
			PrintLn(T.High);
			PrintLn(High(T));
			PrintLn(Low(T));
		`, "f62\nT.f62\n" + strings.Repeat(values[62], 6) + "1\n"},
		{"constant and alias", `
			const k = T.f62;
			type U = T;
			var f: U := T.f62;
			PrintLn(k);
			PrintLn(f);
			PrintLn(U.f62);
		`, strings.Repeat(values[62], 3)},
		{"cast", `
			var k := 4611686018427387904;
			var f := T(k);
			PrintLn(f.Name);
			PrintLn(f);
			PrintLn(f = T.f32);
			case f of T.f32..T.f62: PrintLn('ok'); end;
		`, "f62\n" + values[62] + "False\nok\n"},
		{"set", `
			var s: set of T := [T.f62, T.f32];
			PrintLn(s);
			PrintLn(JSON.Stringify(s));
			PrintLn(T.f62 in s);
			PrintLn(T.f33 in s);
			Exclude(s, T.f32);
			PrintLn(T.f62 in s);
		`, "[f32, f62]\n[\"T.f32\",\"T.f62\"]\nTrue\nFalse\nTrue\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(declaration + tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("got %q, want %q", result.Output, tc.want)
			}
		})
	}
}
