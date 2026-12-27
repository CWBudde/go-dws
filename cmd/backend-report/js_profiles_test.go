package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJavaScriptFixtureProfiles(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join("testdata", "fixtures", "BuildScripts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}

	// A mismatched override must never suppress observable cleanup.
	write("release.dws", `
type TLease = class(IInterface)
  destructor Destroy; override; begin PrintLn('released'); end;
end;
var lease: IInterface := new TLease;
PrintLn('before');
lease := nil;
PrintLn('after');`)
	const released = "before\nreleased\nafter\n"
	const omitted = "before\nafter\n"
	write("release.txt", released)
	write("release.jstxt", omitted)

	// A later predicate, the driver name and the presence or contents of an
	// override must all be irrelevant to the preceding Print.
	write("JS_JSON.pas", `unit JS_JSON;
type JJSON = class external
  function Parse(s: String): Variant; external 'parse';
end;
function JSON: JJSON; external 'JSON' property;`)
	const probe = `
{$ifdef JS_CODEGEN}uses JS_JSON;{$endif}
procedure Show(item: Variant);
begin
  Print(item);
  PrintLn(%s(item));
end;
type TMarker = class(IInterface) end;
var marker: IInterface;
Show(marker);
marker := new TMarker;
Show(marker);
Show(JSON.Parse('null'));`
	const dw = "nilFalse\nTInterfaceSymbolFalse\nnullFalse\n"
	const js = "NullFalse\n[]False\nNullFalse\n"
	write("first.dws", fmt.Sprintf(probe, "VarIsNumeric"))
	write("first.txt", dw)
	write("first.jstxt", js)
	write("second.dws", fmt.Sprintf(probe, "VarIsArray"))
	write("second.txt", dw)
	write("renamed.dws", fmt.Sprintf(probe, "VarIsNumeric"))
	write("renamed.txt", js)
	write("renamed.jstxt", dw)

	// Both profiles define CONDITION, but only UJSCodeGen runs BuildScripts
	// with pedantic hints. The missing .txt requires exact silence.
	write("quiet.dws", `var Flag := 1;
if flag = 0 then PrintLn(0);
{$ifndef CONDITION}bad();{$endif}`)
	write("quiet.jstxt", `Errors >>>>
Hint: "flag" does not match case of declaration ("Flag") [line: 2, column: 4]
Result >>>>
`)
	write("noise.dws", "PrintLn(' ');")
	write("noise.jstxt", " \n")
	write("partial.dws", "Print('tail');")
	write("partial.txt", "tail\n")
	write("bad.dws", "PrintLn(bad);")
	write("bad.txt", "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\n")
	for _, name := range []string{"unit.pas", "array_element_var.dws", "array_element_var2.dws", "array_element_var3.dws"} {
		write(name, "bad();")
	}

	type mismatch struct{ name, want, got string }
	for _, tc := range []struct {
		target   string
		failures []mismatch
	}{
		{"js", []mismatch{
			{"release", omitted, released},
			{"second", dw, js},
			{"renamed", dw, js},
			{"partial", "tail\n", "tail"},
		}},
		{"js-dwscript", []mismatch{
			{"noise", "", " \n"},
			{"renamed", js, dw},
			{"partial", "tail\n", "tail"},
		}},
	} {
		t.Run(tc.target, func(t *testing.T) {
			var out bytes.Buffer
			args := []string{"--target", tc.target, "--category", "BuildScripts", "--list-fails"}
			if code := run(t.Context(), args, &out, &out); code != 0 {
				t.Fatalf("exit %d: %s", code, out.String())
			}
			n := len(tc.failures)
			header := fmt.Sprintf("%s/BuildScripts   Total 8   Pass %d   Fail %d   Skip 0", tc.target, 8-n, n)
			if !strings.HasPrefix(out.String(), header) || !strings.Contains(out.String(), "Matching compiler diagnostics 1\n") {
				t.Fatalf("unexpected report: %s", out.String())
			}
			for _, failure := range tc.failures {
				line := fmt.Sprintf("BuildScripts/%s.dws [output] expected %q, got %q\n", failure.name, failure.want, failure.got)
				if !strings.Contains(out.String(), line) {
					t.Errorf("missing %s in %s", line, out.String())
				}
			}

			// A missing Node executable must invalidate the measurement.
			t.Setenv("PATH", t.TempDir())
			out.Reset()
			if code := run(t.Context(), args, &out, &out); code != 2 || !strings.Contains(out.String(), "Node.js") {
				t.Fatalf("without Node, exit %d: %s", code, out.String())
			}
		})
	}
}
