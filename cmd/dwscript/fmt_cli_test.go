package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Re-enter the actual CLI with fresh flags, without rebuilding it for each case.
func TestFmtCLIProcess(_ *testing.T) {
	if len(os.Args) < 4 || os.Args[2] != "--" || (os.Args[3] != "fmt" && os.Args[3] != "run") {
		return
	}
	os.Args = append([]string{"dwscript"}, os.Args[3:]...)
	main()
	os.Exit(0)
}

func runFmtCLI(t *testing.T, input string, wantCode int, args ...string) (string, string) {
	t.Helper()
	return runFmtTestCommand(t, "fmt", input, wantCode, args...)
}

func runFmtTestCommand(t *testing.T, command, input string, wantCode int, args ...string) (string, string) {
	t.Helper()
	stdout, stderr, code := invokeFmtTestCommand(t, command, input, args...)
	if code != wantCode {
		t.Errorf("%s %v exited %d, want %d (stdout %q, stderr %q)", command, args, code, wantCode, stdout, stderr)
	}
	return stdout, stderr
}

func invokeFmtTestCommand(t *testing.T, command, input string, args ...string) (string, string, int) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], append([]string{"-test.run=^TestFmtCLIProcess$", "--", command}, args...)...)
	cmd.Env = append(os.Environ(), "GORACE=atexit_sleep_ms=0")
	cmd.Stdin = strings.NewReader(input)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()
}

func fmtInput(t *testing.T, dir, name, source string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkFmtFile(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != want {
		t.Errorf("%s contains %q, want %q", path, got, want)
	}
}

func TestFmtWrite(t *testing.T) {
	for _, tt := range []struct{ name, source, reason string }{
		{"unterminated comment", "var i:=1; (* keep", "comment"},
		{"location macro", "var i:=1;PrintLn({$I %LINE%});", "directive"},
		{"inactive macro", "var i:=1;PrintLn(i);{$IFDEF TEST} PrintLn({$include %LineNum%}); {$ENDIF}", "directive"},
		{"unbalanced conditional", "{$IFDEF TEST}PrintLn(1);", "conditional"},
		{"malformed string", "PrintLn(1); 'oops\nPrintLn(2);", "string"},
		{"parse error", "var i := ;", "Parse"},
		{"embedded NUL", "PrintLn(1);\x00PrintLn(2);", "NUL"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := fmtInput(t, t.TempDir(), "input.dws", tt.source)
			_, stderr := runFmtCLI(t, "", 1, "-w", path)
			checkFmtFile(t, path, tt.source)
			if !strings.Contains(stderr, path) || !strings.Contains(stderr, tt.reason) || !strings.Contains(stderr, "-d") {
				t.Errorf("expected filename, %q and preview advice, got %q", tt.reason, stderr)
			}
		})
	}

	t.Run("compact token separators", func(t *testing.T) {
		const input = "var i := 1; if i = 1 then PrintLn(i);"
		path := fmtInput(t, t.TempDir(), "compact.dws", input)
		for range 2 {
			runFmtCLI(t, "", 0, "-w", "--style", "compact", path)
			checkFmtFile(t, path, "var i:=1;if i = 1 then PrintLn(i);")
		}
		out, stderr := runFmtTestCommand(t, "run", "", 0, path)
		if out != "1\n" || stderr != "" {
			t.Fatalf("run: got %q, %q, want 1 and no diagnostics", out, stderr)
		}
	})

	for _, style := range []string{"detailed", "compact", "multiline"} {
		t.Run("inserted semicolon/"+style, func(t *testing.T) {
			const input = "begin PrintLn(1) end;"
			path := fmtInput(t, t.TempDir(), "input.dws", input)
			stdout, stderr := runFmtCLI(t, "", 1, "-w", "--style", style, path)
			checkFmtFile(t, path, input)
			if stdout != "" || !strings.Contains(stderr, path) || !strings.Contains(stderr, "token count") {
				t.Errorf("expected a token mismatch for %s, got stdout %q, stderr %q", path, stdout, stderr)
			}
		})
	}

	t.Run("safe declaration and quoted delimiters", func(t *testing.T) {
		path := fmtInput(t, t.TempDir(), "safe.dws", "\uFEFFVar s:='// (* { $ /* {$I x}';")
		const want = "\uFEFFvar s := \"// (* { $ /* {$I x}\";"
		for range 2 {
			runFmtCLI(t, "", 0, "-w", path)
			checkFmtFile(t, path, want)
		}
	})
}

