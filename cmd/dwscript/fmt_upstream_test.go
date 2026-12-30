package main

import (
	"strings"
	"testing"
)

func TestFmtUpstreamStdin(t *testing.T) {
	const input = "begin PrintLn(1) end;"
	const want = "begin\n\tPrintLn(1)\nend;\n"
	const diff = "--- <stdin> (original)\n+++ <stdin> (formatted)\n@@ -1 +1,3 @@\n-" + input +
		"\n\\ No newline at end of file\n+begin\n+\tPrintLn(1)\n+end;\n"
	for _, tt := range []struct {
		name, src, want string
		flags           []string
		status          int
	}{
		{"preview", input, want, nil, 0},
		{"stdin has no write target", input, want, []string{"-w"}, 0},
		{"indent", input, "begin\n  PrintLn(1)\nend;\n", []string{"--indent=2"}, 0},
		{"tabs disabled", input, "begin\n   PrintLn(1)\nend;\n", []string{"--tabs=false"}, 0},
		{"tabs win", input, want, []string{"--tabs", "--indent=4"}, 0},
		{"changed list", input, "<stdin>\n", []string{"-l"}, 0},
		{"list takes priority", input, "<stdin>\n", []string{"-d", "-l"}, 0},
		{"unchanged list", want, "", []string{"-l"}, 0},
		{"changed diff", input, diff, []string{"-d"}, 1},
		{"unchanged diff", want, "", []string{"-d"}, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			flags := append([]string{"--style=Upstream"}, tt.flags...)
			out, stderr := runFmtCLI(t, tt.src, tt.status, flags...)
			if out != tt.want || stderr != "" {
				t.Errorf("stdout %q, want %q, stderr %q", out, tt.want, stderr)
			}
		})
	}
}

func TestFmtUpstreamModes(t *testing.T) {
	const input = "var i:=1;\n"
	const want = "var i := 1;\n"
	dir := t.TempDir()
	path := fmtInput(t, dir, "sample.dws", input)
	other := fmtInput(t, dir, "other.pas", input)
	diff := "--- " + path + " (original)\n+++ " + path + " (formatted)\n@@ -1 +1 @@\n-" + input + "+" + want
	for _, mode := range []struct {
		flag, stdout, contents string
		code                   int
	}{
		{"-l", path + "\n", input, 0},
		{"-d", diff, input, 1},
		{"-w", "", want, 0},
		{"-d", "", want, 0},
		{"-l", "", want, 0},
	} {
		out, stderr := runFmtCLI(t, "", mode.code, "--style", "upstream", mode.flag, "-r", dir)
		if out != mode.stdout || stderr != "" {
			t.Errorf("%s: stdout %q, want %q, stderr %q", mode.flag, out, mode.stdout, stderr)
		}
		checkFmtFile(t, path, mode.contents)
		checkFmtFile(t, other, input)
	}
}

func TestFmtUpstreamRefusals(t *testing.T) {
	const unsafe = "var i:=1;PrintLn({$I %LINE%});"
	path := fmtInput(t, t.TempDir(), "sample.dws", unsafe)
	for _, mode := range [][]string{nil, {"-l"}, {"-d"}, {"-w"}} {
		flags := append([]string{"--style=upstream"}, mode...)
		out, stderr := runFmtCLI(t, unsafe, 1, flags...)
		if out != "" || !strings.Contains(stderr, "expression include directive at 1:18") {
			t.Errorf("%v stdin: stdout %q, stderr %q", flags, out, stderr)
		}
		out, stderr = runFmtCLI(t, "", 1, append(flags, path)...)
		if out != "" || !strings.Contains(stderr, path) || !strings.Contains(stderr, "expression include directive at 1:18") {
			t.Errorf("%v: stdout %q, stderr %q", flags, out, stderr)
		}
		checkFmtFile(t, path, unsafe)
	}
}

func TestFmtUpstreamFlags(t *testing.T) {
	const input = "x:=1;"
	path := fmtInput(t, t.TempDir(), "sample.dws", input)
	for _, tt := range []struct {
		reason string
		flags  []string
	}{
		{"upstream", []string{"--style=bad"}},
		{"cannot use -w and -l", []string{"--style=upstream", "-l"}},
		{"cannot use -w and -d", []string{"--style=upstream", "-d"}},
		{"--indent must be between 1 and 16", []string{"--style=upstream", "--indent=0"}},
		{"--indent must be between 1 and 16", []string{"--style=upstream", "--tabs", "--indent=17"}},
	} {
		_, stderr := runFmtCLI(t, "", 1, append(tt.flags, "-w", path)...)
		if !strings.Contains(stderr, tt.reason) {
			t.Errorf("%v stderr %q, want %q", tt.flags, stderr, tt.reason)
		}
		checkFmtFile(t, path, input)
	}
	help, stderr := runFmtCLI(t, "", 0, "--help")
	if !strings.Contains(help, "--style upstream") || !strings.Contains(help, "--tabs=false") || stderr != "" {
		t.Errorf("incomplete help %q, stderr %q", help, stderr)
	}
}

func TestFmtUpstreamWriteThenDiff(t *testing.T) {
	for _, tt := range []struct{ name, source string }{
		{"trailing call", "x:=if b then c else F(" + strings.Repeat("a", 55) + ");"},
		{"separate semicolon", "x:=if b then c else F(x)\n;"},
		{"joined LF", "if b then\nbegin // test\r\nq;end;"},
		{"joined CRLF", "if b then\r\nbegin // test\nq;end;"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := fmtInput(t, t.TempDir(), "sample.dws", tt.source)
			for _, flag := range []string{"-w", "-d"} {
				out, stderr := runFmtCLI(t, "", 0, "--style=upstream", flag, path)
				if out != "" || stderr != "" {
					t.Errorf("%s: stdout %q, stderr %q", flag, out, stderr)
				}
			}
		})
	}
}
