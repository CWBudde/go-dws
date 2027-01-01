package lexer

import (
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// directiveNameColumn returns the column DWScript anchors a directive diagnostic to.
// startPos is the position of the opening '{', and the message is reported at the
// directive name, i.e. just past "{$".
func directiveNameColumn(startPos Position) Position {
	pos := startPos
	pos.Column += 2
	return pos
}

// directiveArgument returns the raw text following the directive name in content.
//
// The caller must not use strings.Fields for this: a quoted message such as
// {$HINT 'first hint'} contains spaces and would be truncated at the first one.
func directiveArgument(content string) string {
	trimmed := strings.TrimSpace(content)
	idx := strings.IndexFunc(trimmed, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	if idx < 0 {
		return ""
	}
	return strings.TrimSpace(trimmed[idx:])
}

// unquoteDirectiveString decodes a DWScript string literal delimited by single or double
// quotes; both are accepted, e.g. {$FATAL 'done'} and {$FATAL "done"}.
//
// A quote inside the literal is escaped by doubling it, so {$HINT 'it”s ready'} carries
// the message "it's ready". An undoubled inner quote is not a valid literal.
// It reports whether arg was a well-formed quoted string.
func unquoteDirectiveString(arg string) (string, bool) {
	if len(arg) < 2 {
		return "", false
	}
	quote := arg[0]
	if quote != '\'' && quote != '"' {
		return "", false
	}
	if arg[len(arg)-1] != quote {
		return "", false
	}

	body := arg[1 : len(arg)-1]
	var out strings.Builder
	out.Grow(len(body))
	for i := 0; i < len(body); i++ {
		if body[i] == quote {
			if i+1 >= len(body) || body[i+1] != quote {
				return "", false
			}
			i++
		}
		out.WriteByte(body[i])
	}
	return out.String(), true
}

// handleMessageDirective implements the DWScript message directives {$HINT}, {$WARNING},
// {$ERROR} and {$FATAL}.
//
// The message text is emitted verbatim (unquoted) with the standard position suffix,
// anchored at the directive name. {$ERROR} and {$FATAL} share the "Compile Error" prefix
// and differ only in whether compilation continues: {$FATAL} stops tokenizing immediately,
// so nothing after it is compiled, while messages recorded before it are retained.
//
// A directive inside an inactive conditional branch emits nothing.
func (l *Lexer) handleMessageDirective(
	content string,
	parentActive bool,
	startPos, closePos Position,
	severity Severity,
	prefix string,
	stop bool,
) {
	if !parentActive {
		return
	}
	if !l.severityEnabled(severity) {
		// {$HINTS OFF} / {$WARNINGS OFF} suppress the message entirely. {$ERROR} and
		// {$FATAL} are not switchable, and a malformed argument is still a syntax
		// error, so only the message itself is gated.
		return
	}

	arg := directiveArgument(content)
	message, ok := unquoteDirectiveString(arg)
	if !ok {
		// A missing or unquoted argument is a syntax error anchored at the closing
		// brace. {$FATAL} still stops, even when its argument is invalid.
		l.recordDiagnostic(LexerError{
			Message: "String expected", Pos: directiveArgPosition(content, startPos, closePos),
			Severity: SeverityError, Directive: true, Stop: stop,
		})
		return
	}

	namePos := directiveNameColumn(startPos)
	rendered := fmt.Sprintf("%s: %s [line: %d, column: %d]", prefix, message, namePos.Line, namePos.Column)
	l.recordDiagnostic(LexerError{
		Message: message, Pos: namePos, Severity: severity, Rendered: rendered,
		Directive: true, Stop: stop,
	})
}

// handleSwitchToggle implements the plural on/off switches {$HINTS} and {$WARNINGS}.
// HINTS additionally accepts NORMAL, STRICT, and PEDANTIC; ON restores the
// configured compiler level. Inactive branches leave the setting unchanged.
func (l *Lexer) handleSwitchToggle(name, content string, parentActive bool, startPos, closePos Position) {
	if !parentActive {
		return
	}

	arg := directiveArgument(content)
	normalized := ident.Normalize(arg)
	switch normalized {
	case "on", "off", "normal", "strict", "pedantic":
		l.setSeveritySwitch(name, normalized != "off")
		if ident.Equal(name, "hints") {
			switch normalized {
			case "on":
				l.hintsLevel = token.HintLevelDefault
			case "off":
				l.hintsLevel = token.HintLevelDisabled
			case "normal":
				l.hintsLevel = token.HintLevelNormal
			case "strict":
				l.hintsLevel = token.HintLevelStrict
			case "pedantic":
				l.hintsLevel = token.HintLevelPedantic
			}
		}
		return
	default:
		l.addDirectiveDiagnostic("ON/OFF expected",
			directiveArgPosition(content, startPos, closePos), SeverityError, "")
	}
}

// handleStringSwitch implements switches whose argument must be a quoted string,
// such as {$R 'file'}.
func (l *Lexer) handleStringSwitch(content string, parentActive bool, startPos, closePos Position) {
	if !parentActive {
		return
	}
	if _, ok := unquoteDirectiveString(directiveArgument(content)); !ok {
		l.addDirectiveDiagnostic("String expected",
			directiveArgPosition(content, startPos, closePos), SeverityError, "")
	}
}

// knownSwitches lists the compiler switches the lexer recognizes. An unterminated
// directive names its switch before the missing '}' is reported, and an unrecognized
// name is reported as an unknown switch instead.
var knownSwitches = map[string]struct{}{
	"define": {}, "undef": {}, "ifdef": {}, "ifndef": {}, "else": {}, "endif": {},
	"ifend": {}, "if": {}, "include": {}, "i": {}, "include_once": {}, "filter": {},
	"f": {}, "hint": {}, "hints": {}, "warning": {}, "warnings": {}, "error": {},
	"fatal": {}, "region": {}, "endregion": {}, "r": {}, "resource": {},
}

// directiveArgPosition returns the position a directive's argument diagnostic anchors to:
// the start of the argument when there is one, and the closing brace otherwise.
//
//	{$HINTS BUGGED}  -> the argument   ("ON/OFF expected" at BUGGED)
//	{$HINTS}         -> the brace      ("ON/OFF expected" at })
func directiveArgPosition(content string, startPos, closePos Position) Position {
	trimmed := strings.TrimSpace(content)
	idx := strings.IndexFunc(trimmed, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	})
	if idx < 0 {
		return closePos
	}
	offset := idx
	for offset < len(trimmed) && (trimmed[offset] == ' ' || trimmed[offset] == '\t') {
		offset++
	}
	if offset >= len(trimmed) {
		return closePos
	}
	pos := directiveNameColumn(startPos)
	pos.Column += offset
	return pos
}

// reportUnterminatedDirective emits the DWScript diagnostics for a directive whose
// closing '}' is missing.
//
// DWScript validates the switch name before it looks for the brace, so an unknown
// switch reports only "Compiler switch "X" unknown". A recognized switch reports
// `"}" expected`, anchored at its argument when it has one and at the switch name
// otherwise. {$INCLUDE} additionally reports its missing file name first.
func (l *Lexer) reportUnterminatedDirective(raw string, startPos Position) {
	// An unterminated directive swallows the rest of the file, so any conditional
	// still open is a consequence of it rather than a separate defect.
	l.directiveTruncated = true

	namePos := directiveNameColumn(startPos)

	name, argOffset := splitDirectiveArgument(raw)
	normalized := ident.Normalize(strings.TrimSpace(name))
	if normalized == "" {
		l.addDirectiveDiagnostic(`"}" expected`, namePos, SeverityError, "")
		return
	}

	if _, ok := knownSwitches[normalized]; !ok {
		l.reportUnknownSwitch(strings.TrimSpace(name), namePos)
		return
	}

	if normalized == "include" || normalized == "i" || normalized == "include_once" {
		if strings.TrimSpace(raw[argOffset:]) == "" {
			l.addDirectiveDiagnostic("Name of include file expected", namePos, SeverityError, "")
		}
	}

	// ReadInstrSwitch reads an active IF expression before testing its closing
	// brace. A right parenthesis in operand position stops that read. Inactive
	// branches skip the expression and still require the brace.
	if normalized == "if" && !l.isSkippingTokens() {
		scanner := New(raw)
		scanner.NextToken() // IF
		scanner.skipWhitespace()
		if scanner.ch == ')' {
			l.recordDiagnostic(LexerError{
				Message: "Expression expected", Pos: directiveTokenPosition(scanner.currentPos(), startPos),
				Severity: SeverityError, Directive: true, Stop: true,
			})
			return
		}
	}

	// The brace is expected where the argument starts, or at the switch name when the
	// directive has no argument.
	bracePos := namePos
	if strings.TrimSpace(raw[argOffset:]) != "" {
		bracePos.Column = namePos.Column + argOffset
	}
	l.addDirectiveDiagnostic(`"}" expected`, bracePos, SeverityError, "")
}

func splitDirectiveArgument(raw string) (string, int) {
	name := raw
	argOffset := len(raw)
	if idx := strings.IndexFunc(raw, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}); idx >= 0 {
		name = raw[:idx]
		argOffset = idx
		for argOffset < len(raw) && (raw[argOffset] == ' ' || raw[argOffset] == '\t') {
			argOffset++
		}
	}

	return name, argOffset
}