func TestFmtWriteStringLiterals(t *testing.T) {
	for _, tt := range []struct{ name, source, formatted, output string }{
		{"embedded NUL", `PrintLn('a'#0'b');`, `PrintLn("a"#0"b");`, "a\x00b\n"},
		{"embedded quotes", `PrintLn('say "hi"');`, `PrintLn("say ""hi""");`, "say \"hi\"\n"},
		{"CRLF", `PrintLn('a'#13#10'2');`, `PrintLn("a"#13""#10"2");`, "a\r\n2\n"},
		{"NUL string", `PrintLn(''#0'');`, `PrintLn(""#0"");`, "\x00\n"},
		{"NUL character", `PrintLn(#0);`, `PrintLn(#0);`, "\x00\n"},
		{"export name", `procedure P; export 'a'#0'b'; begin end;`, "procedure P; export \"a\"#0\"b\";\nbegin\nend;", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := fmtInput(t, t.TempDir(), "input.dws", tt.source)
			preview, stderr := runFmtCLI(t, "", 0, path)
			if preview != tt.formatted || stderr != "" {
				t.Errorf("preview: got %q, %q, want %q and no diagnostics", preview, stderr, tt.formatted)
			}
			checkFmtFile(t, path, tt.source)
			for range 2 {
				runFmtCLI(t, "", 0, "-w", path)
				checkFmtFile(t, path, tt.formatted)
			}
			out, stderr := runFmtTestCommand(t, "run", "", 0, path)
			if out != tt.output || stderr != "" {
				t.Fatalf("run: got %q, %q, want %q and no diagnostics", out, stderr, tt.output)
			}
		})
	}
}

func TestFmtWriteNotIn(t *testing.T) {
	for _, tt := range []struct{ name, source, want string }{
		{"plain", "PrintLn(1 not in [0,2]);", "PrintLn(1 not in [0, 2]);"},
		{"leading comment", "// keep\nPrintLn(1 not in [0,2]);", "// keep\nPrintLn(1 not in [0, 2]);"},
		{"inline comment", "PrintLn(1 not {keep} in [0,2]);", "PrintLn(1 not {keep} in [0, 2]);"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := fmtInput(t, t.TempDir(), "input.dws", tt.source)
			for range 2 {
				runFmtCLI(t, "", 0, "-w", path)
				checkFmtFile(t, path, tt.want)
			}
			out, stderr := runFmtTestCommand(t, "run", "", 0, path)
			if out != "True\n" || stderr != "" {
				t.Fatalf("run: got %q, %q, want True", out, stderr)
			}
		})
	}
}

func TestFmtWriteReplacesFile(t *testing.T) {
	for _, tt := range []struct{ style, want string }{
		{"detailed", "var i := 1;"},
		{"upstream", "var i := 1;\n"},
	} {
		t.Run(tt.style, func(t *testing.T) { checkFmtReplacement(t, tt.style, tt.want) })
	}
}

