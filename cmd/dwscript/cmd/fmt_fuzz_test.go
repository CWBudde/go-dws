package cmd

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestFormatFuzzControls(t *testing.T) {
	for _, opts := range []printer.Options{printer.DetailedOptions(), printer.CompactOptions(), printer.MultilineOptions()} {
		got, err := printer.FormatSource("PrintLn('a'#0'b');", opts)
		if err != nil || got != "PrintLn(\"a\"#0\"b\");" {
			t.Fatalf("%s: escaped NUL: got %q, %v", opts.Style, got, err)
		}
		for _, tc := range []struct{ source, diagnostic string }{
			{"PrintLn(1);\x00PrintLn(2);", "Unexpected NUL byte at 1:12"},
			{"{$IFDEF TEST}PrintLn({$I %LINE%});{$ENDIF}", "cannot preserve expression include directive"},
		} {
			got, err := printer.FormatSource(tc.source, opts)
			if got != "" || err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("%s: %q: got %q, %v, want no output and %q", opts.Style, tc.source, got, err, tc.diagnostic)
			}
		}
	}
}

// FuzzFormatRoundTrip keeps every generated program in the checked formatter's
// supported grammar. Only quoted text and one byte-sized number come from the
// input directly. Nesting is fixed and no script is evaluated.
func FuzzFormatRoundTrip(f *testing.F) {
	const maxTextBytes = 96
	const header = "\uFEFF// Δ\r\n"

	f.Add("", byte(0), byte(1))
	f.Add("it's \"quoted\" 🌍", byte(1), byte(0))
	f.Add("\x00123\"\r\n\"4\x00", byte(10), byte(255))
	f.Add("\"\nline", byte(15), byte(8))
	f.Add("{$I %LINE%}", byte(4), byte(2))
	f.Add(strings.Repeat("\n", maxTextBytes), byte(5), byte(42))

	// Use apostrophes as input so the printer must re-encode quotes and
	// preserve the boundary between character codes and adjacent digits.
	escape := strings.NewReplacer("'", "''", "\x00", "'#0'", "\r", "'#13'", "\n", "'#10'")
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, value string, variant, n byte) {
		if len(value) > maxTextBytes {
			return
		}
		literal := "'" + escape.Replace(strings.ToValidUTF8(value, "\uFFFD")) + "'"
		name := []string{"i", "π", "&begin", "_2é"}[variant%4]
		operand := []string{"8-(4-1)", "- -1", "+ +1", "(1+2)*3"}[(variant/4)%4]
		branch := fmt.Sprintf("{$IFDEF TEST}  8 (* kept *) {$ELSE}%d{$ENDIF}", n)
		source := header + fmt.Sprintf("var %s:=%s;if %s not in [0,2] then PrintLn(%s,%s);",
			name, branch, name, literal, operand)

		tree, err := engine.Parse(source)
		if err != nil {
			t.Fatalf("parse generated source %q: %v", source, err)
		}
		want := formatExpressions(tree)
		for _, opts := range []printer.Options{printer.DetailedOptions(), printer.CompactOptions(), printer.MultilineOptions()} {
			formatted, err := printer.FormatSource(source, opts)
			if err != nil {
				t.Fatalf("%s: format %q: %v", opts.Style, source, err)
			}
			if !strings.HasPrefix(formatted, header) || !strings.Contains(formatted, branch) {
				t.Fatalf("%s: changed trivia in %q: %q", opts.Style, source, formatted)
			}
			reparsed, err := engine.Parse(formatted)
			if err != nil {
				t.Fatalf("%s: reparse %q: %v", opts.Style, formatted, err)
			}
			if got := formatExpressions(reparsed); !slices.Equal(got, want) {
				t.Fatalf("%s: %q: expressions changed from %q to %q", opts.Style, formatted, want, got)
			}
			if again, err := printer.FormatSource(formatted, opts); err != nil || again != formatted {
				t.Fatalf("%s: second formatting of %q returned %q, %v", opts.Style, formatted, again, err)
			}
		}
	})
}