// reportUnbalancedConditionals reports conditional directives still open at end of input.
// Active branches retain their opening directive. Inactive scans use the last
// switch or condition token only when real skipped tokens followed it.
func (l *Lexer) reportUnbalancedConditionals() {
	if len(l.condStack) == 0 || l.directiveTruncated {
		l.condStack = nil
		return
	}
	frame := l.condStack[len(l.condStack)-1]
	pos := directiveNameColumn(frame.startPos)
	if inactive := l.inactiveConditional(); inactive != nil {
		pos = directiveNameColumn(inactive.startPos)
		if inactive.skipHasToken && inactive.skipPos.Line != 0 {
			pos = inactive.skipPos
		}
		// Upstream's inactive-branch EOF is AddCompilerStop, so the parser must
		// not diagnose the enclosing constructs truncated by that stop.
		l.stopped = true
	}
	l.recordDiagnostic(LexerError{
		Message: "Unbalanced conditional directive", Pos: pos, Severity: SeverityError,
		Directive: true, AtEOF: true,
	})
	l.condStack = nil
}

// severityEnabled reports whether a message directive of this severity is currently
// switched on. Errors are not switchable.
func (l *Lexer) severityEnabled(severity Severity) bool {
	switch severity {
	case SeverityHint:
		return l.hintsEnabled
	case SeverityWarning:
		return l.warningsEnabled
	default:
		return true
	}
}

// setSeveritySwitch applies a {$HINTS} or {$WARNINGS} toggle. DWScript's hint levels
// (NORMAL, STRICT, PEDANTIC) all mean "on" as far as the directive messages go; the
// analyzer's own hint level is a separate concern.
func (l *Lexer) setSeveritySwitch(name string, enabled bool) {
	switch ident.Normalize(name) {
	case "hints":
		l.hintsEnabled = enabled
	case "warnings":
		l.warningsEnabled = enabled
	}
}

// reportUnknownSwitch keeps the switch position for both closed and truncated directives.
func (l *Lexer) reportUnknownSwitch(name string, pos Position) {
	l.recordDiagnostic(LexerError{
		Message: fmt.Sprintf("Compiler switch %q unknown", strings.ToUpper(name)),
		Pos:     pos, Severity: SeverityError, Directive: true, UnknownSwitch: true,
	})
}

// WarningsEnabled reports the warning switch at the current scanner position.
func (l *Lexer) WarningsEnabled() bool { return l.severityEnabled(SeverityWarning) }
