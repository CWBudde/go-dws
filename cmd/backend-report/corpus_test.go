package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const folders = "Algorithms SimpleScripts ArrayPass AssociativePass BuildScripts InterfacesPass InnerClassesPass OverloadsPass HelpersPass LambdaPass PropertyExpressionsPass SetOfPass FunctionsMath FunctionsString FunctionsTime FunctionsVariant"

func TestBackendReportCorpus(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, name := range strings.Fields(folders) {
		dir := filepath.Join("testdata", "fixtures", name)
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		ext := ".pas"
		if name == "BuildScripts" {
			ext = ".dws"
		}
		if err := os.WriteFile(filepath.Join(dir, "bad"+ext), []byte("PrintLn(bad);"), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "bad.txt"), []byte("Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, args := range [][]string{{"--corpus", "--category", "SimpleScripts"}, {"--corpus", "--print-floor"}} {
		var out bytes.Buffer
		if code := run(t.Context(), args, &out, &out); code != 2 {
			t.Errorf("%v returned %d, want usage", args, code)
		}
	}
	var out bytes.Buffer
	if code := run(t.Context(), []string{"--target", "js", "--corpus"}, &out, &out); code != 0 {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	if strings.Count(out.String(), "Matching compiler diagnostics 1\n") != 16 {
		t.Fatalf("wrong corpus scores: %s", out.String())
	}
	for _, name := range strings.Fields(folders) {
		if strings.Count(out.String(), "js/"+name+"   Total 1   Pass 1   Fail 0   Skip 0   100%") != 1 {
			t.Errorf("wrong report for %s", name)
		}
	}
}

func TestWasmCorpusCheck(t *testing.T) {
	t.Chdir(t.TempDir())
	write := func(dir, file, text string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range strings.Fields(folders) {
		dir := filepath.Join("testdata", "fixtures", name)
		stem := "array_element_var"
		source := stem + ".pas"
		want := `Syntax Error: Unknown name "bad" [line: 1, column: 9]`
		if name == "BuildScripts" {
			source = stem + ".dws"
			want = "Errors >>>>\n" + want
			write(dir, "skip.dws", "PrintLn(42);")
		}
		write(dir, source, "PrintLn(bad);")
		write(dir, stem+".txt", want)
		write(dir, stem+".jstxt", "wrong")
		floor := fmt.Sprintf(`{"target":"wasm","category":%q,"scored":1,"passed":[],"diagnostics":[%q]}`, name, source)
		write(filepath.Join("testdata", "backend", "wasm"), name+".json", floor)
	}
	args := []string{"--target", "wasm", "--corpus", "--check"}
	var out bytes.Buffer
	if code := run(t.Context(), args, &out, &out); code != 0 {
		t.Fatalf("exit %d: %s", code, out.String())
	}
	for _, name := range strings.Fields(folders) {
		counts := "Total 1   Pass 1   Fail 0   Skip 0   100%"
		if name == "BuildScripts" {
			counts = "Total 2   Pass 1   Fail 0   Skip 1   100%"
		}
		if strings.Count(out.String(), "wasm/"+name+"   "+counts) != 1 {
			t.Errorf("wrong report for %s: %s", name, out.String())
		}
	}

	// One new failure leaves all named passes intact and the aggregate above
	// 90%, but the first folder must fail and later folders must still run.
	write(filepath.Join("testdata", "fixtures", "Algorithms"), "extra.pas", "PrintLn(bad);")
	out.Reset()
	if code := run(t.Context(), args, &out, &out); code != 1 ||
		!strings.Contains(out.String(), "Algorithms.json") || !strings.Contains(out.String(), "90%") ||
		!strings.Contains(out.String(), "wasm/FunctionsVariant") {
		t.Fatalf("exit %d: %s", code, out.String())
	}
}
