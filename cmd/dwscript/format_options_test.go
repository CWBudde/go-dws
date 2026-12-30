package main

import (
	"strings"
	"testing"
)

func TestFmtIndentFlags(t *testing.T) {
	for _, tt := range []struct {
		name, indent string
		args         []string
	}{
		{"default", "  ", nil},
		{"explicit", "    ", []string{"--indent=4"}},
		{"tabs", "\t", []string{"--tabs", "--indent=4"}},
		{"spaces", "   ", []string{"--indent=3", "--tabs=false"}},
		{"multiline", "  ", []string{"--style=multiline"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			out, msg := runFmtCLI(t, "begin x:=1;end;", 0, tt.args...)
			if want := "begin\n" + tt.indent + "x := 1;\nend;"; out != want || msg != "" {
				t.Errorf("want %q, got %q with %q", want, out, msg)
			}
		})
	}
	for _, width := range []string{"-1", "0", "17"} {
		t.Run("invalid/"+width, func(t *testing.T) {
			path := fmtInput(t, t.TempDir(), "input.dws", "x:=1;")
			out, msg := runFmtCLI(t, "", 1, "-w", "--indent="+width, path)
			if out != "" || !strings.Contains(msg, "--indent must be between 1 and 16") {
				t.Errorf("invalid width %s: got %q with %q", width, out, msg)
			}
			checkFmtFile(t, path, "x:=1;")
		})
	}
}
