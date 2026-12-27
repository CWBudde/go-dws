package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackendReportCorpus(t *testing.T) {
	t.Chdir(t.TempDir())
	const folders = "Algorithms SimpleScripts ArrayPass AssociativePass BuildScripts InterfacesPass InnerClassesPass OverloadsPass HelpersPass LambdaPass PropertyExpressionsPass SetOfPass FunctionsMath FunctionsString FunctionsTime FunctionsVariant"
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