func checkFmtReplacement(t *testing.T, style, want string) {
	t.Helper()
	const input = "var i:=1;"

	t.Run("keeps mode and symbolic link", func(t *testing.T) {
		dir := t.TempDir()
		path := fmtInput(t, dir, "target.dws", input)
		if err := os.Chmod(path, 0750); err != nil {
			t.Fatal(err)
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(t.TempDir(), "link.dws")
		if err := os.Symlink(path, link); err != nil {
			t.Skipf("symbolic links unavailable: %v", err)
		}
		runFmtCLI(t, "", 0, "--style", style, "-w", link)
		checkFmtFile(t, path, want)
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("link was replaced: %v, %v", info, err)
		}
		after, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if after.Mode() != before.Mode() {
			t.Errorf("mode changed from %v to %v", before.Mode(), after.Mode())
		}
		// A new file proves that the original was never truncated in place.
		if os.SameFile(before, after) {
			t.Error("file was rewritten in place")
		}
		checkDirEntries(t, dir, "target.dws")
	})

	t.Run("refuses read-only file", func(t *testing.T) {
		dir := t.TempDir()
		path := fmtInput(t, dir, "readonly.dws", input)
		if err := os.Chmod(path, 0400); err != nil {
			t.Fatal(err)
		}
		if f, err := os.OpenFile(path, os.O_WRONLY, 0); err == nil {
			f.Close()
			t.Skip("file permissions are not enforced for this user")
		}
		runFmtCLI(t, "", 1, "--style", style, "-w", path)
		checkFmtFile(t, path, input)
		checkDirEntries(t, dir, "readonly.dws")
	})
}

func checkDirEntries(t *testing.T, dir string, want ...string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, entry := range entries {
		got = append(got, entry.Name())
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s contains %v, want %v", dir, got, want)
	}
}

func TestFmtRecursive(t *testing.T) {
	dir := t.TempDir()
	const invalid = "var i := ;"
	bad := fmtInput(t, dir, "bad.dws", invalid)
	stdout, stderr := runFmtCLI(t, "", 1, "-r", "-d", dir)
	if stdout != "" || !strings.Contains(stderr, bad) {
		t.Fatalf("single invalid input: stdout %q, stderr %q", stdout, stderr)
	}

	clean := t.TempDir()
	fmtInput(t, clean, "clean.dws", "var x := 2;")
	stdout, stderr = runFmtCLI(t, "", 0, "-r", "-d", clean)
	if stdout != "" || stderr != "" {
		t.Errorf("unchanged directory: stdout %q, stderr %q", stdout, stderr)
	}
}

func TestFmtRecursiveRoundTrip(t *testing.T) {
	const prefix = "PrintLn({$IFDEF TEST}  2 {$ELSE}1{$ENDIF} not in [0,"
	const suffix = "2]); // keep\n"
	const input = prefix + "   " + suffix
	for _, tc := range []struct{ style, want string }{
		{"detailed", prefix + " " + suffix},
		{"compact", prefix + suffix},
		{"multiline", prefix + " " + suffix},
		{"upstream", prefix + " " + suffix},
	} {
		t.Run(tc.style, func(t *testing.T) {
			dir := t.TempDir()
			nested := filepath.Join(dir, "nested")
			if err := os.Mkdir(nested, 0700); err != nil {
				t.Fatal(err)
			}
			const invalid = "var i := ;"
			const macro = "PrintLn({$I %LINE%});"
			stable := "PrintLn(2);"
			if tc.style == "upstream" {
				stable += "\n"
			}
			bad := fmtInput(t, dir, "bad.dws", invalid)
			second := fmtInput(t, nested, "bad2.dws", macro)
			changed := fmtInput(t, nested, "changed.dws", input)
			unchanged := fmtInput(t, nested, "stable.dws", stable)
			ignored := fmtInput(t, dir, "ignored.txt", invalid)

			checkFmtRuns(t, changed, "True\n", "False\n")
			diff := "--- " + changed + " (original)\n+++ " + changed + " (formatted)\n@@ -1 +1 @@\n-" + input + "+" + tc.want
			for _, mode := range []struct{ flag, stdout, contents string }{
				{"", tc.want + stable, input},
				{"-l", changed + "\n", input},
				{"-d", diff, input},
				{"-w", "", tc.want},
				{"-d", "", tc.want},
			} {
				args := []string{"-r", "--style", tc.style, dir}
				if mode.flag != "" {
					args = append(args, mode.flag)
				}
				stdout, stderr := runFmtCLI(t, "", 1, args...)
				if stdout != mode.stdout {
					t.Errorf("fmt %v: stdout %q, want %q", args, stdout, mode.stdout)
				}
				if !strings.Contains(stderr, bad) || !strings.Contains(stderr, second) || strings.Contains(stderr, ignored) {
					t.Errorf("fmt %v: unexpected file diagnostics %q", args, stderr)
				}
				checkFmtFile(t, bad, invalid)
				checkFmtFile(t, second, macro)
				checkFmtFile(t, changed, mode.contents)
				checkFmtFile(t, unchanged, stable)
				checkFmtFile(t, ignored, invalid)
			}
			checkFmtRuns(t, changed, "True\n", "False\n")
		})
	}
}

