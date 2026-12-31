package cmd

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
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
	runCmd.SilenceUsage = false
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

func TestRun_PrettyDoesNotCountPrivateHintAsError(t *testing.T) {
	const source = "type T = class private F: Integer; end;\nvar x: Integer := 'hello';"
	out, err := captureRun(t, source, nil, func() { hintsLevel = "pedantic" })
	if err == nil || err.Error() != "compilation failed with 1 error(s)" ||
		!strings.Contains(out, "Expected: Integer") || strings.Contains(out, "Private field") {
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

// Only the failing script suppresses usage. A fresh invocation with a
// missing argument must still show usage, regardless of test order.
func TestRun_NoArgsKeepsUsage(t *testing.T) {
	out, err := captureRun(t, "Default.Low(;", nil, func() { diagnosticsMode = "plain" })
	if err == nil || !runCmd.SilenceUsage || !strings.Contains(out, `Unknown name "Default.Low"`) {
		t.Fatalf("expected a script error without usage, err=%v silenced=%v out=%q", err, runCmd.SilenceUsage, out)
	}
	_, err = captureRun(t, "", nil, nil)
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

type modeFailure struct {
	name, source, stage, kind, message string
	column                             int
}

func TestCompilationModes(t *testing.T) {
	savedDir, savedSymbols, savedCompat := includeDir, predefinedSymbols, dwscriptCompatibility
	t.Cleanup(func() {
		includeDir, predefinedSymbols, dwscriptCompatibility = savedDir, savedSymbols, savedCompat
	})
	includeDir, predefinedSymbols, dwscriptCompatibility = "", nil, false

	engine, err := dwscript.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []modeFailure{
		{"fatal directive", "PrintLn(1); {$FATAL 'stop'}", "parsing", "Compile Error", "stop", 15},
		{"type mismatch", "var x: Integer := 1.5;", "type checking", "Syntax Error", "Cannot assign Float to Integer variable 'x'", 1},
		{"missing import", "uses MissingModeUnit;", "type checking", "Syntax Error", `Unknown unit "MissingModeUnit"`, 6},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkModeParsing(t, engine, tc)
			program, err := engine.Compile(tc.source)
			if program != nil {
				t.Error("Compile returned an executable program")
			}
			checkModeDiagnostic(t, err, tc)
			want := fmt.Sprintf("%s: %s [line: 1, column: %d]\n", tc.kind, tc.message, tc.column)
			for _, mode := range []string{"run", "compile-only", "bytecode"} {
				out, err := captureRun(t, tc.source, nil, func() {
					diagnosticsMode = "plain"
					compileOnly = mode == "compile-only"
					bytecodeMode = mode == "bytecode"
				})
				if !errors.Is(err, ErrSilent) || out != want {
					t.Errorf("%s returned %q, %v, want only %q and failure", mode, out, err, want)
				}
			}
		})
	}
	t.Run("unchecked", checkUncheckedModes)
	t.Run("file inputs", checkCompilationModeFiles)
}

// checkUncheckedModes pins what remains when semantic checks are skipped: a
// type mismatch runs on the evaluator, but a fatal directive still stops it.
func checkUncheckedModes(t *testing.T) {
	const source = "var x: Integer := 1.5; PrintLn(x);"
	const fatal = source + " {$FATAL 'stop'}"
	engine, err := dwscript.New(dwscript.WithTypeCheck(false), dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.Run(program); err != nil || result.Output != "1.5\n" {
		t.Errorf("Go API returned %+v, %v", result, err)
	}
	if program, err := engine.Compile(fatal); program != nil || err == nil {
		t.Errorf("Go API accepted a fatal directive: %v, %v", program, err)
	}
	for mode, want := range map[string]string{"run": "1.5\n", "compile-only": ""} {
		configure := func() {
			diagnosticsMode, typeCheck = "plain", false
			compileOnly = mode == "compile-only"
			bytecodeMode = mode == "bytecode"
		}
		if out, err := captureRun(t, source, nil, configure); err != nil || out != want {
			t.Errorf("%s returned %q, %v, want %q", mode, out, err, want)
		}
		if out, err := captureRun(t, fatal, nil, configure); !errors.Is(err, ErrSilent) || out != "Compile Error: stop [line: 1, column: 38]\n" {
			t.Errorf("%s returned %q, %v for a fatal directive", mode, out, err)
		}
	}
}

func checkModeParsing(t *testing.T, engine *dwscript.Engine, tc modeFailure) {
	t.Helper()
	tree, parseErr := engine.Parse(tc.source)
	formatted, formatErr := formatSource(tc.source, printer.DefaultOptions())
	if tc.stage == "parsing" {
		checkModeDiagnostic(t, parseErr, tc)
		if tree == nil || len(tree.Statements) != 1 || tree.String() != "PrintLn(1)" {
			t.Fatalf("Parse lost the valid prefix: %v", tree)
		}
		if formatted != "" || formatErr == nil || formatErr.Error() != "Parse errors:\n  stop at 1:15\n" {
			t.Errorf("formatter returned %q, %v", formatted, formatErr)
		}
	} else {
		if parseErr != nil || tree == nil || len(tree.Statements) != 1 {
			t.Errorf("Parse returned %v, %v", tree, parseErr)
		}
		if formatErr != nil || formatted != tc.source {
			t.Errorf("formatter returned %q, %v", formatted, formatErr)
		}
	}
}

func checkModeDiagnostic(t *testing.T, err error, tc modeFailure) {
	t.Helper()
	var failure *dwscript.CompileError
	if !errors.As(err, &failure) || failure.Stage != tc.stage || len(failure.Errors) != 1 {
		t.Fatalf("got %v, want one %s error", err, tc.stage)
	}
	d := failure.Errors[0]
	if !d.IsError() || d.Line != 1 || d.Column != tc.column || d.Message != tc.message {
		t.Errorf("got %v, want %q at 1:%d", d, tc.message, tc.column)
	}
}

func checkCompilationModeFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.dws")
	const source = `uses Probe;
{$IFDEF SPECIAL}
{$I 'body.inc'}
{$ELSE}
{$I 'default.inc'}
{$ENDIF}
`
	for file, contents := range map[string]string{
		"main.dws":    source,
		"Probe.pas":   "unit Probe; interface implementation initialization PrintLn('init'); end.",
		"body.inc":    "var Foo: Integer := 1; PrintLn(foo);",
		"default.inc": "PrintLn(7);",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// The formatter keeps the directives, and the Go API has unit paths but
	// no include root for a main program supplied as a string.
	if out, err := formatSource(source, printer.DefaultOptions()); err != nil || out != source {
		t.Errorf("formatter returned %q, %v", out, err)
	}
	engine, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	if result, err := engine.Run(program); err != nil || result.Output != "init\n" {
		t.Errorf("Go API returned %+v, %v", result, err)
	}

	checkAPIBytecodeUnits(t, dir, source)

	const hint = "Hint: \"foo\" does not match case of declaration (\"Foo\") [line: 1, column: 32]\n"
	for _, mode := range []string{"run", "compile-only", "bytecode"} {
		t.Run(mode, func(t *testing.T) {
			saved := predefinedSymbols
			t.Cleanup(func() { predefinedSymbols = saved })
			out, err := captureRun(t, "", []string{path}, func() {
				predefinedSymbols = []string{"SPECIAL"}
				hintsLevel = "pedantic"
				compileOnly = mode == "compile-only"
				bytecodeMode = mode == "bytecode"
			})
			want := hint
			if mode != "compile-only" {
				want += "init\n1\n"
			}
			if err != nil || out != want {
				t.Fatalf("got %q, %v, want %q", out, err, want)
			}
		})
	}
	t.Run("precompiled", func(t *testing.T) {
		checkPrecompiledMode(t, path)
	})
}

// checkAPIBytecodeUnits pins that only the CLI assembles imported units for bytecode.
func checkAPIBytecodeUnits(t *testing.T, dir, source string) {
	t.Helper()
	engine, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithOutput(nil), dwscript.WithCompileMode(dwscript.CompileModeBytecode))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if result, err := engine.Run(program); err != nil || result.Output != "init\n" {
			t.Errorf("Go API bytecode mode returned %v, %v", result, err)
		}
	}
}

func checkPrecompiledMode(t *testing.T, path string) {
	savedOutput, savedSkip, savedPaths := outputFile, skipTypeCheck, unitSearchPaths
	t.Cleanup(func() {
		outputFile, skipTypeCheck, unitSearchPaths = savedOutput, savedSkip, savedPaths
	})
	outputFile, skipTypeCheck, unitSearchPaths = "", false, nil
	if err := compileScript(nil, []string{path}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{$FATAL 'source changed'}"), 0600); err != nil {
		t.Fatal(err)
	}
	artifact := filepath.Join(filepath.Dir(path), "main.dwc")
	out, err := captureRun(t, "", []string{artifact}, nil)
	if err != nil || out != "init\n7\n" {
		t.Fatalf("precompiled run returned %q, %v", out, err)
	}
	for _, mode := range []string{"compile-only", "test-envelope"} {
		out, err := captureRun(t, "", []string{artifact}, func() {
			compileOnly = mode == "compile-only"
			testEnvelope = mode == "test-envelope"
		})
		if out != "" || err == nil || err.Error() != "--test-envelope and --compile-only are not supported for precompiled .dwc files" {
			t.Errorf("%s on artifact returned %q, %v", mode, out, err)
		}
	}
}
