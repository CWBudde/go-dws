package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// captureRun executes runScript with the run flags reset to their defaults, applies
// configure, and returns the combined stdout+stderr text plus the returned error.
// Inline source is passed through -e unless configure sets evalExpr = "" and provides args.
func captureRun(t *testing.T, source string, args []string, configure func()) (string, error) {
	t.Helper()
	savedHost, savedClock := memoryTestHost, testClock
	memoryTestHost, testClock = false, false
	t.Cleanup(func() { memoryTestHost, testClock = savedHost, savedClock })
	saved := struct {
		evalExpr                    string
		hintsLevel                  string
		diagnosticsMode             string
		searchPaths                 []string
		maxRecursion                int
		dumpAST                     bool
		trace                       bool
		typeCheck                   bool
		showUnits                   bool
		bytecode                    bool
		testEnvelope                bool
		compileOnly                 bool
		symbolDictionaryDiagnostics bool
		verbose                     bool
		silenceUsage                bool
	}{
		evalExpr: evalExpr, hintsLevel: hintsLevel, diagnosticsMode: diagnosticsMode,
		searchPaths: unitSearchPaths, maxRecursion: maxRecursion,
		dumpAST: dumpAST, trace: trace, typeCheck: typeCheck, showUnits: showUnits,
		bytecode: bytecodeMode, testEnvelope: testEnvelope, compileOnly: compileOnly,
		symbolDictionaryDiagnostics: symbolDictionaryDiagnostics,
		verbose:                     verbose, silenceUsage: runCmd.SilenceUsage,
	}
	t.Cleanup(func() {
		evalExpr, hintsLevel, diagnosticsMode = saved.evalExpr, saved.hintsLevel, saved.diagnosticsMode
		dumpAST, trace, typeCheck, showUnits, bytecodeMode = saved.dumpAST, saved.trace, saved.typeCheck, saved.showUnits, saved.bytecode
		testEnvelope, compileOnly, maxRecursion, unitSearchPaths = saved.testEnvelope, saved.compileOnly, saved.maxRecursion, saved.searchPaths
		verbose, runCmd.SilenceUsage = saved.verbose, saved.silenceUsage
		symbolDictionaryDiagnostics = saved.symbolDictionaryDiagnostics
	})
	evalExpr, hintsLevel, diagnosticsMode = source, "off", "pretty"
	dumpAST, trace, typeCheck, showUnits, bytecodeMode, testEnvelope, compileOnly, verbose = false, false, true, false, false, false, false, false
	maxRecursion, unitSearchPaths = 1024, nil
	symbolDictionaryDiagnostics = true
	if configure != nil {
		configure()
	}

	oldStdout, oldStderr := os.Stdout, os.Stderr
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout, os.Stderr = w, w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(r)
		done <- buf.String()
	}()
	// Restore the process streams even if runScript panics, so a failure here
	// cannot wedge the rest of the package's tests behind a dangling pipe.
	defer func() {
		os.Stdout, os.Stderr = oldStdout, oldStderr
	}()
	runErr := runScript(runCmd, args)
	_ = w.Close()
	os.Stdout, os.Stderr = oldStdout, oldStderr
	return <-done, runErr
}

// A recoverable parse error followed by a semantic error must report both, like the
// harness does (frontend keeps analyzing after non-blocking parse diagnostics).
func TestRun_ReportsParseAndSemanticDiagnosticsTogether(t *testing.T) {
	out, err := captureRun(t, "PrintLn(1 as String);\nwhile true PrintLn(1);", nil, nil)
	if err == nil {
		t.Fatal("expected a compile failure")
	}
	if !strings.Contains(out, "Cannot cast") || !strings.Contains(out, "DO expected") {
		t.Fatalf("expected both diagnostics, got:\n%s", out)
	}
}

// --hints off must actually disable hints.
func TestRun_HintsOffSuppressesHints(t *testing.T) {
	out, err := captureRun(t, "var Foo: Integer := 1; PrintLn(foo);", nil, func() { hintsLevel = "off" })
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if strings.Contains(out, "Hint:") {
		t.Fatalf("hints must be off, got:\n%s", out)
	}
	out, err = captureRun(t, "var Foo: Integer := 1; PrintLn(foo);", nil, func() { hintsLevel = "pedantic" })
	if err != nil || !strings.Contains(out, "Hint: \"foo\" does not match case of declaration (\"Foo\")") {
		t.Fatalf("expected the case-mismatch hint with --hints pedantic, err=%v, got:\n%s", err, out)
	}
}

