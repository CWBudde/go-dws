package wasm

import "testing"

func TestEmit_NativeVariant(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"interfaces", `procedure Show(v: Variant); begin PrintLn(v); PrintLn(VarToStr(v)); PrintLn(VarIsNull(v)) end;
 type T=class(IInterface) end;
 var i:IInterface; Show(i); i:=new T; Show(i); Show(Null);`, "nil\nnil\nFalse\nTInterfaceSymbol\nTInterfaceSymbol\nFalse\nNull\n\nTrue\n"},
		{"JSON", `procedure Show(v: Variant); begin PrintLn(v); PrintLn(VarIsNull(v)); PrintLn(VarIsClear(v)); end;
 Show(JSON.Parse('null')); Show(JSON.Parse('[null]')[0]); Show(JSON.Parse('[]')[0]); Show(JSON.Parse('{"b":false}').b);`,
			"null\nTrue\nFalse\nnull\nTrue\nFalse\n\nFalse\nTrue\nFalse\nFalse\nFalse\n"},
		{"nested", `PrintLn(JSON.Parse('[9007199254740993,null,{"a":"b"}]')); PrintLn(JSON.Parse('[9007199254740993]')[0]);`,
			"[9007199254740993,null,{\"a\":\"b\"}]\n9007199254740993\n"},
		{"malformed", `try PrintLn(JSON.Parse('{"x":')) except PrintLn('caught') end;`, "caught\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runScript(t, tc.src)
			if got.Output != tc.want || got.Failure != nil {
				t.Fatalf("got %q, error %+v, want %q", got.Output, got.Failure, tc.want)
			}
		})
	}
}

func TestEmit_NativeJSONMembers(t *testing.T) {
	const src = `
var a:=JSON.Parse('{"b":12,"1":"hi","0":"zero","t":2,"b":44}');
PrintLn(a);
PrintLn(a[0]);
PrintLn(a[1]);
PrintLn(a['1']);
var v := JSON.Parse('{"toString":1,"a":["a","b","c"],"t":"toto","length":"custom"}');
PrintLn(String(v)); PrintLn(v.a.Length); PrintLn(v.t.length);
PrintLn(v.length); PrintLn(v.a['length']);
PrintLn(String(JSON.Parse('null'))); PrintLn(String(v.a));
PrintLn(VarType(v.t)); PrintLn(VarType(v.toString));
PrintLn(VarType(JSON.Parse('4611686018427387905')));
PrintLn(JSON.Parse('9223372036854775807')=JSON.Parse('9223372036854775806'));
`
	const want = `{"1":"hi","0":"zero","t":2,"b":44}
hi
zero
hi
{"toString":1,"a":["a","b","c"],"t":"toto","length":"custom"}
3
4
custom

null
["a","b","c"]
8
5
5
False
`
	got := runScript(t, src)
	if got.Output != want || got.Failure != nil {
		t.Fatalf("got %q, error %+v, want %q", got.Output, got.Failure, want)
	}
}
