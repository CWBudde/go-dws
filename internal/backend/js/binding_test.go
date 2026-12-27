package js_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEmit_UnitBindings(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"FlatUnit": `unit FlatUnit; var Count:=42;
 function ReadCount:Integer; begin Result:=Count end;`,
		"Base": `unit Base; interface var Value:=20; var Pi:=20.0; implementation end.`,
		"Hub":  `unit namespace Hub; interface uses Base; implementation end.`,
		"PrivateStorage": `unit PrivateStorage; interface function F:Float; implementation
 function F:Float; begin Result:=Pi end; var Pi:=15.0; end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, src, want string }{
		{"namespace", `uses Hub; PrintLn(Pi); Value+=1; PrintLn(Value);`, "20\n21\n"},
		{"source order", `uses Base; PrintLn(Value); function Value: Integer; begin Result:=15 end; PrintLn(Value());`, "20\n15\n"},
		{"private", `uses PrivateStorage; PrintLn(F());`, "15\n"},
		{"sectionless", `uses FlatUnit; PrintLn(ReadCount());`, "42\n"},
		{"imported var argument", `uses Hub; procedure P(var n:Integer); begin n+=2 end; P(Value); PrintLn(Value);`, "22\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { execute(t, emit(t, checked(t, tc.src, dir)), ".js", tc.want, "") })
	}
}
