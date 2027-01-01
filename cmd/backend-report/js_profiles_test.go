package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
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

func TestJavaScriptExpectationPopulation(t *testing.T) {
	if strings.Join(codegenCorpus, " ") != folders {
		t.Fatalf("changed upstream folders: %v", codegenCorpus)
	}
	for _, p := range fixtureconfig.JavaScriptProfiles() {
		t.Run(p.Name, func(t *testing.T) {
			inv := jsInventory{counts: make(map[string]int)}
			for _, category := range codegenCorpus {
				inv.addFolder(t, category, p)
			}

			const removed = "ArrayPass/array_element_var.pas ArrayPass/array_element_var2.pas ArrayPass/array_element_var3.pas"
			if inv.drivers != 975 || inv.build != 51 || strings.Join(inv.excluded, " ") != removed {
				t.Fatalf("drivers=%d BuildScripts=%d excluded=%v", inv.drivers, inv.build, inv.excluded)
			}
			overrides := 0
			if p.Optimize {
				overrides = 1
			}
			if inv.counts[".optimized.jstxt"] != overrides || inv.counts[".jstxt"] != 62-overrides || inv.counts[".txt"] != 892 || inv.counts[""] != 21 {
				t.Fatalf("expectations: %v", inv.counts)
			}
		})
	}
}

type jsInventory struct {
	counts         map[string]int
	excluded       []string
	drivers, build int
}

func (inv *jsInventory) addFolder(t *testing.T, category string, p fixtureconfig.JavaScriptProfile) {
	t.Helper()
	dir := filepath.Join("..", "..", "testdata", "fixtures", category)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !fixtureconfig.JavaScriptDriver(category, name) {
			if filepath.Ext(name) == ".pas" && category != "BuildScripts" {
				inv.excluded = append(inv.excluded, category+"/"+name)
			}
			continue
		}
		inv.drivers++
		if category == "BuildScripts" {
			inv.build++
			if filepath.Ext(name) != ".dws" {
				t.Fatalf("unit scored as driver: %s", name)
			}
		}
		text, suffix, err := p.Expected(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		inv.counts[suffix]++
		checkJSExpectation(t, category+"/"+name, text, suffix, p.Optimize)
	}
}

func checkJSExpectation(t *testing.T, driver, text, suffix string, optimized bool) {
	t.Helper()
	switch driver {
	case "SimpleScripts/compare_ints_table.pas":
		if strings.Contains(text, "**** -4294967296, 0 : <>,<,<=,") != optimized || !strings.HasSuffix(suffix, ".jstxt") {
			t.Fatalf("wrong comparison table: %q, %q", suffix, text)
		}
	case "SimpleScripts/ignore_result.pas":
		if suffix != ".jstxt" || text != "" {
			t.Fatalf("lost empty override: %q, %q", suffix, text)
		}
	}
}

func TestDefaultJSReportBindsASM(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := filepath.Join("testdata", "fixtures", "SimpleScripts")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	for name, contents := range map[string]string{
		"bound.pas": "{$ifdef JS_CODEGEN}var i:=1; asm @i++; end; PrintLn(i);{$endif}",
		"bound.txt": "2\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out, diag bytes.Buffer
	if status := run(t.Context(), []string{"--target", "js", "--list-fails"}, &out, &diag); status != 0 ||
		!strings.Contains(out.String(), "Passing executions 1") {
		t.Fatalf("status=%d stdout=%s stderr=%s", status, out.String(), diag.String())
	}
}
