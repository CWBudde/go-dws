package lower_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func TestLower_LibraryErrorsJS(t *testing.T) {
	for _, file := range []string{"FunctionsTime/iso8601.errors", "SimpleScripts/format_incorrect_params"} {
		t.Run(file, func(t *testing.T) {
			path := filepath.Join("..", "..", "testdata", "fixtures", file)
			src, err := os.ReadFile(path + ".pas")
			if err != nil {
				t.Fatal(err)
			}
			expected, err := os.ReadFile(path + ".jstxt")
			if err != nil {
				t.Fatal(err)
			}
			want := strings.TrimRight(strings.ReplaceAll(string(expected), "\r\n", "\n"), "\n") + "\n"
			runUnitJS(t, checked(t, string(src)), want, "")
		})
	}
}

func TestLower_IgnoredCheckedConversions(t *testing.T) {
	const src = `var s:='z';
try StrToInt(s) except on e:Exception do PrintLn(e.Message.Replace('z','?').Contains('?')) end;
try Chr(-1) except PrintLn('caught') end;`
	runUnitJS(t, checked(t, src), "True\ncaught\n", "")
}

func TestLower_FormatArrayArgument(t *testing.T) {
	const src = `var a:array of Integer:=[1,2];
PrintLn(Format('%d %s', [3,a]));`
	runUnitJS(t, checked(t, src), "3 1,2\n", "")
}

func TestLower_Library(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"time", `FormatSettings.Zone:=DateTimeZone.Local; var dt:=EncodeDate(2025,2,7);
 var y,m,d:Integer; DecodeDate(dt,y,m,d); PrintLn(FormatDateTime(FormatSettings.ShortDateFormat,dt,DateTimeZone.UTC));`, []string{"formatsettings.setzone", "formatsettings.shortdateformat", "decode.year", "formatdatetime"}},
		{"variant", `var v:Variant:=1; v:=v+2; PrintLn(VarType(v)=varInt64); PrintLn(VarIsNumeric(v)); VarClear(v); PrintLn(VarIsEmpty(v));`, []string{"variant.add", "vartype", "varisnumeric", "varisempty"}},
		{"contains", `var a:array of Float:=[2.5, 1]; PrintLn(a.Contains(1)); PrintLn(1.0 in a);`, []string{"array.contains", "convert"}},
		{"concat", `var a:array of Integer:=[1]; a:=a+[2,3]; PrintLn(a.Length);`, []string{"array.concat"}},
		{"matrix", `var a:=new Integer[3,4]; a[1,2]:=7; PrintLn(a[1,2]);`, []string{"array", "phi", "index"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := verified(t, checked(t, tc.src))
			dump := ir.Dump(m)
			for _, part := range tc.want {
				if !strings.Contains(dump, part) {
					t.Errorf("missing %q in %s", part, dump)
				}
			}
		})
	}
}
