package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/printer"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestUpstreamKeepsSyntax(t *testing.T) {
	for _, tt := range []struct{ name, source string }{
		{"terminator", "PrintLn(42);"},
		{"empty statements", ";;begin ;PrintLn(1);;end;;"},
		{"optional terminator", "begin PrintLn(1) end;"},
		{"grouped parameters", "procedure F(a,b:Integer);begin x:=a+b end;"},
		{"empty parameter list", "procedure P();begin end; P();"},
		{"grouping", "a:=(4-(2-1)); b:=-(-(-1));"},
		{"escapes", "var &begin:=$00aB; PrintLn(&begin, %010, 0xFe, 0.1e+10);"},
		{"strings", "s:='a''b'#13#10; b:=\"Hello\"; c:=#9\"abc\"#10;"},
		{"repeat", "repeat x:=x-1 until x=0;"},
		{"named program", "program Sample;begin PrintLn(42) end."},
	} {
		t.Run(tt.name, func(t *testing.T) { checkUpstreamSyntax(t, tt.source) })
	}
	for _, name := range []string{"class", "functions", "unit", "try", "function_params"} {
		t.Run(name, func(t *testing.T) {
			b, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "fixtures", "AutoFormat", name+".pas"))
			if err != nil {
				t.Fatal(err)
			}
			checkUpstreamSyntax(t, string(b))
		})
	}
}

// Compare exact source spellings as well as decoded values. In particular a
// lexer round trip alone cannot tell 'a' from "a" or x from &x.
func checkUpstreamSyntax(t *testing.T, source string) string {
	t.Helper()
	opts := printer.UpstreamOptions()
	path := filepath.Join(t.TempDir(), "copy.pas")
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	preview, err := FormatBytes([]byte(source), opts)
	if err != nil {
		t.Errorf("preview: %v", err)
	}
	if _, err := FormatFile(path, opts); err != nil {
		t.Fatalf("checked write: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, preview) {
		t.Fatalf("write %q, %v; preview %q", got, err, preview)
	}
	original, formatted := strings.TrimPrefix(source, "\uFEFF"), strings.TrimPrefix(string(got), "\uFEFF")
	a, b := lexer.New(source, lexer.WithRawComments()), lexer.New(string(got), lexer.WithRawComments())
	for {
		x, y := a.NextToken(), b.NextToken()
		if x.Type != y.Type {
			t.Fatalf("want %v, got %v", x, y)
		}
		if x.Type == token.EOF {
			break
		}
		if !x.Type.IsKeyword() {
			want, actual := original[x.Pos.Offset:x.End().Offset], formatted[y.Pos.Offset:y.End().Offset]
			if want != actual {
				t.Errorf("token at %v: want %q, got %q", x.Pos, want, actual)
			}
		}
	}
	if changed, err := FormatFile(path, opts); err != nil || changed {
		t.Fatalf("second write: changed=%t, err=%v", changed, err)
	}
	return string(got)
}

func TestUpstreamRefusals(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	// An included file would fail parsing if the formatter opened it.
	if err := os.WriteFile("part.inc", []byte("{$FATAL do not read}"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := checkUpstreamSyntax(t, "{$i 'part.inc'}\nx:=1;"); got != "{$i 'part.inc'}\nx := 1;\n" {
		t.Errorf("include control: %q", got)
	}
	for _, tc := range []struct{ name, source, reason string }{
		{"SimpleClass/newline", "type TMy=class  FField:Integer end;\n/*done", "comment"},
		{"SimpleClass/trailing", "type TMy=class public FField:Integer; end;/*done", "comment"},
		{"line macro", "PrintLn({$I %LINE%});", "expression include"},
		{"inactive macro", "{$if False}PrintLn({$include %LineNum%});{$endif}", "expression include"},
		{"unbalanced directive", "{$ifdef A}var n:=1;", "conditional"},
		{"unbalanced comment", "s:=1;(* keep", "comment"},
		{"malformed literal", "PrintLn('unfinished);", "string"},
		{"unparseable", "var v:=;", "Parse"},
		{"truncation", "x:=1;\x00// lost", "NUL"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "file.dws")
			if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
				t.Fatal(err)
			}
			opts := printer.UpstreamOptions()
			if out, err := FormatBytes([]byte(tc.source), opts); len(out) > 0 || err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("preview: %q, %v; want %q", out, err, tc.reason)
			}
			if changed, err := FormatFile(path, opts); changed || err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("write: changed=%t, %v; want %q", changed, err, tc.reason)
			}
			if out, err := os.ReadFile(path); err != nil || string(out) != tc.source {
				t.Errorf("file changed to %q, %v", out, err)
			}
		})
	}
}
