package evaluator_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestEngineDottedUnitReceiver(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"Tools":           "unit Tools; function Number: Integer; begin Result := 1; end;",
		"Tools.More":      "unit Tools.More; function Number: Integer; begin Result := 2; end;",
		"Tools.More.Deep": "unit Tools.More.Deep; function LabelText: String; begin Result := 'value'; end; function Add(n: Integer): Integer; begin Result := n + 3; end;",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, want, failure string }{
		{"longest prefix", "PrintLn(Tools.Number); PrintLn(tOOls.mORE.Number); PrintLn(Tools.More.Deep.Add(3));", "1\n2\n6\n", ""},
		{"assignment", "var n: Integer := Tools.More.Number; PrintLn(n);", "2\n", ""},
		{"string operands", "PrintLn('>'+LabelText); PrintLn(Tools.More.Deep.LabelText+'!');", ">value\nvalue!\n", ""},
		{"explicit", "PrintLn(Tools.More.Number());", "2\n", ""},
		{"local receiver", `type TMore = record Number: Integer; end;
type TTools = record More: TMore; end;
procedure Show(Tools: TTools); begin PrintLn(Tools.More.Number); end;
var local: TTools; local.More.Number := 42; Show(local);`, "42\n", ""},
		{"missing member", "PrintLn(Tools.More.Absent);", "", `Unknown name "Tools.More.Absent"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			engine, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithOutput(&output))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile("uses Tools, Tools.More, Tools.More.Deep;\n" + tc.source)
			if tc.failure != "" {
				if err == nil || !strings.Contains(err.Error(), tc.failure) {
					t.Fatalf("want %q, got %v", tc.failure, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil || !result.Success || output.String() != tc.want {
				t.Fatalf("run=%+v err=%v output=%q, want %q", result, err, output.String(), tc.want)
			}
		})
	}
}
