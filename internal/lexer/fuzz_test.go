package lexer

import (
	"bytes"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil"
)

const lexerRangeControl = "\ufeffvar &begin := 'é'#10'it''s';\r\n{$I 'a'} &begin;"

func TestLexerRangeProbe(t *testing.T) {
	testutil.ReplayBoundedProbe(t, []byte(lexerRangeControl), checkLexerRanges)
}

func FuzzLexerRanges(f *testing.F) {
	for _, seed := range []string{
		"", lexerRangeControl, "\xff\x80Δ",
		"{$WARNING 'same'} {$I 'a'} {$I 'a'} {$I 'missing'}",
		"const A = 1+1; B = A*2; {$IF B = 4}yes{$ELSE}no{$ENDIF}",
		"const A = Unknown(); {$IF A}x{$ENDIF}",
		"// comment\x00tail", "'a'#0'b'", "'a\x00b'",
		"'''\n  洋\n  '''; #'\n  α\n  β'; \"🌍\r\nδ\"",
		"{$IFDEF TEST}(* a *){$IF False}x{$ENDIF}{$ELSE}// b\n{$ENDIF}",
		"{$I %LINENUM%} {$I %FILE%} {$I %BOGUS%} {$I}",
		"if 1 not in [0,2] then PrintLn((2+3)*4);",
		"$FF %101 0x1 3.14e-2 1..2 0bX",
		"{$FATAL 'stop'}tail", "'unterminated", strings.Repeat(";", 1024),
	} {
		f.Add([]byte(seed))
	}

	f.Fuzz(func(t *testing.T, data []byte) {
		// Nested directive bodies can be scanned repeatedly. Limit their
		// number as well as the bytes in the original input.
		if len(data) > 1024 || bytes.Count(data, []byte("{$")) > 8 {
			t.Skip()
		}
		testutil.RunBoundedProbe(t, "TestLexerRangeProbe", data)
	})
}

func checkLexerRanges(t *testing.T, data []byte) {
	// Includes are fixed, nonrecursive and never resolved on disk. Each
	// occurrence contributes its own offsets and at most one token per byte.
	const child = "{$WARNING 'same'}δ;"
	source := string(data)
	l := New(source, WithPreserveComments(true),
		WithIncludeResolver(mapIncludeResolver(map[string]string{"a": child})))
	root := strings.TrimPrefix(source, "\ufeff")
	mainPositions, childPositions := lexerPositions(root), lexerPositions(child)
	lastEnd := make(map[int]int)
	budget := len(root) + strings.Count(root, "{$")*len(child) + 1
	for range budget {
		peek := l.Peek(0)
		tok := l.NextToken()
		if tok != peek {
			t.Fatalf("Peek(0) = %#v, NextToken() = %#v", peek, tok)
		}

		occurrence, positions := 0, mainPositions
		if n := len(l.includeStack); n != 0 {
			occurrence, positions = l.includeStack[n-1].occurrence, childPositions
		}
		start, end := tok.Pos, tok.EndPos
		if start.Offset < lastEnd[occurrence] || end.Offset < start.Offset || end.Offset >= len(positions) {
			t.Fatalf("invalid range in source %d after byte %d (size %d): %#v", occurrence, lastEnd[occurrence], len(positions)-1, tok)
		}
		checkLexerTokenPositions(t, tok, positions, l.input, l.currentPos())
		if tok.Type == EOF {
			if !l.StoppedByFatal() && (occurrence != 0 || end.Offset != len(root)) {
				t.Fatalf("premature EOF in source %d: %#v", occurrence, tok)
			}
			return
		}
		if start.Offset == end.Offset {
			t.Fatalf("empty token range: %#v", tok)
		}
		lastEnd[occurrence] = end.Offset
	}
	t.Fatalf("no EOF in %d tokens", budget)
}

func checkLexerTokenPositions(t *testing.T, tok Token, positions []Position, source string, cursor Position) {
	t.Helper()
	start, end := tok.Pos, tok.EndPos
	// Substituted macros shift the start column to the directive name.
	// Their byte span still ends just after the original closing brace.
	first := positions[start.Offset]
	if tok.Type != EOF && strings.HasPrefix(source[start.Offset:], "{$") {
		first.Column += 2
	}
	if !first.IsValid() || start.Line != first.Line || start.Column != first.Column {
		t.Fatalf("invalid start at byte %d, want %v: %#v", start.Offset, first, tok)
	}
	want := positions[end.Offset]
	if !want.IsValid() || end.Line != want.Line || end.Column != want.Column || end != cursor || tok.End() != end {
		t.Fatalf("invalid end at byte %d, want %v: %#v", end.Offset, want, tok)
	}
}

// lexerPositions leaves interior UTF-8 bytes invalid. Like the scanner, range
// treats each malformed byte as a single replacement rune.
func lexerPositions(source string) []Position {
	positions := make([]Position, len(source)+1)
	pos := Position{Line: 1, Column: 1}
	for offset, r := range source {
		positions[offset] = pos
		pos.Column++
		if r == '\n' {
			pos.Line++
			pos.Column = 1
		}
	}
	positions[len(source)] = pos
	return positions
}
