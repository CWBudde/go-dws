package codedom

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func TestSourceSpans(t *testing.T) {
	const input = "VaR &begin := #9\"φ\"#$0A; Foo(&begin, $ff);"
	src := parseSource("\uFEFF" + input)
	checkPieces(t, src, input, []string{"VaR", "&begin", ":=", "#9", "\"φ\"", "#$0A", ";", "Foo", "(", "&begin", ",", "$ff", ")", ";"})
	if len(src.program.Statements) != 2 {
		t.Fatalf("missing statements: %v", src.program)
	}
	decl, ok := src.program.Statements[0].(*ast.VarDeclStatement)
	if !ok || len(decl.Names) != 1 || decl.Names[0].Value != "begin" || decl.Value == nil {
		t.Fatalf("missing declaration: %v", src.program)
	}
	span := input[decl.Value.Pos().Offset:decl.Value.End().Offset]
	if span != "#9\"φ\"#$0A" {
		t.Errorf("literal span %q", span)
	}
	if p := src.parts[5].pos; p.Line != 1 || p.Column != 20 || p.Offset != 20 {
		t.Errorf("after φ: position %v, offset %d", p, p.Offset)
	}
}

func TestSourceComments(t *testing.T) {
	b, err := os.ReadFile("../../testdata/fixtures/DOMParser/const_comment.pas")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, code string
		want       []string
	}{
		{"const_comment", string(b), []string{"const [LF]", "{ hello } [LF]", "cWorld", "=", "3", ";", "// here [LF]", "// there [PL] [LF]", "const", "cTwo", "/* 2 */", "=", "2", ";"}},
		{"TailComment/1", "/* a", []string{"/* a [LF]"}},
		{"TailComment/2", "a(); // here", []string{"a", "(", ")", ";", "// here [LF]"}},
		{"TailComment/3", "a\n\n/* bla\nbla */", []string{"a [LF]", "/* bla\nbla */ [PL] [LF]"}},
		{"CRLF", "a; // here\r\n\t\r\n(* Foo *)\r\nb;", []string{"a", ";", "// here [LF]", "(* Foo *) [PL] [LF]", "b", ";"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkPieces(t, parseSource(tc.code), tc.code, tc.want)
		})
	}
}

func TestSourceSwitches(t *testing.T) {
	for _, tc := range []struct {
		name, code string
		want       []string
		statements int
	}{
		{"Conditionals/1", "{$ifdef a}b;{$endif}", []string{"{$ifdef", "a", "}", "b", ";", "{$endif", "}"}, 1},
		{"Conditionals/2", "{$ifdef a}{$define a}{$endif}", []string{"{$ifdef", "a", "}", "{$define", "a", "}", "{$endif", "}"}, 0},
		{"Conditionals/3", "a := {$ifdef TEST}{$endif}1;", []string{"a", ":=", "{$ifdef", "TEST", "}", "{$endif", "}", "1", ";"}, 1},
		{"both branches", "{$IF False}F();{$ELSE}G();{$ENDIF}", []string{"{$IF", "False", "}", "F", "(", ")", ";", "{$ELSE", "}", "G", "(", ")", ";", "{$ENDIF", "}"}, 2},
		{"inert", "{$I 'none.pas'}{$FATAL 'stop'}\nMissing(Unknown);", []string{"{$I", "'none.pas'", "}", "{$FATAL", "'stop'", "} [LF]", "Missing", "(", "Unknown", ")", ";"}, 1},
		{"quoted", "a := '{$ifdef A}';", []string{"a", ":=", "'{$ifdef A}'", ";"}, 1},
		{"multiline", "{$IF (α\n and β)}\nb", []string{"{$IF", "(", "α [LF]", "and", "β", ")", "} [LF]", "b"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := parseSource(tc.code)
			checkPieces(t, src, tc.code, tc.want)
			if len(src.program.Statements) != tc.statements {
				t.Fatalf("got %d statements, want %d", len(src.program.Statements), tc.statements)
			}
		})
	}
}

func TestSourceErrors(t *testing.T) {
	for _, code := range []string{"{$ifdef A", "{$}", "{$42}", "a := 'oops", "x;\x00y", "x := )"} {
		if src := parseSource(code); len(src.messages) == 0 {
			t.Errorf("%q: lexical or syntactic error lost", code)
		}
	}
}

func checkPieces(t *testing.T, src *source, input string, want []string) {
	t.Helper()
	if len(src.messages) != 0 {
		t.Errorf("unexpected messages: %v", src.messages)
	}
	var got []string
	end := 0
	for _, p := range src.parts {
		if p.pos.Offset < end || p.end.Offset <= p.pos.Offset || p.end.Offset > len(input) {
			t.Fatalf("invalid source extent: %+v after %d", p, end)
		}
		if gap := strings.TrimSpace(input[end:p.pos.Offset]); gap != "" {
			t.Errorf("lost %q", gap)
		}
		if raw := input[p.pos.Offset:p.end.Offset]; raw != p.text {
			t.Errorf("got %q, want raw %q", p.text, raw)
		}
		end = p.end.Offset
		text := strings.TrimSuffix(p.text, "\r")
		if strings.HasPrefix(text, "{$") && p.kind != token.SWITCH {
			t.Errorf("%q not a switch", p.text)
		}
		if p.preLine {
			text += " [PL]"
		}
		if p.lineFeed {
			text += " [LF]"
		}
		got = append(got, text)
	}
	if gap := strings.TrimSpace(input[end:]); gap != "" {
		t.Errorf("lost tail %q", gap)
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
