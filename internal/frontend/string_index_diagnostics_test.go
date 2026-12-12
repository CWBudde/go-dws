package frontend

import "testing"

func TestCompile_StringIndexDiagnostics(t *testing.T) {
	for _, name := range []string{"string_get", "record_string_field"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestCompile_StringIndexWritableStorage(t *testing.T) {
	assertDiagnostics(t, `type TData = record s: String end;
var r: TData;
r.s := 'abc';
var i: Variant := 2;
var c := r.s[i];
r.s[1] := c;
c[1] := 'd';`, "writable.pas", nil)
}
