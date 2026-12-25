package lower_test

import (
	"context"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
	"github.com/cwbudde/go-dws/internal/testutil/wasmexec"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestNativeJSONComparisonAndLength(t *testing.T) {
	// Compare serialized contents, including member order. Comparing a
	// container must leave it available for subsequent indexing.
	const objects = `var a := JSON.Parse('{"b":2,"1":null,"a":[true,"x"]}');
var b := JSON.Parse(' { "b" : 2, "1" : null, "a" : [true,"x"] } ');
var c := JSON.Parse('{"1":null,"b":2,"a":[true,"x"]}');
PrintLn(a=b); PrintLn(a<>b); PrintLn(a===b);
PrintLn(a=c); PrintLn(a<c); PrintLn(a>c); PrintLn(a<=b); PrintLn(b>=a);
PrintLn(a='{"b":2,"1":null,"a":[true,"x"]}');
PrintLn('{"b":2,"1":null,"a":[true,"x"]}'=a);
PrintLn(JSON.Parse('{}') = JSON.Parse('{}'));
PrintLn(JSON.Parse('{"toString":1,"__proto__":42}') = JSON.Parse('{"toString":1,"__proto__":42}'));
PrintLn(a.a[1]); PrintLn(a.b);`
	// Numeric elements still compare as part of the serialized text.
	const arrays = `var a:=JSON.Parse('[2]');
var b:=JSON.Parse('[2]');
var c:=JSON.Parse('[10]');
PrintLn(a = b); PrintLn(a <> b); PrintLn(a === b);
PrintLn(a = '[2]');
PrintLn(a < c); PrintLn(a <= b); PrintLn(c > b); PrintLn(c >= a);`
	const escaped = `PrintLn(JSON.Parse('["/"]') > JSON.Parse('["0"]'));
PrintLn(JSON.Parse('["🐧"]') < JSON.Parse('["z"]'));
PrintLn(JSON.Parse('[1.0000000000000002]') = JSON.Parse('[1]'));
PrintLn(JSON.Parse('[0.00001]') > JSON.Parse('[0.1]'));
PrintLn(JSON.Parse('["🐧"]') = '["\uD83D\uDC27"]');
PrintLn(JSON.Parse('{"🐧/":"\u000b"}') = '{"\uD83D\uDC27\/":"\u000B"}');
PrintLn(JSON.Parse('["\\/","\\u000a","\u0100","é"]'));
PrintLn(JSON.Parse('[0.00001,-0.0,1e100,1.0000000000000002,9223372036854775807]'));`
	const lengths = `var obj:= JSON.Parse('{"s":"🐧a","a":[true,null],"length":"custom"}');
PrintLn(obj.s.Length); PrintLn(VarType(obj.s.lENgth));
PrintLn(obj.a.Length); PrintLn(VarType(obj.a.Length));
PrintLn(obj.length); PrintLn(obj.a['length']);
PrintLn(Integer(obj.s.Length)+Integer(obj.a.Length));
PrintLn(VarType(JSON.Parse('[1]').Length));
PrintLn(VarType(JSON.Parse('""').Length));
PrintLn(JSON.Parse('[]').Length=0);
PrintLn(VarType(obj.length)); PrintLn(VarType(Length('ab')));`
	for _, tc := range []struct{ name, source, want string }{
		{"objects", objects, "True\nFalse\nTrue\nFalse\nFalse\nTrue\nTrue\nTrue\nTrue\nTrue\nTrue\nTrue\nx\n2\n"},
		{"arrays", arrays, "True\nFalse\nTrue\nTrue\nFalse\nTrue\nFalse\nFalse\n"},
		{"escapes", escaped, "True\nTrue\nTrue\nTrue\nTrue\nTrue\n[\"\\\\\\/\",\"\\\\u000a\",\"\\u0100\",\"é\"]\n[1E-5,0,1E100,1,9223372036854775807]\n"},
		{"lengths", lengths, "2\n5\n2\n5\ncustom\n\n4\n5\n5\nTrue\n8\n20\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Fatalf("evaluator output %q, want %q", result.Output, tc.want)
			}
			for _, target := range []backend.Target{jsexec.Target(), wasmexec.Target()} {
				t.Run(target.Name, func(t *testing.T) {
					checkJSONOutput(t, target, tc.source, tc.want)
				})
			}
		})
	}
}

func checkJSONOutput(t *testing.T, target backend.Target, source, want string) {
	t.Helper()
	dir := t.TempDir()
	m := verified(t, checked(t, source))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	p, err := target.Compile(ctx, m, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := p.Run(ctx, dir)
	if err != nil || got.Failure != nil || got.Output != want {
		t.Fatalf("output %q, failure %+v, error %v, want %q", got.Output, got.Failure, err, want)
	}
}
