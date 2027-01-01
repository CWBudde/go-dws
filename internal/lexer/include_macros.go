package lexer

import (
	"fmt"
	"strconv"
	"time"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// handleIncludeMacro recognizes expression includes before ordinary directive
// processing. Its scanner preserves the consumed-token HotPos used by DWScript
// when a closing percent or brace is missing, including EOF after the final '%'.
func (l *Lexer) handleIncludeMacro(raw string, startPos Position, terminated bool) bool {
	input := raw
	if terminated {
		input += "}"
	}
	scanner := New(input, WithRawComments(), WithPreserveComments(false))
	directive := scanner.NextToken()
	if !ident.Equal(directive.Literal, "i") && !ident.Equal(directive.Literal, "include") {
		return false
	}
	opening := scanner.NextToken()
	if opening.Type != PERCENT {
		return false
	}
	if l.isSkippingTokens() {
		l.noteSkippedDirective(startPos)
		l.skipIncludeMacro(scanner, opening, startPos)
		return true
	}
	macroPos := directiveTokenPosition(opening.Pos, startPos)
	name, last := readIncludeMacroName(scanner, opening)
	var replacement *Token
	if name == "" {
		l.addDirectiveDiagnostic("Include item expected", macroPos, SeverityError, "")
		tok := NewToken(STRING, "", directiveNameColumn(startPos))
		replacement = &tok // upstream simulates an empty string after this error
	} else {
		var known bool
		replacement, known = l.includeMacroValue(name, macroPos.Line, directiveNameColumn(startPos))
		if !known {
			l.addDirectiveDiagnostic(fmt.Sprintf("Include item %q unknown", name), macroPos, SeverityError, "")
			tok := NewToken(STRING, "", directiveNameColumn(startPos))
			replacement = &tok
		}
	}
	// Failed name/percent tests leave the inspected token current. Only EOF
	// falls back to the previously consumed token's HotPos.
	brace := scanner.Peek(0)
	if brace.Type != RBRACE {
		if brace.Type != EOF {
			last = brace
		}
		l.stopIncludeMacro(directiveTokenPosition(last.Pos, startPos))
		return true
	}
	l.directiveToken = replacement
	if l.visitInclude != nil && ident.Contains([]string{"file", "line", "linenum"}, name) {
		l.visitSource(IncludeDirective{Macro: ident.Normalize(name), Start: startPos.Offset})
	}
	return true
}

// Inactive switches skip their arguments without interpreting the macro, but
// ReadUntilEndOrElseSwitch still requires the closing brace before continuing.
func (l *Lexer) skipIncludeMacro(scanner *Lexer, last Token, startPos Position) {
	for tok := scanner.NextToken(); tok.Type != EOF; tok = scanner.NextToken() {
		if tok.Type == RBRACE {
			return
		}
		last = tok
	}
	l.stopIncludeMacro(directiveTokenPosition(last.Pos, startPos))
}

func (l *Lexer) stopIncludeMacro(pos Position) {
	l.addDirectiveDiagnostic(`"}" expected`, pos, SeverityError, "")
	l.directiveTruncated = true
	l.stopped = true
}

// readIncludeMacroName consumes successful name/percent tests only. A rejected
// token remains available to the following brace test, just as TestAny/TestDelete
// leave FTok.GetToken unchanged on failure.
func readIncludeMacroName(scanner *Lexer, opening Token) (string, Token) {
	if opening.Type != PERCENT {
		return "", opening
	}
	item := scanner.Peek(0)
	if item.Type == EOF {
		return "", opening
	}
	if item.Type != IDENT && item.Type != FUNCTION {
		return "", opening
	}
	scanner.NextToken()
	closing := scanner.Peek(0)
	if closing.Type == PERCENT {
		scanner.NextToken()
		return item.Literal, closing
	}
	return "", item
}

// directiveTokenPosition maps a directive-body scanner position to the source.
func directiveTokenPosition(pos, startPos Position) Position {
	if pos.Line == 1 {
		pos.Column += startPos.Column + 1
	}
	pos.Line += startPos.Line - 1
	pos.Offset += startPos.Offset + 2
	pos.Hints = startPos.Hints
	return pos
}

// WithMainFileName supplies the logical %MAINFILE% value independently of
// the paths used to resolve included files.
func WithMainFileName(name string) LexerOption {
	return func(l *Lexer) { l.mainFileName = name }
}

// MacroClock supplies the current instant for active time macros. A nil
// clock preserves the compiler's default system clock.
type MacroClock func() (time.Time, error)

type macroSettings struct {
	macroClock   MacroClock
	times        map[macroLocation]time.Time
	mainFileName string
}

type macroLocation struct {
	path               string
	occurrence, offset int
}

// WithMacroClock sets the clock used by %TIME%, %DATE% and %TIMESTAMP%.
func WithMacroClock(clock MacroClock) LexerOption {
	return func(l *Lexer) { l.macroClock = clock }
}

func (l *Lexer) macroTime(pos Position) time.Time {
	if l.visitInclude != nil {
		// Template expansion scans active directives before compilation.
		// Only the final parse should evaluate the time.
		return time.Time{}
	}
	if l.macroClock == nil {
		return time.Now()
	}
	// A rewind must reproduce the same tokens without calling the host
	// again. Separate splices of the same file remain distinct occurrences.
	key := macroLocation{path: l.currentIncludePath, offset: pos.Offset}
	if n := len(l.includeStack); n > 0 {
		key.occurrence = l.includeStack[n-1].occurrence
	}
	if now, ok := l.times[key]; ok {
		return now
	}
	now, err := l.macroClock()
	if err != nil {
		l.addDirectiveDiagnostic(err.Error(), pos, SeverityError, "")
	}
	if l.times == nil {
		l.times = make(map[macroLocation]time.Time)
	}
	l.times[key] = now.Local()
	return l.times[key]
}

func (l *Lexer) includeMacroValue(name string, line int, pos Position) (*Token, bool) {
	var value string
	kind := STRING
	switch ident.Normalize(name) {
	case "line":
		value = strconv.Itoa(line)
	case "linenum":
		value, kind = strconv.Itoa(line), INT
	case "time":
		value = l.macroTime(pos).Format("15:04:05")
	case "date":
		value = l.macroTime(pos).Format("2006-01-02")
	case "timestamp":
		value, kind = strconv.FormatInt(l.macroTime(pos).Unix(), 10), INT
	case "file":
		value = "*MainModule*"
		if depth := len(l.includeStack); depth > 0 {
			value = l.includeStack[depth-1].name
		}
	case "mainfile":
		value = l.mainFileName
	case "function":
		// Lookahead may scan past a routine boundary before the parser enters it.
		value, kind = "*Main*", FunctionMacro
	case "exeversion":
		return nil, true
	default:
		return nil, false
	}
	tok := NewToken(kind, value, pos)
	return &tok, true
}