// Unit programs execute after the shared frontend resolves and checks their dependencies.
func TestRun_UnitsTypeChecked(t *testing.T) {
	dir := t.TempDir()
	unit := "unit U;\ninterface\nfunction Twice(a: Integer): Integer;\nimplementation\nfunction Twice(a: Integer): Integer;\nbegin\n  Result := a * 2;\nend;\nend."
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte(unit), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "main.dws")
	if err := os.WriteFile(main, []byte("uses U;\nPrintLn(Twice(21));"), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := captureRun(t, "", []string{main}, func() { evalExpr = "" })
	if err != nil {
		t.Fatalf("unexpected error: %v\n%s", err, out)
	}
	if !strings.Contains(out, "42") {
		t.Fatalf("expected program output, got:\n%s", out)
	}
}

// Unit finalization output must be part of the (buffered) envelope output.
func TestRun_TestEnvelopeIncludesUnitFinalization(t *testing.T) {
	dir := t.TempDir()
	unit := "unit U;\ninterface\nprocedure Hello;\nimplementation\nprocedure Hello;\nbegin\n  PrintLn('hello');\nend;\ninitialization\n  PrintLn('init U');\nfinalization\n  PrintLn('final U');\nend."
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte(unit), 0o644); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "main.dws")
	if err := os.WriteFile(main, []byte(`uses U;
 type TItem = class
   destructor Destroy; override; begin PrintLn('drop'); end;
 end;
 var item := TItem.Create;
 Hello;`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, envelope := range []bool{false, true} {
		out, err := captureRun(t, "", []string{main}, func() { evalExpr = ""; testEnvelope = envelope })
		if err != nil {
			t.Fatalf("envelope=%v: %v\n%s", envelope, err, out)
		}
		if out != "init U\nhello\nfinal U\ndrop\n" {
			t.Fatalf("envelope=%v: got %q", envelope, out)
		}
	}
}

// Pretty mode keeps the analyzer's detail lines for type mismatches.
func TestRun_PrettyKeepsExpectedGotDetail(t *testing.T) {
	out, err := captureRun(t, "var x: Integer := 'hello';", nil, nil)
	if err == nil || !strings.Contains(out, "Expected: Integer") || !strings.Contains(out, "Got: String") {
		t.Fatalf("err=%v out=%q", err, out)
	}
}

// Harness-only modes are refused where they cannot work.
func TestRun_HarnessModesRejectBytecode(t *testing.T) {
	_, err := captureRun(t, "PrintLn(1);", nil, func() { bytecodeMode = true; testEnvelope = true })
	if err == nil || !strings.Contains(err.Error(), "--bytecode") {
		t.Fatalf("expected a rejection, got %v", err)
	}
}

// A missing argument is a usage error and must not be silenced.
func TestRun_NoArgsKeepsUsage(t *testing.T) {
	_, err := captureRun(t, "", nil, func() { evalExpr = "" })
	if err == nil || runCmd.SilenceUsage {
		t.Fatalf("expected a usage error with usage enabled, err=%v silenced=%v", err, runCmd.SilenceUsage)
	}
}

func TestRun_UnitProgramRejectsTypeErrors(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte("unit U; interface implementation end."), 0600); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "main.dws")
	if err := os.WriteFile(main, []byte("uses U; var n: Integer := 'bad';"), 0600); err != nil {
		t.Fatal(err)
	}
	out, err := captureRun(t, "", []string{main}, func() { evalExpr = ""; typeCheck = true })
	if err == nil || !strings.Contains(out, "Cannot assign String to Integer") {
		t.Fatalf("err=%v output=%s", err, out)
	}
}

func TestRunMemoryHost(t *testing.T) {
	const script = "try TExposedBoomClass.Create; except on E: Exception do PrintLn(E.Message); end;"
	out, err := captureRun(t, script, nil, func() { testEnvelope = true })
	if err == nil || !strings.Contains(out, "Unknown name") {
		t.Fatalf("host leaked into standard envelope: %q, %v", out, err)
	}
	out, err = captureRun(t, script, nil, func() { testEnvelope = true; memoryTestHost = true })
	if err != nil || out != "boom\n" {
		t.Fatalf("host exception: %q, %v", out, err)
	}
	_, err = captureRun(t, script, nil, func() { memoryTestHost = true })
	if err == nil || !strings.Contains(err.Error(), "--test-envelope") {
		t.Fatalf("host outside test mode: %v", err)
	}
}

