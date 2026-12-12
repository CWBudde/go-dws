package cmd

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestRun_SymbolDictionaryDiagnostics(t *testing.T) {
	for _, enabled := range []bool{true, false} {
		out, err := captureRun(t, "procedure P; var Unused: Integer; begin end; P; PrintLn('ran');", nil, func() {
			hintsLevel = "pedantic"
			testEnvelope = true
			symbolDictionaryDiagnostics = enabled
		})
		if err != nil {
			t.Fatalf("run: %v: %s", err, out)
		}
		if strings.Contains(out, `Variable "Unused"`) != enabled {
			t.Errorf("enabled=%v: %s", enabled, out)
		}
		if strings.Contains(out, "Errors >>>>") != enabled || !strings.Contains(out, "ran") {
			t.Errorf("enabled=%v: envelope/output %s", enabled, out)
		}
	}
}

func TestRun_PlainDiagnosticsAreWireFormat(t *testing.T) {
	out, err := captureRun(t, "var x: Integer := 'hello';", nil, func() { diagnosticsMode = "plain" })
	if err == nil {
		t.Fatal("expected a compile failure")
	}
	if strings.Contains(out, "\x1b[") || strings.Contains(out, "Compilation failed") {
		t.Fatalf("plain mode must not decorate: %q", out)
	}
	if !regexp.MustCompile(`(?m)^Syntax Error: .* \[line: 1, column: \d+\]$`).MatchString(out) {
		t.Fatalf("expected wire format, got %q", out)
	}
}

func TestRun_PlainRuntimeError(t *testing.T) {
	out, err := captureRun(t, "var a := 1 div 0;", nil, func() { diagnosticsMode = "plain" })
	if err == nil {
		t.Fatal("expected a runtime failure")
	}
	// The message text itself is pinned by the div_by_zero_int fixture; here only the wire shape
	// matters: one line, "Runtime Error: " prefix, bracketed position, no "ERROR:" noise.
	line := strings.TrimSpace(out)
	if strings.Count(line, "\n") != 0 || !strings.HasPrefix(line, "Runtime Error: ") ||
		strings.Contains(line, "ERROR:") || !strings.HasSuffix(line, "[line: 1, column: 12]") {
		t.Fatalf("got %q", out)
	}
}

func TestRun_PrettyHonorsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out, _ := captureRun(t, "var x: Integer := 'hello';", nil, func() { diagnosticsMode = "pretty" })
	if strings.Contains(out, "\x1b[") {
		t.Fatalf("NO_COLOR ignored: %q", out)
	}
	if !strings.Contains(out, "Error in <eval>:1:1") {
		t.Fatalf("expected the pretty block, got %q", out)
	}
}

func TestRun_RejectsUnknownDiagnosticsMode(t *testing.T) {
	_, err := captureRun(t, "PrintLn(1);", nil, func() { diagnosticsMode = "fancy" })
	if err == nil || !strings.Contains(err.Error(), "--diagnostics") {
		t.Fatalf("expected a flag validation error, got %v", err)
	}
}

func TestRun_CompileOnly(t *testing.T) {
	// Hints only: plain compile-only prints them flat (like DWScript's Msgs.AsInfo) and
	// does not execute the program.
	out, err := captureRun(t, "procedure P; var b: Integer; begin PrintLn('ran'); end; P;", nil, func() {
		compileOnly = true
		diagnosticsMode = "plain"
		hintsLevel = "pedantic"
		testEnvelope = true // ignored: compile-only never frames
	})
	if err != nil {
		t.Fatalf("hints are not failures: %v\n%s", err, out)
	}
	if want := "Hint: Variable \"b\" declared but not used [line: 1, column: 18]\n"; out != want {
		t.Fatalf("got %q, want %q", out, want)
	}
	// Errors: printed flat, ErrSilent returned, nothing executed.
	out, err = captureRun(t, "var x: Integer := 'hello'; PrintLn('ran');", nil, func() {
		compileOnly = true
		diagnosticsMode = "plain"
	})
	if err == nil || strings.Contains(out, "ran") || !strings.HasPrefix(out, "Syntax Error:") {
		t.Fatalf("err=%v out=%q", err, out)
	}
	// Clean program: no output at all.
	out, err = captureRun(t, "PrintLn('ran');", nil, func() { compileOnly = true; diagnosticsMode = "plain" })
	if err != nil || out != "" {
		t.Fatalf("err=%v out=%q", err, out)
	}
}

