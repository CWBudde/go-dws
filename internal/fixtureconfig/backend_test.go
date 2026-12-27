package fixtureconfig

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBackendExpected(t *testing.T) {
	stem := filepath.Join(t.TempDir(), "sample")
	write := func(ext, content string) {
		t.Helper()
		if err := os.WriteFile(stem+ext, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(target, category, want string, scored bool) {
		t.Helper()
		got, score, err := BackendExpected(target, category, stem+".pas")
		if err != nil || got != want || scored != score {
			t.Fatalf("%s/%s: got (%q, %t, %v), want (%q, %t, nil)", target, category, got, score, err, want, scored)
		}
	}
	write(".optimized.jstxt", "wrong")
	check("js", "SimpleScripts", "", true)
	check("js", "BuildScripts", "", true)
	check("js-dwscript", "BuildScripts", "", true)
	check("ir", "BuildScripts", "", false)
	write(".txt", "plain")
	check("js-dwscript", "SimpleScripts", "plain", true)
	check("js", "SimpleScripts", "plain", true)
	write(".jstxt", "")
	check("js", "SimpleScripts", "", true)
	write(".jstxt", "\xef\xbb\xbfjs")
	check("js", "SimpleScripts", "js", true)
	for _, target := range []string{"ir", "wasm", "llvm"} {
		check(target, "SimpleScripts", "plain", true)
	}
	if err := os.Mkdir(stem+"2.jstxt", 0700); err != nil {
		t.Fatal(err)
	}
	write("2.txt", "fallback")
	got, scored, err := BackendExpected("js-dwscript", "SimpleScripts", stem+"2.pas")
	if err != nil || !scored || got != "fallback" {
		t.Errorf("DWScript profile accessed a JS override: %q, scored %t, %v", got, scored, err)
	}
	if _, _, err := BackendExpected("js", "SimpleScripts", stem+"2.pas"); err == nil {
		t.Fatal("unreadable JS expectation silently fell back to plain text")
	}
}

func TestNormalizeOutput(t *testing.T) {
	for input, want := range map[string]string{
		"\r\n  a \t\r\n b\t\t \n  ": "a\n b",
		"\n\x00\t\r\nx\r":           "\x00\nx",
		"one\n\ntwo":                "one\n\ntwo",
		"  \t\n":                    "",
	} {
		if got := NormalizeOutput(input); got != want {
			t.Errorf("NormalizeOutput(%q) = %q, want %q", input, got, want)
		}
	}
}
