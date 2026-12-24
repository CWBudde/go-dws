package dwscript

import "testing"

func TestArrayObjectIdentity(t *testing.T) {
	const declarations = `
type TFoo = class end;
var a := TFoo.Create;
var b := TFoo.Create;
var items: array of TFoo := [a];
`
	for _, tc := range []struct{ name, script, want string }{
		{"distinct instance", `
PrintLn(items.IndexOf(b));
PrintLn(items.Contains(b));
PrintLn(items.Remove(b));
PrintLn(items.Length);
PrintLn(items.IndexOf(a));`, "-1\nFalse\n-1\n1\n0\n"},
		{"alias", `
var other := a;
PrintLn(items.IndexOf(other));
PrintLn(items.Contains(other));
PrintLn(items.Remove(other));
PrintLn(items.Length);`, "0\nTrue\n0\n0\n"},
		{"skip nonmatching instance", `
items.Add(b);
PrintLn(items.Remove(b));
PrintLn(items[0] = a);`, "1\nTrue\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := New(WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			result, err := e.Eval(declarations + tc.script)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("output = %q, want %q", result.Output, tc.want)
			}
		})
	}
}
