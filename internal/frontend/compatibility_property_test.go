package frontend

import (
	"os"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestDWScriptCompatibilityPropertyWrites(t *testing.T) {
	const fixture = "../../testdata/fixtures/FailureScripts/property_compound"
	text := func(ext string) string {
		t.Helper()
		data, err := os.ReadFile(fixture + ext)
		if err != nil {
			t.Fatal(err)
		}
		return strings.TrimSpace(strings.ReplaceAll(string(data), "\r\n", "\n"))
	}
	const msg = "Syntax Error: Cannot use combined assignment on property "
	const common = `type T = class
 F: Integer;
 property P: Integer read F write F;
 function ReadAt(i: Integer): Integer; begin Result:=F+i end;
 procedure WriteAt(i, v: Integer); begin F:=v-i end;
 property Items[i: Integer]: Integer read ReadAt write WriteAt; default;
end;
var obj: T;
`
	for _, tc := range []struct{ name, source, want string }{
		{"fixture", text(".pas"), text(".txt")},
		{"named", common + "obj.P -= 1;", msg + "[line: 9, column: 7]"},
		{"default", common + "obj[1] *= 2;", msg + "[line: 9, column: 8]"},
		{"implicit", `type T = class
 F: Integer;
 property P: Integer read F write F;
 procedure Bump; begin P += 1 end;
end;`, msg + "[line: 4, column: 26]"},
		{"record", `type R = record F: Integer; property P: Integer read F write F; end;
var obj: R;
obj.P += 1;`, msg + "[line: 3, column: 7]"},
		{"default record", `type R = record
 F: Integer;
 function ReadAt(i: Integer): Integer; begin Result:=F+i end;
 procedure WriteAt(i, v: Integer); begin F:=v-i end;
 property Items[i: Integer]: Integer read ReadAt write WriteAt; default;
end;
var obj: R;
obj[1] += 1;`, msg + "[line: 8, column: 8]"},
		{"array returned by property", `type TData = array of Integer;
type T = class
 F: TData;
 property Data: TData read F;
end;
var obj: T;
obj.Data[1] += 1;`, ""},
		{"interface", `type I = interface
 function Get: Integer;
 procedure Put(v: Integer);
 property P: Integer read Get write Put;
end;
var obj: I;
obj.P += 1;`, msg + "[line: 7, column: 7]"},
		{"indexed interface", `type I = interface
 function Get(i: Integer): Integer;
 procedure Put(i,v: Integer);
 property P[i: Integer]: Integer read Get write Put;
end;
var obj: I;
obj.P[2] += 1;`, msg + "[line: 7, column: 10]"},
		{"field and array", common + `var a: array of Integer;
obj.P := obj.P + 1;
obj.Items[2] := 3;
obj.F += 4;
a[0] += 5;`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, strict := range []bool{false, true} {
				result := CompileWithOptions(tc.source, Options{DWScriptCompatibility: strict, HintsLevel: semantic.HintsLevelPedantic})
				want := ""
				if strict {
					want = tc.want
				}
				if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want {
					t.Errorf("compatibility=%t: got %q, want %q", strict, got, want)
				}
			}
		})
	}
}

func TestDWScriptCompatibilityPropertyWriteOnly(t *testing.T) {
	const source = `type T = class
 F: Float;
 property P: Float write F;
end;
var obj: T;
obj.P /= 2;`
	result := CompileWithOptions(source, Options{DWScriptCompatibility: true})
	const want = "Syntax Error: Cannot use combined assignment on property [line: 6, column: 7]"
	if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