func TestRun_IncludeSourceIdentity(t *testing.T) {
	dir := t.TempDir()
	main := filepath.Join(dir, "Example.pas")
	if err := os.WriteFile(main, []byte(`PrintLn({$I %FILE%}); {$I 'child.inc'} PrintLn({$I %MAINFILE%});`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "child.inc"), []byte(`PrintLn({$I %FILE%}); PrintLn({$I %MAINFILE%});`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, logical string
		envelope      bool
	}{
		{"regular", main, false},
		{"harness", `Test\Example.pas`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, err := captureRun(t, "", []string{main}, func() { testEnvelope = tc.envelope })
			want := "*MainModule*\nchild.inc\n" + tc.logical + "\n" + tc.logical + "\n"
			if err != nil || out != want {
				t.Fatalf("run err=%v, output=%q, want %q", err, out, want)
			}
		})
	}
}

func TestRun_IndependentIncludeDiagnostics(t *testing.T) {
	dir := t.TempDir()
	for file, source := range map[string]string{
		"warning.inc": "{$WARNING 'same'}",
		"error.inc":   "{$ERROR 'same'}",
		"main.dws":    "{$I 'warning.inc'} {$I 'error.inc'} PrintLn(999);",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	out, err := captureRun(t, "", []string{filepath.Join(dir, "main.dws")}, func() { diagnosticsMode = "plain" })
	const want = "Warning: same [line: 1, column: 3]\nCompile Error: same [line: 1, column: 3]\n"
	if err == nil || out != want {
		t.Fatalf("wanted compilation failure with both diagnostics and no script output, got %q, %v", out, err)
	}
}

func TestRun_ConditionalConstants(t *testing.T) {
	for _, tt := range []struct{ declaration, condition, want string }{
		{"const N = 1+1;", "N = 1", "2\n"},
		{"const N = 1_000;", "N <> 1000", "1000\n"},
		{"const N = -2;", "N <> -2", "-2\n"},
		{"const N = +3;", "N <> 3", "3\n"},
		{"const N = 1 + 2 * 3;", "N <> 7", "7\n"},
		{"const A = 4; N = (a+2)*3 div 2 mod 5;", "N <> 4", "4\n"},
		{"const N: Integer = $10 + %11;", "N <> 19", "19\n"},
		{"const N = 5;", "N <> 5", "5\n"},
		{"const N = 2;", "not N = 1", "2\n"},
		{"const N = 1 deprecated;", "N <> 1", "1\n"},
	} {
		t.Run(tt.declaration, func(t *testing.T) {
			source := tt.declaration + " {$IF " + tt.condition + "}PrintLn(999);{$ELSE}PrintLn(N);{$ENDIF}"
			out, err := captureRun(t, source, nil, nil)
			if err != nil || out != tt.want {
				t.Fatalf("got %q, %v, want %q", out, err, tt.want)
			}
		})
	}
}

func TestRun_UnsupportedConditionalConstant(t *testing.T) {
	const input = "const N = 1 / 2;\n{$IF N = 1} PrintLn(999); {$ELSE} PrintLn(888); {$ENDIF}"
	out, err := captureRun(t, input, nil, func() { diagnosticsMode = "plain" })
	if err == nil || out != "Syntax Error: Constant expression expected [line: 2, column: 6]\n" {
		t.Fatalf("wanted positioned rejection with no execution, got %q, %v", out, err)
	}
}

func TestRun_EmbeddedNUL(t *testing.T) {
	const input = "PrintLn(1);\x00PrintLn(2);"
	for _, mode := range []string{"run", "compile-only"} {
		t.Run(mode, func(t *testing.T) {
			out, err := captureRun(t, input, nil, func() {
				compileOnly = mode == "compile-only"
				diagnosticsMode = "plain"
			})
			if err == nil || out != "Syntax Error: Unexpected NUL byte [line: 1, column: 12]\n" {
				t.Fatalf("wanted positioned rejection with no execution, got %q, %v", out, err)
			}
		})
	}
	out, err := captureRun(t, "PrintLn('a'#0'b');", nil, nil)
	if err != nil || out != "a\x00b\n" {
		t.Fatalf("legal escape got %q, %v", out, err)
	}
}
