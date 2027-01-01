package lexer

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestMacroClockRewind(t *testing.T) {
	const input = "{$I %TIMESTAMP%} {$I 'stamp'} {$I 'stamp'}"
	calls := 0
	clock := func() (time.Time, error) {
		calls++
		return time.Unix(int64(calls), 0), nil
	}
	l := New(input, WithMacroClock(clock), WithIncludeResolver(mapIncludeResolver(map[string]string{"stamp": "{$I %TIMESTAMP%}"})))
	state := l.SaveState()
	for range 2 {
		l.RestoreState(state)
		if got := collectLiterals(l); !slices.Equal(got, []string{"1", "2", "3"}) || calls != 3 {
			t.Errorf("macro values %v, reads %d", got, calls)
		}
	}
}

func TestMacroClockDiagnostics(t *testing.T) {
	const input = "{$IF False} {$I %TIME%} {$ENDIF} {$I %DATE%}"
	l := New(input, WithMacroClock(func() (time.Time, error) {
		return time.Time{}, errors.New("no clock")
	}))
	collectLiterals(l)
	if d := l.DirectiveDiagnostics(); len(d) != 1 || d[0].Message != "no clock" || d[0].Severity != SeverityError {
		t.Errorf("diagnostics: %v", d)
	}
	clockErr := errors.New("walk clock")
	visits := 0
	err := WalkIncludes(input, nil, false, func() (time.Time, error) { return time.Time{}, clockErr }, func(d IncludeDirective) (string, error) {
		visits++
		if d.Macro != "date" || d.Err != clockErr {
			t.Errorf("unexpected directive: %+v", d)
		}
		return "", d.Err
	})
	if err != clockErr || visits != 1 {
		t.Fatalf("walk: %v, visits=%d", err, visits)
	}
}

// Include substitutions use the active source's line counter, then resume the
// parent's counter when the include ends.
func TestIncludeMacro_SourceLines(t *testing.T) {
	files := map[string]string{"lines.inc": "{$I %LINENUM%}\n{$I %LINE%}"}
	l := New("\n{$I 'lines.inc'}\n{$I %LINENUM%}", WithIncludeResolver(mapIncludeResolver(files)))
	for _, want := range []struct {
		text string
		kind TokenType
	}{{"1", INT}, {"2", STRING}, {"3", INT}} {
		tok := l.NextToken()
		if tok.Type != want.kind || tok.Literal != want.text {
			t.Fatalf("token = %v %q, want %v %q", tok.Type, tok.Literal, want.kind, want.text)
		}
	}
	if tok := l.NextToken(); tok.Type != EOF || len(l.Errors()) != 0 {
		t.Fatalf("remaining token = %v, errors = %v", tok, l.Errors())
	}
}

func TestIncludeMacro_LookaheadAndRewind(t *testing.T) {
	l := New("{$I %LINENUM%} +\n{$I %LINE%}")
	state := l.SaveState()
	if tok := l.Peek(2); tok.Type != STRING || tok.Literal != "2" {
		t.Fatalf("lookahead = %v, want substituted line string", tok)
	}
	for i := 0; i < 2; i++ {
		l.RestoreState(state)
		if got := collectLiterals(l); !slices.Equal(got, []string{"1", "+", "2"}) {
			t.Fatalf("rewind %d = %v, want one copy of each substituted token", i, got)
		}
	}
}

// The substituted value can be shorter or longer than its directive, so only
// the directive itself is a usable source span.
func TestIncludeMacro_SourceSpans(t *testing.T) {
	for _, tt := range []struct{ source, literal, raw string }{
		{"{$I %LINENUM%} x", "1", "{$I %LINENUM%}"},
		{"{$I %FILE%}", "*MainModule*", "{$I %FILE%}"},
		{"{$I %BOGUS%} x", "", "{$I %BOGUS%}"},
		{"{$I} x", ";", "}"}, // statement boundary after a missing file name
	} {
		for _, lookahead := range []bool{false, true} {
			l := New(tt.source)
			if lookahead {
				l.Peek(1)
			}
			tok := l.NextToken()
			if tok.Literal != tt.literal {
				t.Fatalf("%q: literal = %q, want %q", tt.source, tok.Literal, tt.literal)
			}
			if start, end := tok.Pos.Offset, tok.End().Offset; end > len(tt.source) || tt.source[start:end] != tt.raw {
				t.Errorf("%q: span = [%d:%d], want %q", tt.source, start, end, tt.raw)
			}
		}
	}
}

func TestConditional_BooleanLiteralsSelectBranches(t *testing.T) {
	l := New("{$IF True} 1 {$ELSE} 2 {$ENDIF}\n{$IF False} 3 {$ELSE} 4 {$ENDIF}")
	if got := collectLiterals(l); !slices.Equal(got, []string{"1", "4"}) {
		t.Fatalf("branch tokens = %v, want true branch followed by false ELSE branch", got)
	}
}

func TestIncludeMacro_LogicalSourceNames(t *testing.T) {
	resolve := func(name, from string) (string, string, error) {
		if name == "dir/a.inc" && from == "" {
			return "{$I %FILE%} {$I 'b.inc'} {$I %FILE%}", "/root/dir/a.inc", nil
		}
		if name == "b.inc" && from == "/root/dir/a.inc" {
			return "{$I %FiLe%} {$INCLUDE %MAINFILE%}", "/root/dir/b.inc", nil
		}
		t.Fatalf("unexpected include %q from %q", name, from)
		return "", "", nil
	}
	l := New("{$I %FILE%} {$I 'dir/a.inc'} {$I %FILE%}", WithIncludeResolver(resolve))
	want := []string{"*MainModule*", "dir/a.inc", "b.inc", "", "dir/a.inc", "*MainModule*"}
	state := l.SaveState()
	for range 2 {
		if got := collectLiterals(l); !slices.Equal(got, want) {
			t.Fatalf("logical names = %q, want %q", got, want)
		}
		l.RestoreState(state)
	}
}
