// Package lexer provides lexical analysis for DWScript source code.
// This file contains compiler directive support ({$DEFINE}, {$IFDEF}, {$IF}, etc.).
package lexer

import (
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// conditionalFrame represents a single level in the conditional compilation stack.
// It tracks whether the current conditional block is active and whether we've seen an {$ELSE}.
type conditionalFrame struct {
	cond         bool
	active       bool
	parentActive bool
	elseSeen     bool
	startPos     Position
	// skipPos is the argument's last token initially, then the most recently
	// encountered switch name while scanning an inactive branch. An EOF after
	// ordinary tokens reports this position; an EOF immediately after a switch
	// is reported by the caller at startPos instead.
	skipPos      Position
	skipHasToken bool
}

// ifValKind represents the kind of value in a $if expression.
type ifValKind int

const (
	ifValInvalid ifValKind = iota
	ifValBool
	ifValInt
	ifValString
)

// ifValue represents a value during $if expression evaluation.
type ifValue struct {
	strVal  string
	intVal  int64
	kind    ifValKind
	boolVal bool
}

// asBool converts an ifValue to a boolean for truthiness testing.
func (v ifValue) asBool() bool {
	switch v.kind {
	case ifValBool:
		return v.boolVal
	case ifValInt:
		return v.intVal != 0
	case ifValString:
		return v.strVal != ""
	default:
		return false
	}
}

// ConditionalDefines snapshots the active symbols after scanning the source.
// Unlike a directive, ConditionalDefined reads the final program-wide set.
func (l *Lexer) ConditionalDefines() []string {
	names := make([]string, 0, len(l.defines))
	for name := range l.defines {
		names = append(names, name)
	}
	return names
}

// isDefined reports whether name is a conditional-compilation symbol, i.e. whether it was
// introduced by {$DEFINE} (or is one of the built-ins) and not since removed by {$UNDEF}.
//
// This is deliberately narrower than isDeclared: DWScript's Defined() answers only the
// preprocessor question, while Declared() answers the symbol-table one.
func (l *Lexer) isDefined(name string) bool {
	_, ok := l.defines[ident.Normalize(name)]
	return ok
}

// isDeclared reports whether name has been declared in the source up to this point.
//
// It consults the heuristic declaration tracker (see declarations.go) plus the
// constants recorded by trackConst, so that both "type"/"var"/"const"/routine names and
// dotted member names such as TObject.Create resolve. Because both are fed from the
// forward-only token stream, the answer is the point-of-use one: a name declared later in
// the file is not visible here.
func (l *Lexer) isDeclared(name string) bool {
	if l.decls.isDeclared(name) {
		return true
	}
	_, ok := l.constants.values[ident.Normalize(name)]
	return ok
}

// define adds a symbol to the defines map.
func (l *Lexer) define(name string) {
	if name == "" {
		return
	}
	l.defines[ident.Normalize(name)] = struct{}{}
}

// undefine removes a symbol from the defines map.
func (l *Lexer) undefine(name string) {
	delete(l.defines, ident.Normalize(name))
}

// isSkippingTokens returns true if we're inside an inactive conditional block.
func (l *Lexer) isSkippingTokens() bool {
	for _, frame := range l.condStack {
		if !frame.active {
			return true
		}
	}
	return false
}

// processDirective handles compiler directives like {$DEFINE}, {$IFDEF}, {$IF}, etc.
//
//nolint:gocyclo // A flat switch over the compiler switches is clearer than dispatch indirection.
func (l *Lexer) processDirective() {
	startPos := l.currentPos()

	content, closePos := l.readDirectiveContent(startPos)
	if content == "" {
		return // error already reported
	}

	parts := strings.Fields(content)
	name := strings.ToLower(parts[0])
	if _, known := knownSwitches[name]; known {
		l.noteSkippedDirective(startPos)
	}
	parentActive := !l.isSkippingTokens()

	switch name {
	case "define", "undef", "ifdef", "ifndef":
		l.handleSymbolSwitch(name, content, parentActive, startPos, closePos)
	case "else":
		l.handleElse(startPos)
	case "endif", "ifend":
		l.handleEndIf(startPos)
	case "if":
		l.handleIf(content, parentActive, startPos)
		l.condStack[len(l.condStack)-1].skipPos = conditionalArgumentEnd(content, startPos)
	case "include", "i", "include_once":
		if l.visitInclude != nil && parentActive {
			l.visitFile(name, content, startPos)
		} else {
			l.handleInclude(name, content, parentActive, startPos, closePos)
		}
	case "hint":
		l.handleMessageDirective(content, parentActive, startPos, closePos, SeverityHint, "Hint", false)
	case "warning":
		l.handleMessageDirective(content, parentActive, startPos, closePos, SeverityWarning, "Warning", false)
	case "error":
		l.handleMessageDirective(content, parentActive, startPos, closePos, SeverityError, "Compile Error", false)
	case "fatal":
		l.handleMessageDirective(content, parentActive, startPos, closePos, SeverityError, "Compile Error", true)
	case "hints", "warnings":
		l.handleSwitchToggle(name, content, parentActive, startPos, closePos)
	case "r", "resource":
		l.handleStringSwitch(content, parentActive, startPos, closePos)
	case "filter", "f":
		if l.visitInclude != nil && parentActive {
			l.visitFile(name, content, startPos)
		}
	case "region", "endregion":
		// Editor structure only.
	default:
		// Gated on parentActive: an unknown switch inside a dead {$IFDEF} branch is
		// not reported (FailureScripts/switch_invalid3).
		if parentActive {
			l.reportUnknownSwitch(name, directiveNameColumn(startPos))
		}
	}
}

// readDirectiveContent reads the content of a compiler directive.
func (l *Lexer) readDirectiveContent(startPos Position) (string, Position) {
	// Consume "{$"
	l.readChar() // '{'
	l.readChar() // '$'

	var builder strings.Builder
	for l.ch != 0 && l.ch != '}' {
		builder.WriteRune(l.ch)
		if l.ch == '\n' {
			l.line++
			l.column = 0
		}
		l.readChar()
	}

	if l.ch == 0 {
		if l.handleIncludeMacro(builder.String(), startPos, false) {
			return "", l.currentPos()
		}
		l.reportUnterminatedDirective(builder.String(), startPos)
		return "", l.currentPos()
	}

	// The closing brace anchors "String expected" / "ON/OFF expected" diagnostics,
	// so capture it before it is consumed.
	closePos := l.currentPos()

	// consume closing '}'
	l.readChar()
	if l.handleIncludeMacro(builder.String(), startPos, true) {
		return "", closePos
	}

	content := strings.TrimSpace(builder.String())
	if content == "" {
		l.addError("empty compiler directive", startPos)
		return "", closePos
	}

	return content, closePos
}

// handleSymbolSwitch checks for a name token, leaving the symbol table
// unchanged on error. ReadInstrSwitch recovers with a true condition so
// malformed IFDEF and IFNDEF still balance and expose later diagnostics.
func (l *Lexer) handleSymbolSwitch(name, content string, parentActive bool, startPos, closePos Position) {
	cond := true
	pos := closePos
	if parentActive {
		scanner := New(content)
		scanner.NextToken() // switch name
		arg := scanner.NextToken()
		if arg.Type != EOF {
			pos = directiveTokenPosition(arg.Pos, startPos)
		}
		switch {
		case arg.Type != IDENT:
			l.addDirectiveDiagnostic("Name expected", pos, SeverityError, "")
		case name == "define":
			l.define(arg.Literal)
		case name == "undef":
			l.undefine(arg.Literal)
		default:
			cond = l.isDefined(arg.Literal) != (name == "ifndef")
		}
	}
	if name == "ifdef" || name == "ifndef" {
		l.condStack = append(l.condStack, conditionalFrame{
			cond: cond, parentActive: parentActive, active: parentActive && cond,
			startPos: startPos, skipPos: pos,
		})
	}
}

// handleElse handles {$ELSE} directives.
func (l *Lexer) handleElse(startPos Position) {
	if len(l.condStack) == 0 {
		l.addDirectiveDiagnostic("Unbalanced conditional directive",
			directiveNameColumn(startPos), SeverityError, "")
		return
	}
	top := &l.condStack[len(l.condStack)-1]
	if top.elseSeen {
		l.addDirectiveDiagnostic("Unfinished conditional directive",
			directiveNameColumn(startPos), SeverityError, "")
		return
	}
	top.elseSeen = true
	if top.parentActive {
		top.active = !top.cond
		if !top.active {
			top.startPos = startPos
			top.skipPos = directiveNameColumn(startPos)
			top.skipHasToken = false
		}
	} else {
		top.active = false
	}
}

// handleEndIf handles {$ENDIF} directives.
func (l *Lexer) handleEndIf(startPos Position) {
	if len(l.condStack) == 0 {
		l.addDirectiveDiagnostic("Unbalanced conditional directive",
			directiveNameColumn(startPos), SeverityError, "")
	} else {
		l.condStack = l.condStack[:len(l.condStack)-1]
	}
}

// handleIf evaluates an active condition using source positions from the directive.
func (l *Lexer) handleIf(content string, parentActive bool, startPos Position) {
	cond := false
	if parentActive {
		cond = l.evalIfExpression(content, startPos)
	}
	frame := conditionalFrame{
		cond:         cond,
		parentActive: parentActive,
		active:       parentActive && cond,
		startPos:     startPos,
	}
	l.condStack = append(l.condStack, frame)
}

// compareValues compares two ifValues using the specified operator.
func compareValues(op TokenType, left, right ifValue) bool {
	// integer comparison
	if left.kind == ifValInt && right.kind == ifValInt {
		return compareInts(op, left.intVal, right.intVal)
	}

	// string comparison
	if left.kind == ifValString && right.kind == ifValString {
		return compareStrings(op, left.strVal, right.strVal)
	}

	// fallback boolean truthiness
	return compareBools(op, left.asBool(), right.asBool())
}

// compareInts compares two integers using the specified operator.
func compareInts(op TokenType, left, right int64) bool {
	switch op {
	case EQ:
		return left == right
	case NOT_EQ:
		return left != right
	case LESS:
		return left < right
	case LESS_EQ:
		return left <= right
	case GREATER:
		return left > right
	case GREATER_EQ:
		return left >= right
	default:
		return false
	}
}

// compareStrings compares two strings using the specified operator.
func compareStrings(op TokenType, left, right string) bool {
	switch op {
	case EQ:
		return left == right
	case NOT_EQ:
		return left != right
	case LESS:
		return left < right
	case LESS_EQ:
		return left <= right
	case GREATER:
		return left > right
	case GREATER_EQ:
		return left >= right
	default:
		return false
	}
}

// compareBools compares two booleans using the specified operator.
func compareBools(op TokenType, left, right bool) bool {
	switch op {
	case EQ:
		return left == right
	case NOT_EQ:
		return left != right
	case LESS:
		return !left && right
	case LESS_EQ:
		return (!left && right) || left == right
	case GREATER:
		return left && !right
	case GREATER_EQ:
		return (left && !right) || left == right
	default:
		return false
	}
}