func TestFmtStdin(t *testing.T) {
	const changed = "var i:=1;"
	const stable = "var i := 1;"
	for _, tt := range []struct {
		name, input, want string
		flags             []string
		code              int
	}{
		{"default", changed, stable, nil, 0},
		{"diff changes", changed, "--- <stdin> (original)\n+++ <stdin> (formatted)\n@@ -1 +1 @@\n-var i:=1;\n\\ No newline at end of file\n+var i := 1;\n\\ No newline at end of file\n", []string{"-d"}, 1},
		{"diff unchanged", stable, "", []string{"-d"}, 0},
		{"list changes", changed, "<stdin>\n", []string{"-l"}, 0},
		{"list unchanged", stable, "", []string{"-l"}, 0},
		{"line comment", "// keep\nvar i:=1; // keep", "// keep\nvar i := 1; // keep", nil, 0},
		{"block comments", "{ keep } var i:= (* keep *) 1; /* keep */", "{ keep } var i := (* keep *) 1; /* keep */", nil, 0},
		{"diff comment", "var i := 1; // keep\n", "", []string{"-d"}, 0},
		{"list comment", "var i := 1; // keep", "", []string{"-l"}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr := runFmtCLI(t, tt.input, tt.code, tt.flags...)
			if stdout != tt.want || stderr != "" {
				t.Errorf("stdout %q, want %q, stderr %q", stdout, tt.want, stderr)
			}
		})
	}
	for _, flag := range []string{"-l", "-d"} {
		stdout, stderr := runFmtCLI(t, "var i := ;", 1, flag)
		if stdout != "" || !strings.Contains(stderr, "Parse errors") {
			t.Errorf("%s invalid input: stdout %q, stderr %q", flag, stdout, stderr)
		}
	}
}

func checkFmtRuns(t *testing.T, path, want, wantWithTest string) {
	t.Helper()
	for _, tc := range []struct {
		want string
		args []string
	}{
		{want, []string{path}},
		{wantWithTest, []string{"--define", "TEST", path}},
	} {
		out, stderr := runFmtTestCommand(t, "run", "", 0, tc.args...)
		if out != tc.want || stderr != "" {
			t.Fatalf("run %v: got %q, %q, want %q", tc.args, out, stderr, tc.want)
		}
	}
}

func TestFmtPreservesDirectives(t *testing.T) {
	dir := t.TempDir()
	const part = "n:=n+3; // included\n"
	include := fmtInput(t, dir, "part.inc", part)
	const inactive = "{$IFDEF TEST}\n{$ifndef OTHER}\nn:=  10; (* kept *)\n{$else}n:=100;{$endif}\n{$ELSE}\n"
	const driver = "// top\nvar n:=0; // start\n" + inactive +
		"n:=20;\n{$ENDIF}\n{$I 'part.inc'}\nPrintLn({value}n); /* end */\n"
	path := fmtInput(t, dir, "driver.dws", driver)
	checkFmtRuns(t, path, "23\n", "13\n")
	want := strings.Replace(driver, "var n:=0;", "var n := 0;", 1)
	want = strings.Replace(want, "n:=20;", "n := 20;", 1)
	preview, _ := runFmtCLI(t, "", 0, path)
	if preview != want {
		t.Errorf("preview %q, want %q", preview, want)
	}
	checkFmtFile(t, path, driver)
	for range 2 {
		runFmtCLI(t, "", 0, "-w", path)
		checkFmtFile(t, path, want)
		checkFmtFile(t, include, part)
	}
	checkFmtRuns(t, path, "23\n", "13\n")
}
