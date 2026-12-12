package dwscript

import (
	"bytes"
	"testing"
)

func TestEngine_MethodOverloadVisibility(t *testing.T) {
	const private = "private procedure Pick(n: Integer); overload; begin PrintLn('private'); end;\n"
	const public = "public procedure Pick(n: Float); overload; begin PrintLn('public'); end;\n"
	const inside = "procedure Inside; begin Self.Pick(1); end;\n"
	const calls = "var obj := new TExample; obj.Pick(1); obj.Inside();"
	for _, tc := range []struct{ name, methods, calls, want string }{
		{"private first", private + public + inside, calls, "public\nprivate\n"},
		{"public first", public + inside + private, calls, "public\nprivate\n"},
		{"nil receiver", private + public, "var obj: TExample; obj.Pick(1);", "public\n"},
		{"implicit self in descendant", private + public, `
type TDerived = class(TExample)
   procedure Inside; begin Pick(1); end;
end;
var obj := new TDerived;
obj.Inside();`, "public\n"},
		{"class method", `
private class procedure Pick(n: Integer); overload; begin PrintLn('private'); end;
public class procedure Pick(n: Float); overload; begin PrintLn('public'); end;
`, "TExample.Pick(1);", "public\n"},
		{"inaccessible var parameter", `
private procedure Pick(var n: Integer); overload; begin PrintLn('private'); end;
` + public, "var obj := new TExample; obj.Pick(1);", "public\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			engine, err := New(WithOutput(&output))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile("type TExample = class\n" + tc.methods + "end;\n" + tc.calls)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := engine.Run(program); err != nil {
				t.Fatal(err)
			}
			if got := output.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
