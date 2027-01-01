package main

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestCompileJSOptions(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "program.dws", `
{$ifdef JS_CODEGEN}Unknown;{$endif}
{$ifdef INLINE_MAGICS}Unknown;{$endif}
procedure Never; begin Print('dead-routine'); end;
procedure Active; begin PrintLn(12346-5); PrintLn(HexToInt('FF')); end;
Active;`)
	artifact := filepath.Join(dir, "program.mjs")
	compile := func(flags ...string) []byte {
		t.Helper()
		args := []string{"compile", "--target=js", path, "-o", artifact}
		if stderr := checkCompileCLI(t, 0, "Compiled "+path+" -> "+artifact+"\n", append(args, flags...)...); stderr != "" {
			t.Fatalf("unexpected compiler diagnostic: %s", stderr)
		}
		checkNodeOutput(t, "12341\n255\n", artifact)
		data, err := os.ReadFile(artifact)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	flags := []string{"--js-optimize", "--js-inline-magics", "--js-smart-link", "--js-obfuscate"}
	plain := compile()
	if !bytes.Equal(plain, compile("--js-optimize=false", "--js-inline-magics=false", "--js-smart-link=false", "--js-obfuscate=false")) {
		t.Fatal("disabled flags changed default bytes")
	}
	for _, tc := range []struct {
		name  string
		flags []string
	}{
		{"default", nil}, {"all", flags},
		{"optimize", flags[:1]}, {"inline", flags[1:2]}, {"link", flags[2:3]}, {"rename", flags[3:]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := compile(tc.flags...)
			for _, check := range []struct {
				flag, marker     string
				presentByDefault bool
			}{
				{"--js-optimize", "12341n", false},
				{"--js-inline-magics", "BigInt(parseInt(", false},
				{"--js-smart-link", "dead-routine", true},
				{"--js-obfuscate", "fn_Active", true},
			} {
				want := check.presentByDefault != slices.Contains(tc.flags, check.flag)
				if bytes.Contains(source, []byte(check.marker)) != want {
					t.Errorf("%s presence of %q, want %t", check.flag, check.marker, want)
				}
			}
		})
	}
}

func TestCompileJSInvalidOptions(t *testing.T) {
	dir := t.TempDir()
	path := writeCompileFile(t, dir, "input.dws", "PrintLn(42);")
	out := writeCompileFile(t, dir, "out.js", "keep")
	for _, tc := range []struct{ target, flag string }{
		{"bytecode", "--js-smart-link"},
		{"ir", "--js-optimize"},
		{"wasm", "--js-obfuscate"},
		{"llvm", "--js-inline-magics=false"},
	} {
		stderr := checkCompileCLI(t, 1, "", "compile", "--target", tc.target, tc.flag, "-o", out, path)
		name, _, _ := strings.Cut(tc.flag, "=")
		if !strings.Contains(stderr, name+" requires --target js") {
			t.Errorf("%s %s: %s", tc.target, name, stderr)
		}
	}
	// The oversized layout remains reachable after linking. Its rejection
	// happens in the JS generator, after successful analysis and lowering.
	path = writeCompileFile(t, dir, "large.dws", "var a:array[0..4294967295] of Integer; a[0]:=41; PrintLn(a[0]+1);")
	stderr := checkCompileCLI(t, 1, "", "compile", "--target=js", "--js-smart-link", "--js-obfuscate", "-o", out, path)
	if !strings.Contains(stderr, "static array length 4294967296") {
		t.Errorf("missing layout rejection: %s", stderr)
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "keep" {
		t.Errorf("existing output changed: %q, %v", data, err)
	}
	checkDirEntries(t, dir, "input.dws", "large.dws", "out.js")
}
