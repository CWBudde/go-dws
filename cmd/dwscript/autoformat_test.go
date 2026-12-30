package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestAutoFormatComparison(t *testing.T) {
	for _, tt := range []struct {
		name, want, got string
		matches         bool
	}{
		{"endings and padding", "a \t\r\n\tb\r\n", "a\r\tb \n\n", true},
		{"interior padding", "a\nb", "a \nb", false},
		{"indentation", "\ta\nb", " a\nb", false},
		{"extra line", "a", "a\nb", false},
		{"missing line", "a\nb", "a", false},
		{"blank line", "a\n\nb", "a\nb", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if diff := autoFormatDiff(tt.want, tt.got); (diff == "") != tt.matches {
				t.Errorf("comparison of %q and %q returned %q", tt.want, tt.got, diff)
			}
		})
	}
}

func autoFormatInputs(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var inputs, expected []string
	for _, entry := range entries {
		name := entry.Name()
		switch {
		case strings.HasSuffix(name, ".fmt.pas"):
			expected = append(expected, strings.TrimSuffix(name, ".fmt.pas"))
		case strings.HasSuffix(name, ".pas"):
			inputs = append(inputs, strings.TrimSuffix(name, ".pas"))
		}
	}
	if !slices.Equal(inputs, expected) || !slices.Equal(inputs, []string{"class", "function_params", "functions", "try", "unit"}) {
		t.Fatalf("unexpected AutoFormat inventory: inputs %v, expectations %v", inputs, expected)
	}
	return inputs
}

func autoFormatPair(t *testing.T, dir, name string) (string, string) {
	t.Helper()
	read := func(suffix string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(dir, name+suffix))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	return read(".pas"), read(".fmt.pas")
}

func TestUpstreamPairs(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "fixtures", "AutoFormat")
	for _, name := range autoFormatInputs(t, dir) {
		t.Run(name, func(t *testing.T) {
			source, want := autoFormatPair(t, dir, name)
			opts := printer.UpstreamOptions()
			got, err := printer.FormatSource(source, opts)
			if err != nil {
				t.Fatal(err)
			}
			if diff := autoFormatDiff(want, got); diff != "" {
				t.Errorf("%s\n%s", diff, got)
			}
			if again, err := printer.FormatSource(got, opts); err != nil || again != got {
				t.Errorf("unstable second pass: %v\n%s", err, again)
			}
		})
	}
}

func TestAutoFormatPairs(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "fixtures", "AutoFormat")
	inputs := autoFormatInputs(t, dir)
	for _, name := range inputs {
		t.Run(name, func(t *testing.T) {
			source, want := autoFormatPair(t, dir, name)
			path := fmtInput(t, t.TempDir(), name+".pas", source)
			preview := autoFormatPreview(t, path, source, want)
			autoFormatWrite(t, path, source, want, preview)
		})
	}
}

func autoFormatPreview(t *testing.T, path, source, want string) string {
	t.Helper()
	preview, msg, code := invokeFmtTestCommand(t, "fmt", "", "--style", "upstream", path)
	checkFmtFile(t, path, source)
	if code != 0 || msg != "" {
		t.Errorf("preview error (exit %d): %s", code, msg)
	} else if diff := autoFormatDiff(want, preview); diff != "" {
		t.Errorf("preview layout: %s", diff)
	}
	return preview
}

func autoFormatWrite(t *testing.T, path, source, want, preview string) {
	t.Helper()
	out, msg, code := invokeFmtTestCommand(t, "fmt", "", "--style", "upstream", "-w", path)
	if code != 0 {
		checkFmtFile(t, path, source)
		t.Fatalf("write refused (exit %d): %s", code, msg)
	}
	if out != "" || msg != "" {
		t.Errorf("unexpected write output: %q, %q", out, msg)
	}
	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if diff := autoFormatDiff(want, string(written)); diff != "" {
		t.Errorf("write layout: %s", diff)
	}
	checkFmtFile(t, path, preview)
	if out, msg := runFmtCLI(t, "", 0, "--style", "upstream", "-w", path); out != "" || msg != "" {
		t.Errorf("second write output: %q, %q", out, msg)
	}
	checkFmtFile(t, path, string(written))
}

// CheckAutoFormatted trims the end of both texts, then only the expected
// side of each line. Extra spaces on an interior output line are a failure.
func autoFormatDiff(want, got string) string {
	trim := func(s string) string { return strings.TrimRightFunc(s, func(r rune) bool { return r <= ' ' }) }
	lines := func(s string) []string {
		s = strings.ReplaceAll(trim(s), "\r\n", "\n")
		return strings.Split(strings.ReplaceAll(s, "\r", "\n"), "\n")
	}
	expected, actual := lines(want), lines(got)
	for i := range min(len(expected), len(actual)) {
		if trim(expected[i]) != actual[i] {
			return fmt.Sprintf("line %d: want %q, got %q", i+1, trim(expected[i]), actual[i])
		}
	}
	if len(expected) != len(actual) {
		return fmt.Sprintf("want %d lines, got %d", len(expected), len(actual))
	}
	return ""
}