func TestRun_CompileOnlyImpliesPlain(t *testing.T) {
	// The documented invocation `run --compile-only --hints pedantic` must produce the
	// flat wire format even though --diagnostics was left at its pretty default.
	out, err := captureRun(t, "var x: Integer := 'hello';", nil, func() {
		compileOnly = true
		diagnosticsMode = "pretty"
	})
	if err == nil {
		t.Fatal("expected a compile failure")
	}
	if strings.Contains(out, "\x1b[") || strings.Contains(out, " | ") {
		t.Fatalf("compile-only must not decorate diagnostics: %q", out)
	}
	if !regexp.MustCompile(`(?m)^Syntax Error: .* \[line: 1, column: \d+\]$`).MatchString(out) {
		t.Fatalf("expected wire format, got %q", out)
	}
}

// TestRun_FatalDirectiveSuppressesTruncationErrors covers {$FATAL} inside an unfinished
// construct. The directive ends tokenization wherever it appears, so the enclosing block
// looks unterminated to the parser; DWScript reports only the fatal, not the follow-on
// "end expected" noise the truncation causes.
func TestRun_FatalDirectiveSuppressesTruncationErrors(t *testing.T) {
	src := "procedure Foo;\nbegin\n   PrintLn('x');\n   {$FATAL 'stop here'}\n"
	out, err := captureRun(t, src, nil, func() { diagnosticsMode = "plain"; compileOnly = true })
	if err == nil {
		t.Fatal("expected a compile failure")
	}

	got := strings.TrimSpace(out)
	if want := "Compile Error: stop here [line: 4, column: 6]"; got != want {
		t.Fatalf("got %q, want exactly %q", got, want)
	}
}

// TestRun_FatalDirectiveKeepsEarlierErrors is the counterpart: a real syntax error before
// the fatal is still the source's own defect and must survive.
func TestRun_FatalDirectiveKeepsEarlierErrors(t *testing.T) {
	src := "var x: Integer\nPrintLn('missing semicolon above');\n{$FATAL 'stop'}\n"
	out, err := captureRun(t, src, nil, func() { diagnosticsMode = "plain"; compileOnly = true })
	if err == nil {
		t.Fatal("expected a compile failure")
	}

	// Anchored at the token found instead of the semicolon, as upstream does
	// (FTok.HotPos at every CPE_SemiExpected site in dwsCompiler.pas).
	if !strings.Contains(out, `";" expected [line: 2, column: 1]`) {
		t.Fatalf("earlier syntax error was suppressed: %q", out)
	}
	if !strings.Contains(out, "Compile Error: stop [line: 3, column: 3]") {
		t.Fatalf("fatal message missing: %q", out)
	}
}

func TestRun_CompileOnlyUnitSourceLocation(t *testing.T) {
	for _, suite := range []string{"OverloadsFail", "OverloadsPass"} {
		t.Run(suite, func(t *testing.T) {
			base := filepath.Join("..", "..", "..", "testdata", "fixtures", suite, "forwards_unit")
			want, err := os.ReadFile(base + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			out, err := captureRun(t, "", []string{base + ".pas"}, func() {
				compileOnly = suite == "OverloadsFail"
				testEnvelope = !compileOnly
				hintsLevel = "pedantic"
			})
			if (err != nil) != compileOnly || strings.TrimSpace(out) != strings.TrimSpace(strings.ReplaceAll(string(want), "\r\n", "\n")) {
				t.Fatalf("error %v, got %q, want %q", err, out, want)
			}
		})
	}
}

func TestRun_CompileOnlyResolvesRelativeFiles(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"main.pas":  "unit Different; interface uses Other; {$I 'api.inc'} implementation end.",
		"Other.pas": "unit Other; interface const Number = 42; implementation end.",
		"api.inc":   "const Answer = Number;",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := captureRun(t, "", []string{filepath.Join(dir, "main.pas")}, func() { compileOnly = true })
	if err != nil || out != "" {
		t.Fatalf("error %v, output %q", err, out)
	}
}
