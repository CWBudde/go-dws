package lexer

import (
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Compiler directive support (defines, conditionals, etc.) is implemented in directives.go

// Lexer represents a lexical scanner for DWScript source code.
//
// # Unicode and Column Positions
//
// The lexer handles UTF-8 encoded source code correctly. Column positions are
// reported as rune counts, not byte offsets or display widths.
//
// Important characteristics:
//   - "column" represents the count of Unicode code points (runes) from the start of the line
//   - Multi-byte UTF-8 sequences (like emoji 🚀, Greek Δ, or Chinese 中) each count as 1 column
//   - This differs from display width: emoji may render as 2 cells, but count as 1 column
//   - Combining characters are counted as separate runes
//
// This design choice prioritizes:
//   - Simplicity: rune counting is straightforward and well-defined
//   - Performance: no need to calculate complex display widths
//   - Consistency: same behavior across all Unicode characters
//
// Trade-off: Error messages may not align perfectly with visual column positions
// in terminals when emoji or wide characters are present, but positions are
// consistent and reproducible.
//
// Examples:
//   - "var x" → 'x' is at column 5 (5 runes: v, a, r, space, x)
//   - "var Δ" → 'Δ' is at column 5 (5 runes, Δ is a single multi-byte rune)
//   - "// 🚀" → '🚀' is at column 4 (4 runes: /, /, space, 🚀)
type Lexer struct {
	hintsLevel         token.HintLevel
	includeResolver    IncludeResolver
	visitInclude       func(IncludeDirective) (string, error)
	decls              *declTracker
	constants          constTracker
	defines            map[string]struct{}
	includedPaths      map[string]struct{}
	includeNames       map[includeRequest]string
	input              string
	mainFileName       string
	currentIncludePath string
	includeErrors      []LexerError
	directiveDiags     []LexerError
	seenDiagnostics    map[diagnosticKey]struct{}
	directiveToken     *Token
	includeStack       []includeFrame
	condStack          []conditionalFrame
	errors             []LexerError
	tokenBuffer        []Token
	position           int
	readPosition       int
	includeCount       int
	line               int
	column             int
	ch                 rune
	preserveComments   bool
	filterScript       bool
	rawComments        bool
	literalPieces      bool
	tracing            bool
	// stopped is set by fatal lexical errors and directive compiler stops:
	// tokenization ends immediately, so nothing after the stop is compiled.
	stopped bool
	// directiveTruncated records that a directive was left unterminated, which
	// suppresses the follow-on unbalanced-conditional report.
	directiveTruncated bool
	// hintsEnabled and warningsEnabled are toggled by {$HINTS} and {$WARNINGS} and gate
	// whether {$HINT} and {$WARNING} record a diagnostic. Both start enabled.
	hintsEnabled    bool
	warningsEnabled bool
}

// LexerState represents the complete state of the Lexer at a specific point in time.
// It can be saved and restored to enable backtracking during parsing.
// This allows for efficient save/restore operations during lookahead.
type LexerState struct {
	constants     constTracker
	hintsLevel    token.HintLevel
	decls         *declTracker
	includedPaths map[string]struct{}
	includeNames  map[includeRequest]string
	// stopped and directiveTruncated are directive side effects. A speculative read
	// that runs past a {$FATAL} would otherwise leave the lexer permanently stopped,
	// so the real parse would see an immediate EOF and lose every token in between.
	// The {$HINTS}/{$WARNINGS} switches are rewound for the same reason.
	stopped            bool
	directiveTruncated bool
	hintsEnabled       bool
	warningsEnabled    bool
	defines            map[string]struct{}
	currentIncludePath string
	input              string
	includeStack       []includeFrame
	condStack          []conditionalFrame
	tokenBuffer        []Token
	directiveToken     *Token
	includeCount       int
	position           int
	readPosition       int
	line               int
	column             int
	ch                 rune
}

// LexerOption is a function that configures a Lexer.
// Options are applied during lexer creation via New().
type LexerOption func(*Lexer)

// WithDefines adds compiler conditional symbols before scanning source.
func WithDefines(names ...string) LexerOption {
	return func(l *Lexer) {
		for _, name := range names {
			if name != "" {
				l.defines[ident.Normalize(name)] = struct{}{}
			}
		}
	}
}

// WithPreserveComments enables or disables comment preservation.
// When enabled, the lexer will return COMMENT tokens instead of skipping comments.
// This is useful for formatters and documentation tools that need to preserve comments.
func WithPreserveComments(preserve bool) LexerOption {
	return func(l *Lexer) {
		l.preserveComments = preserve
	}
}

// WithRawComments returns comments and compiler directives as COMMENT tokens.
// Source tools can inspect the original text before includes or conditionals run.
func WithRawComments() LexerOption {
	return func(l *Lexer) {
		l.preserveComments = true
		l.rawComments = true
	}
}

// WithLiteralPieces gives source tools one span per quoted string or
// character code. The compiler normally concatenates adjacent pieces.
func WithLiteralPieces() LexerOption {
	return func(l *Lexer) { l.literalPieces = true }
}

// WithIncludeResolver configures how {$INCLUDE 'file'} / {$I 'file'} /
// {$INCLUDE_ONCE 'file'} directives resolve and load their referenced files.
// When no resolver is set, include directives are ignored (their content is not
// spliced into the token stream).
func WithIncludeResolver(resolver IncludeResolver) LexerOption {
	return func(l *Lexer) {
		l.includeResolver = resolver
	}
}

// WithTracing enables or disables debug tracing output.
// When enabled, the lexer may output debug information about its operation.
// This is useful for debugging lexer behavior during development.
func WithTracing(trace bool) LexerOption {
	return func(l *Lexer) {
		l.tracing = trace
	}
}

// New creates a new Lexer for the given input string with optional configuration.
// Automatically detects and strips UTF-8 BOM (0xEF 0xBB 0xBF) if present at the start.
// This matches the behavior of the original DWScript which strips BOMs during file reading.
//
// Options can be provided to configure the lexer:
//   - WithPreserveComments(true): Return COMMENT tokens instead of skipping them
//   - WithTracing(true): Enable debug tracing output
//
// Example:
//
//	l := New(input, WithPreserveComments(true), WithTracing(false))
func New(input string, opts ...LexerOption) *Lexer {
	// Strip UTF-8 BOM if present (matches DWScript behavior)
	// UTF-8 BOM: EF BB BF (239 187 191)
	if len(input) >= 3 &&
		input[0] == 0xEF &&
		input[1] == 0xBB &&
		input[2] == 0xBF {
		input = input[3:]
	}

	l := &Lexer{
		input:  input,
		line:   1,
		column: 0,
		defines: map[string]struct{}{
			ident.Normalize("DWSCRIPT"): {},
		},
		decls:           newDeclTracker(),
		hintsEnabled:    true,
		warningsEnabled: true,
	}

	// Apply options
	for _, opt := range opts {
		opt(l)
	}

	l.readChar() // Initialize first character
	return l
}

// readChar advances the lexer to the next character in the input.
// Properly handles UTF-8 multi-byte sequences and detects invalid UTF-8.
func (l *Lexer) readChar() {
	if l.readPosition >= len(l.input) {
		l.ch = 0 // EOF
		l.position = l.readPosition
		l.column++
	} else {
		r, size := utf8.DecodeRuneInString(l.input[l.readPosition:])
		// Update state first so currentPos() returns the correct position
		l.ch = r
		l.position = l.readPosition
		l.readPosition += size
		l.column++
		// A zero decoded from the source is not our synthetic EOF. Report
		// it here so comments, strings and includes cannot hide truncation.
		// The legal #0 escape is decoded later, inside a literal.
		if r == 0 {
			l.recordDiagnostic(LexerError{
				Message: "Unexpected NUL byte", Pos: l.currentPos(), Severity: SeverityError, Stop: true,
			})
		}
		// Check for invalid UTF-8 encoding after updating position
		if r == utf8.RuneError && size == 1 {
			l.addError("invalid UTF-8 encoding", l.currentPos())
		}
	}
}

// peekChar returns the next character without advancing the position.
// Properly handles UTF-8 multi-byte sequences.
func (l *Lexer) peekChar() rune {
	if l.readPosition >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[l.readPosition:])
	return r
}

// peekCharN returns the character n positions ahead without advancing.
// Properly handles UTF-8 multi-byte sequences by counting runes, not bytes.
func (l *Lexer) peekCharN(n int) rune {
	pos := l.readPosition
	// Skip n-1 runes to get to the nth position
	for i := 0; i < n-1 && pos < len(l.input); i++ {
		_, size := utf8.DecodeRuneInString(l.input[pos:])
		pos += size
	}
	if pos >= len(l.input) {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(l.input[pos:])
	return r
}

// matchAndConsume checks if the next character matches the expected rune.
// If it matches, advances the lexer position and returns true.
// If it doesn't match, leaves the lexer position unchanged and returns false.
// Optimized to decode the UTF-8 rune only once instead of twice.
func (l *Lexer) matchAndConsume(expected rune) bool {
	var r rune
	var size int

	if l.readPosition >= len(l.input) {
		r = 0 // EOF
		size = 0
	} else {
		r, size = utf8.DecodeRuneInString(l.input[l.readPosition:])
	}

	if r == expected {
		// Update state first so currentPos() returns the correct position
		l.ch = r
		l.position = l.readPosition
		l.readPosition += size
		l.column++
		// Check for invalid UTF-8 encoding after updating position (only for non-EOF)
		if r == utf8.RuneError && size == 1 {
			l.addError("invalid UTF-8 encoding", l.currentPos())
		}
		return true
	}
	return false
}

// currentPos returns the current Position for token creation.
func (l *Lexer) currentPos() Position {
	return Position{
		Hints:  l.hintsLevel,
		Line:   l.line,
		Column: l.column,
		Offset: l.position,
	}
}

// Input returns the source code being tokenized.
//
// Deprecated: Use Peek(n) for token lookahead instead of creating temporary lexers.
// This method is kept for backward compatibility but may be removed in a future version.
func (l *Lexer) Input() string {
	return l.input
}

// Errors returns all accumulated lexer errors.
// This allows the parser to check for lexical errors after tokenization.
func (l *Lexer) Errors() []LexerError {
	return l.errors
}

// IncludeErrors returns the subset of lexer errors produced while resolving
// {$INCLUDE} directives (e.g. a missing or unreadable include file). These are
// surfaced as fatal front-end diagnostics, unlike other lexer errors which remain
// advisory, so a script with a broken include fails to compile rather than running
// with the include content silently dropped.
func (l *Lexer) IncludeErrors() []LexerError {
	return l.includeErrors
}

// StoppedByFatal reports whether tokenization ended early at a directive compiler
// stop, including {$FATAL}, malformed expression includes and inactive-branch EOF.
// The parser uses this to tell a real end of input from a truncated one: diagnostics it
// would raise at the synthetic EOF are artifacts of the truncation, not defects in the
// source, and DWScript does not report them.
func (l *Lexer) StoppedByFatal() bool {
	return l.stopped
}

// SaveState captures the current lexer state for later restoration.
// This is useful for lookahead operations and parser backtracking.
// Deep copies the tokenBuffer to prevent corruption during speculative parsing.
func (l *Lexer) SaveState() LexerState {
	// Deep copy the token buffer to preserve lookahead state
	bufferCopy := make([]Token, len(l.tokenBuffer))
	copy(bufferCopy, l.tokenBuffer)

	definesCopy := make(map[string]struct{}, len(l.defines))
	for k, v := range l.defines {
		definesCopy[k] = v
	}

	stackCopy := make([]conditionalFrame, len(l.condStack))
	copy(stackCopy, l.condStack)

	// The include stack and the current input must be captured so backtracking that
	// spans an {$INCLUDE} boundary rewinds to the correct file and position.
	var includeStackCopy []includeFrame
	if l.includeStack != nil {
		includeStackCopy = make([]includeFrame, len(l.includeStack))
		copy(includeStackCopy, l.includeStack)
	}
	return LexerState{
		constants:          l.constants.clone(),
		hintsLevel:         l.hintsLevel,
		position:           l.position,
		readPosition:       l.readPosition,
		ch:                 l.ch,
		line:               l.line,
		column:             l.column,
		tokenBuffer:        bufferCopy,
		directiveToken:     l.directiveToken,
		defines:            definesCopy,
		condStack:          stackCopy,
		input:              l.input,
		includeStack:       includeStackCopy,
		includedPaths:      maps.Clone(l.includedPaths),
		includeNames:       maps.Clone(l.includeNames),
		currentIncludePath: l.currentIncludePath,
		includeCount:       l.includeCount,
		decls:              l.decls.clone(),
		stopped:            l.stopped,
		directiveTruncated: l.directiveTruncated,
		hintsEnabled:       l.hintsEnabled,
		warningsEnabled:    l.warningsEnabled,
	}
}

// RestoreState restores the lexer to a previously saved state.
// This is used after lookahead operations or parser backtracking to return to the original position.
// Restores the tokenBuffer to prevent token duplication or skipping.
func (l *Lexer) RestoreState(s LexerState) {
	l.constants = s.constants.clone()
	l.hintsLevel = s.hintsLevel
	l.position = s.position
	l.readPosition = s.readPosition
	l.ch = s.ch
	l.line = s.line
	l.column = s.column
	l.tokenBuffer = s.tokenBuffer
	l.directiveToken = s.directiveToken
	l.defines = s.defines
	l.condStack = s.condStack
	l.input = s.input
	l.includeStack = s.includeStack
	l.includedPaths = s.includedPaths
	l.includeNames = s.includeNames
	l.currentIncludePath = s.currentIncludePath
	l.includeCount = s.includeCount
	// Cloned again so restoring the same saved state twice cannot alias a tracker that
	// the first restore went on to mutate.
	l.decls = s.decls.clone()
	l.stopped = s.stopped
	l.directiveTruncated = s.directiveTruncated
	l.hintsEnabled = s.hintsEnabled
	l.warningsEnabled = s.warningsEnabled
}

// Peek returns the token n positions ahead without consuming it.
// Peek(0) returns the next token (same as NextToken would return).
// Peek(1) returns the token after that, etc.
// Tokens are buffered lazily as needed.
// This eliminates the need for creating temporary lexers for lookahead.
func (l *Lexer) Peek(n int) Token {
	// Ensure we have buffered enough tokens
	for len(l.tokenBuffer) <= n {
		// Generate and buffer the next token
		tok := l.scanToken()
		l.tokenBuffer = append(l.tokenBuffer, tok)
	}

	return l.tokenBuffer[n]
}

// SetPreserveComments enables or disables comment preservation.
// When enabled, the lexer will return COMMENT tokens instead of skipping comments.
// This is useful for formatters and documentation tools that need to preserve comments.
func (l *Lexer) SetPreserveComments(preserve bool) {
	l.preserveComments = preserve
}

// PreserveComments returns the current comment preservation setting.
func (l *Lexer) PreserveComments() bool {
	return l.preserveComments
}

// readLineComment reads a line comment starting with //.
// Returns the comment text including the // prefix.
func (l *Lexer) readLineComment() string {
	startPos := l.position
	// Read until end of line or EOF
	for l.ch != '\n' && l.ch != 0 {
		l.readChar()
	}
	return l.input[startPos:l.position]
}

// readBlockComment reads a block comment enclosed in { } or (* *).
// style: '{' for {} comments, '(' for (* *) comments
// Returns the comment text including delimiters, and true if properly terminated.
func (l *Lexer) readBlockComment(style rune) (string, bool) {
	startPos := l.position

	if style == '{' {
		l.readChar() // skip {
		for l.ch != 0 {
			if l.ch == '}' {
				l.readChar() // skip }
				return l.input[startPos:l.position], true
			}
			if l.ch == '\n' {
				l.line++
				l.column = 0
			}
			l.readChar()
		}
		// Unterminated comment
		return l.input[startPos:l.position], false
	}

	// style == '(' for (* *)
	l.readChar() // skip (
	l.readChar() // skip *

	for l.ch != 0 {
		if l.ch == '*' && l.peekChar() == ')' {
			l.readChar() // skip *
			l.readChar() // skip )
			return l.input[startPos:l.position], true
		}
		if l.ch == '\n' {
			l.line++
			l.column = 0
		}
		l.readChar()
	}

	// Unterminated comment
	return l.input[startPos:l.position], false
}

// readCStyleComment reads a C-style comment /* */.
// Returns the comment text including delimiters, and true if properly terminated.
func (l *Lexer) readCStyleComment() (string, bool) {
	startPos := l.position
	l.readChar() // skip /
	l.readChar() // skip *

	for l.ch != 0 {
		if l.ch == '*' && l.peekChar() == '/' {
			l.readChar() // skip *
			l.readChar() // skip /
			return l.input[startPos:l.position], true
		}
		if l.ch == '\n' {
			l.line++
			l.column = 0
		}
		l.readChar()
	}

	// Unterminated comment
	return l.input[startPos:l.position], false
}

// Operator handler functions

// tokenHandler is a function that handles a specific character/operator.
// It takes the current position and returns the corresponding token.
type tokenHandler func(*Lexer, Position) Token

// tokenHandlers maps characters to their handler functions.
// This dispatch table eliminates the need for a large switch statement.
var tokenHandlers = map[rune]tokenHandler{
	'+': (*Lexer).handlePlus,
	'-': (*Lexer).handleMinus,
	'*': (*Lexer).handleAsterisk,
	'=': (*Lexer).handleEquals,
	'<': (*Lexer).handleLess,
	'>': (*Lexer).handleGreater,
	'!': (*Lexer).handleExclamation,
	'?': (*Lexer).handleQuestion,
	'&': (*Lexer).handleAmpersand,
	'|': (*Lexer).handlePipe,
	'^': (*Lexer).handleCaret,
	'@': (*Lexer).handleAt,
	'~': (*Lexer).handleTilde,
}

// handlePlus handles the '+' operator and its variants (++, +=).
func (l *Lexer) handlePlus(pos Position) Token {
	if l.matchAndConsume('+') {
		tok := NewToken(INC, "++", pos)
		l.readChar()
		return tok
	} else if l.matchAndConsume('=') {
		tok := NewToken(PLUS_ASSIGN, "+=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(PLUS, "+", pos)
	l.readChar()
	return tok
}

// handleMinus handles the '-' operator and its variants (--, -=).
func (l *Lexer) handleMinus(pos Position) Token {
	if l.matchAndConsume('-') {
		tok := NewToken(DEC, "--", pos)
		l.readChar()
		return tok
	} else if l.matchAndConsume('=') {
		tok := NewToken(MINUS_ASSIGN, "-=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(MINUS, "-", pos)
	l.readChar()
	return tok
}

// handleAsterisk handles the '*' operator and its variants (**, *=).
func (l *Lexer) handleAsterisk(pos Position) Token {
	if l.matchAndConsume('*') {
		tok := NewToken(POWER, "**", pos)
		l.readChar()
		return tok
	} else if l.matchAndConsume('=') {
		tok := NewToken(TIMES_ASSIGN, "*=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(ASTERISK, "*", pos)
	l.readChar()
	return tok
}

// handleSlash handles the '/' operator and its variants (//, /*, /=).
// Note: Comments are handled in nextTokenInternal before calling this.
func (l *Lexer) handleSlash(pos Position) Token {
	if l.matchAndConsume('=') {
		tok := NewToken(DIVIDE_ASSIGN, "/=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(SLASH, "/", pos)
	l.readChar()
	return tok
}

// handlePercent handles the '%' operator and its variants (%=).
// Also handles binary literals starting with %.
func (l *Lexer) handlePercent(pos Position) Token {
	// Could be binary literal or modulo
	if isDigit(l.peekChar()) && (l.peekChar() == '0' || l.peekChar() == '1') {
		// Binary literal
		tokenType, literal := l.readNumber()
		return NewToken(tokenType, literal, pos)
	} else if l.matchAndConsume('=') {
		tok := NewToken(PERCENT_ASSIGN, "%=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(PERCENT, "%", pos)
	l.readChar()
	return tok
}

// Operator handler functions

// handleEquals handles the '=' operator and its variants (==, ===, =>).
func (l *Lexer) handleEquals(pos Position) Token {
	if l.matchAndConsume('=') {
		if l.matchAndConsume('=') {
			tok := NewToken(EQ_EQ_EQ, "===", pos)
			l.readChar()
			return tok
		}
		tok := NewToken(EQ_EQ, "==", pos)
		l.readChar()
		return tok
	} else if l.matchAndConsume('>') {
		tok := NewToken(FAT_ARROW, "=>", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(EQ, "=", pos)
	l.readChar()
	return tok
}

// handleLess handles the '<' operator and its variants (<>, <=, <<).
func (l *Lexer) handleLess(pos Position) Token {
	var tok Token
	switch l.peekChar() {
	case '>':
		l.readChar()
		tok = NewToken(NOT_EQ, "<>", pos)
		l.readChar()
	case '=':
		l.readChar()
		tok = NewToken(LESS_EQ, "<=", pos)
		l.readChar()
	case '<':
		l.readChar()
		tok = NewToken(LESS_LESS, "<<", pos)
		l.readChar()
	default:
		tok = NewToken(LESS, "<", pos)
		l.readChar()
	}
	return tok
}

// handleGreater handles the '>' operator and its variants (>=, >>).
func (l *Lexer) handleGreater(pos Position) Token {
	if l.matchAndConsume('=') {
		tok := NewToken(GREATER_EQ, ">=", pos)
		l.readChar()
		return tok
	} else if l.matchAndConsume('>') {
		tok := NewToken(GREATER_GREATER, ">>", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(GREATER, ">", pos)
	l.readChar()
	return tok
}

// handleExclamation handles the '!' operator and its variant (!=).
func (l *Lexer) handleExclamation(pos Position) Token {
	if l.matchAndConsume('=') {
		tok := NewToken(EXCL_EQ, "!=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(EXCLAMATION, "!", pos)
	l.readChar()
	return tok
}

// handleQuestion handles the '?' operator and its variants (??, ?.).
func (l *Lexer) handleQuestion(pos Position) Token {
	if l.matchAndConsume('?') {
		tok := NewToken(QUESTION_QUESTION, "??", pos)
		l.readChar()
		return tok
	} else if l.matchAndConsume('.') {
		tok := NewToken(QUESTION_DOT, "?.", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(QUESTION, "?", pos)
	l.readChar()
	return tok
}

// handleAmpersand handles the '&' operator and its variant (&&).
func (l *Lexer) handleAmpersand(pos Position) Token {
	if l.matchAndConsume('&') {
		tok := NewToken(AMP_AMP, "&&", pos)
		l.readChar()
		return tok
	}
	// "&keyword" is an escaped identifier: the leading '&' suppresses keyword
	// recognition so a reserved word can be used as an ordinary identifier
	// (e.g. var &begin, type &end). The token's literal drops the '&'.
	if isLetter(l.peekChar()) {
		l.readChar() // consume '&'; now positioned at the first identifier letter
		literal := l.readIdentifier()
		return NewToken(IDENT, literal, pos)
	}
	tok := NewToken(AMP, "&", pos)
	l.readChar()
	return tok
}

// handlePipe handles the '|' operator and its variant (||).
func (l *Lexer) handlePipe(pos Position) Token {
	if l.matchAndConsume('|') {
		tok := NewToken(PIPE_PIPE, "||", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(PIPE, "|", pos)
	l.readChar()
	return tok
}

// handleCaret handles the '^' operator and its variant (^=).
func (l *Lexer) handleCaret(pos Position) Token {
	if l.matchAndConsume('=') {
		tok := NewToken(CARET_ASSIGN, "^=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(CARET, "^", pos)
	l.readChar()
	return tok
}

// handleAt handles the '@' operator and its variant (@=).
func (l *Lexer) handleAt(pos Position) Token {
	if l.matchAndConsume('=') {
		tok := NewToken(AT_ASSIGN, "@=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(AT, "@", pos)
	l.readChar()
	return tok
}

// handleTilde handles the '~' operator and its variant (~=).
func (l *Lexer) handleTilde(pos Position) Token {
	if l.matchAndConsume('=') {
		tok := NewToken(TILDE_ASSIGN, "~=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(TILDE, "~", pos)
	l.readChar()
	return tok
}

// skipWhitespace skips over whitespace characters (space, tab, newline, carriage return).
func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		if l.ch == '\n' {
			l.line++
			l.column = 0
		}
		l.readChar()
	}
}

// skipLineComment skips a line comment starting with //.
// Implemented by calling readLineComment and discarding the result.
func (l *Lexer) skipLineComment() {
	_ = l.readLineComment()
}

// skipBlockComment skips a block comment enclosed in { } or (* *).
// style: '{' for {} comments, '(' for (* *) comments
// Adds an error if the comment is not properly terminated.
// Implemented by calling readBlockComment and discarding the result.
func (l *Lexer) skipBlockComment(style rune) {
	startPos := l.currentPos()
	_, terminated := l.readBlockComment(style)
	if !terminated {
		l.addError("unterminated block comment", startPos)
	}
}

// skipCStyleComment skips a C-style multi-line comment /* */.
// Adds an error if the comment is not properly terminated.
// Implemented by calling readCStyleComment and discarding the result.
func (l *Lexer) skipCStyleComment() {
	startPos := l.currentPos()
	_, terminated := l.readCStyleComment()
	if !terminated {
		l.addError("unterminated C-style comment", startPos)
	}
}

// readIdentifier reads an identifier or keyword from the input.
// Identifiers start with a letter or underscore and continue with letters, digits, or underscores.
func (l *Lexer) readIdentifier() string {
	position := l.position

	// First character: letter or underscore
	if isLetter(l.ch) {
		l.readChar()
	}

	// Subsequent characters: letter, digit, or underscore
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}

	return l.input[position:l.position]
}

// readNumber reads a numeric literal (integer or float).
// Supports: decimal (123), hexadecimal ($FF or 0x), binary (%1010 or 0b), and floats (123.45, 1.5e10)
func (l *Lexer) readNumber() (TokenType, string) {
	startPos := l.position

	// Check for hex with $ prefix
	if l.ch == '$' {
		return l.readHexNumber(startPos)
	}

	// Check for binary with % prefix
	if l.ch == '%' {
		return l.readBinaryNumber(startPos)
	}

	// Check for hex with 0x prefix or binary with 0b prefix
	if l.ch == '0' {
		nextCh := l.peekChar()
		if nextCh == 'x' || nextCh == 'X' {
			return l.readHexNumber0x(startPos)
		}
		if nextCh == 'b' || nextCh == 'B' {
			return l.readBinaryNumber(startPos)
		}
	}

	// Read decimal number (may be float)
	return l.readDecimalNumber(startPos)
}

// readHexNumber reads a hexadecimal number starting with $ (e.g., $FF).
func (l *Lexer) readHexNumber(startPos int) (TokenType, string) {
	l.readChar() // skip $
	for isHexDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}
	return INT, l.input[startPos:l.position]
}

// readBinaryNumber reads % and 0b literals. DWScript's BinToInt64 accepts
// a full 64-bit pattern, including the sign bit. HandleBin re-raises an
// overflow directly, so the wire message omits the location.
func (l *Lexer) readBinaryNumber(startPos int) (TokenType, string) {
	pos := l.currentPos()
	if l.ch == '0' {
		l.readChar()
	}
	l.readChar()
	digitStart := l.position
	bits := 0
	for l.ch == '0' || l.ch == '1' || l.ch == '_' {
		if l.ch == '1' || (l.ch == '0' && bits > 0) {
			bits++
		}
		l.readChar()
	}
	literal := l.input[startPos:l.position]
	if l.position == digitStart {
		l.addFatalConstantError(fmt.Sprintf("Binary digit expected (found %q)", string(l.ch)), l.currentPos())
		return EOF, ""
	}
	if bits > 64 {
		msg := fmt.Sprintf("Invalid integer constant %q", literal)
		l.addRenderedConstantError(msg, pos, "Syntax Error: "+msg)
		l.stopped = true
		return EOF, ""
	}
	return INT, literal
}

// readHexNumber0x reads a hexadecimal number starting with 0x (e.g., 0xFF).
func (l *Lexer) readHexNumber0x(startPos int) (TokenType, string) {
	pos := l.currentPos() // Save position for error reporting
	l.readChar()          // skip 0
	l.readChar()          // skip x

	digitStart := l.position
	for isHexDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}

	// Validate that at least one hex digit was present
	if l.position == digitStart {
		l.addError("hexadecimal literal requires at least one digit after '0x'", pos)
	}

	return INT, l.input[startPos:l.position]
}

// readDecimalNumber reads a decimal number, potentially with float components.
func (l *Lexer) readDecimalNumber(startPos int) (TokenType, string) {
	// Read decimal digits
	for isDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}

	// A letter other than an exponent marker cannot follow decimal digits
	// directly. Stop at that letter before exposing a partial number.
	if isLetter(l.ch) && l.ch != 'e' && l.ch != 'E' {
		l.addFatalConstantError(fmt.Sprintf("Number, point or exponent expected (found %q)", string(l.ch)), l.currentPos())
		return EOF, ""
	}

	// Check for float (decimal point or exponent)
	isFloat := false

	// Decimal point
	if l.ch == '.' && isDigit(l.peekChar()) {
		isFloat = true
		l.readChar() // skip .
		for isDigit(l.ch) || l.ch == '_' {
			l.readChar()
		}
	}

	// Exponent (e or E)
	if l.ch == 'e' || l.ch == 'E' {
		isFloat = true
		l.readChar() // skip e/E

		// Optional sign
		if l.ch == '+' || l.ch == '-' {
			l.readChar()
		}

		// Exponent digits
		for isDigit(l.ch) || l.ch == '_' {
			l.readChar()
		}
	}

	tokenType := INT
	if isFloat {
		tokenType = FLOAT
	}

	return tokenType, l.input[startPos:l.position]
}

// isTripleQuoteStart reports whether the current position starts a """ heredoc: three
// double quotes followed by a line break (optionally preceded by a carriage return).
// This is a go-dws extension mirroring DWScript's ”' strings; a single-quoted heredoc
// needs no lookahead because readString switches to triple mode at the line break.
func (l *Lexer) isTripleQuoteStart(quote rune) bool {
	if quote != '"' || l.ch != quote || l.peekChar() != quote || l.peekCharN(2) != quote {
		return false
	}
	next := l.peekCharN(3)
	return next == '\n' || next == '\r'
}

// readTripleQuoteString reads a """ heredoc. Its first two quotes are an escaped quote,
// exactly as ”' opens a DWScript triple apostrophe string, so the rest is shared with
// the single-quoted path.
func (l *Lexer) readTripleQuoteString(quote rune) string {
	startPos := l.currentPos()
	l.readChar()
	l.readChar()
	l.readChar()
	return l.readTripleTail(quote, startPos, string(quote))
}

// readTripleTail continues a string literal that ran into a line break, following
// DWScript's tokenizer: the literal becomes a triple apostrophe string whose raw text
// extends to the next run of three quotes. prefix is the literal's value up to the line
// break (doubled quotes already collapsed), and l.ch is the line break.
//
// Reaching the end of input is a fatal "End of string constant not found (end of line)"
// error anchored at the opening quote. Otherwise the raw text is validated and dedented
// by tripleStringValue.
func (l *Lexer) readTripleTail(quote rune, startPos Position, prefix string) string {
	var raw strings.Builder
	raw.WriteString(prefix)
	for {
		if l.ch == 0 {
			// DWScript terminates the last line, so end of input is an end of line.
			l.addFatalConstantError(msgStringEndOfLine, startPos)
			return ""
		}
		if l.ch == quote && l.peekChar() == quote && l.peekCharN(2) == quote {
			// DWScript keeps two of the closing quotes in the raw text.
			raw.WriteRune(quote)
			raw.WriteRune(quote)
			l.readChar()
			l.readChar()
			l.readChar()
			break
		}
		if l.ch == '\n' {
			l.line++
			l.column = 0
		}
		raw.WriteRune(l.ch)
		l.readChar()
	}

	value, msg := tripleStringValue(raw.String(), quote)
	if msg != "" {
		// Not a compiler stop in DWScript: the constant is empty and compilation goes on.
		l.addConstantError(msg, startPos)
	}
	return value
}

// tripleStringValue ports DWScript's TTokenBuffer.AppendTripleToStr. raw is the
// literal's text as DWScript buffers it: the escaped opening quote, a line break, the
// content lines, a line break, the terminator's indentation and two quotes.
//
//   - The literal must open with ”' directly followed by a line break and close with
//     ”' ("Incorrect triple apostrophe string" otherwise).
//   - The closing quotes may be preceded on their line only by blanks and tabs; that
//     run is the indentation, and every content character inside the indentation
//     columns must match it ("Incorrect triple apostrophe string indentation").
//   - The value is the content lines without the indentation; the line breaks after
//     the opening and before the closing quotes are dropped.
//
// On error the returned value is empty and msg is the DWScript message.
func tripleStringValue(raw string, quote rune) (value, msg string) {
	s := []rune(raw)
	n := len(s)
	if n < 5 || s[0] != quote || (s[1] != '\r' && s[1] != '\n') || s[n-1] != quote || s[n-2] != quote {
		return "", msgTripleApostrophe
	}

	indent, end, ok := tripleIndent(s)
	if !ok {
		return "", msgTripleApostropheIndent
	}
	value, ok = tripleDedent(s[1:end], indent)
	if !ok {
		return "", msgTripleApostropheIndent
	}
	return value, ""
}

// tripleIndent walks back from the two closing quotes of a triple apostrophe string's
// raw text over its indentation to the preceding line break. It returns the
// indentation and the index of that line break (of its CR for CRLF); ok is false when
// the closing line holds more than blanks and tabs.
func tripleIndent(s []rune) (indent []rune, end int, ok bool) {
	closing := len(s) - 2
	indentStart := closing
	for end = closing - 1; ; end-- {
		switch c := s[end]; c {
		case ' ', '\t':
			indentStart = end
		case '\n', '\r':
			if c == '\n' && s[end-1] == '\r' {
				end--
			}
			return s[indentStart:closing], end, true
		default:
			return nil, 0, false
		}
	}
}

// tripleDedent builds a triple apostrophe string's value from body, the raw text from
// the line break after the opening quotes up to the line break before the closing
// line. That first line break is dropped, and every line must start with indent,
// which is removed; ok is false otherwise.
func tripleDedent(body, indent []rune) (value string, ok bool) {
	var b strings.Builder
	firstLine := true
	column := 0
	for i := 0; i < len(body); i++ {
		c := body[i]
		if c != '\r' && c != '\n' {
			if column >= len(indent) {
				b.WriteRune(c)
				continue
			}
			if c != indent[column] {
				return "", false
			}
			column++
			continue
		}
		lineBreak := string(c)
		if c == '\r' && i+1 < len(body) && body[i+1] == '\n' {
			lineBreak = "\r\n"
			i++
		}
		if !firstLine {
			b.WriteString(lineBreak)
		}
		firstLine = false
		column = 0
	}
	return b.String(), true
}

// readString reads a string literal enclosed in single or double quotes.
// A doubled quote inside the literal stands for one quote character.
//
// Following DWScript, a double-quoted literal may span lines, and one left open is a
// fatal "End of string constant not found (end of file)" error at the end of input.
// A single-quoted literal that runs into a line break continues as a triple apostrophe
// string (see readTripleTail).
func (l *Lexer) readString(quote rune) string {
	return l.readQuoted(quote, false)
}

// readIndentedString reads a #'...' or #"..." multi-line string, l.ch being the '#'.
// Either quote may span lines, the common leading indentation is removed as by
// DWScript's TTokenBuffer.AppendMultiToStr (see multiLineStringValue), and one left
// open is a fatal "End of string constant not found (end of file)" error.
func (l *Lexer) readIndentedString() string {
	l.readChar() // skip '#'
	return l.readQuoted(l.ch, true)
}

// readQuoted implements readString and, when indented is set, readIndentedString.
func (l *Lexer) readQuoted(quote rune, indented bool) string {
	startPos := l.currentPos()
	l.readChar() // skip opening quote

	var builder strings.Builder

	for l.ch != 0 {
		if l.ch == quote {
			// Check for escaped quote (doubled quote)
			if l.peekChar() == quote {
				builder.WriteRune(quote)
				l.readChar() // skip first quote
				l.readChar() // skip second quote
				continue
			}
			// End of string
			l.readChar() // skip closing quote
			if indented {
				return multiLineStringValue(builder.String())
			}
			return builder.String()
		}

		if !indented && quote == '\'' && (l.ch == '\n' || l.ch == '\r') {
			return l.readTripleTail(quote, startPos, builder.String())
		}

		if l.ch == '\n' {
			l.line++
			l.column = 0
		}

		builder.WriteRune(l.ch)
		l.readChar()
	}

	if !indented && quote == '\'' {
		// DWScript terminates the last line, so end of input is an end of line.
		l.addFatalConstantError(msgStringEndOfLine, startPos)
	} else {
		l.addFatalConstantError(msgStringEndOfFile, l.dwsEndOfFilePos())
	}
	return builder.String()
}

// multiLineStringValue ports DWScript's TTokenBuffer.AppendMultiToStr, which removes
// the indentation of a #'...' string. The indentation is the smallest number of leading
// blanks over the lines that end with a line break and hold more than whitespace. When
// the first line is blank it is dropped entirely; every other line loses up to that
// many leading blanks.
func multiLineStringValue(buf string) string {
	s := []rune(buf)
	minWhite, firstIsBlank := multiLineIndent(s)

	i := 0
	if firstIsBlank {
		for s[i] != '\n' {
			i++
		}
		i++
	}

	var b strings.Builder
	leftWhite := minWhite > 0
	white := 0
	for ; i < len(s); i++ {
		switch c := s[i]; c {
		case ' ':
			if leftWhite && white < minWhite {
				white++
			} else {
				b.WriteRune(c)
			}
		case '\n':
			leftWhite = minWhite > 0
			white = 0
			b.WriteRune(c)
		default:
			leftWhite = false
			b.WriteRune(c)
		}
	}
	return b.String()
}

// multiLineIndent scans a #'...' string for multiLineStringValue. minWhite is the
// smallest count of leading blanks over the lines that end with a line break and are
// not blank (math.MaxInt when there is none, as in DWScript), and firstIsBlank reports
// whether the first line, up to its line break, holds only blanks and CRs.
func multiLineIndent(s []rune) (minWhite int, firstIsBlank bool) {
	minWhite = math.MaxInt
	leftWhite := true
	white := 0
	firstLine := true
	for _, c := range s {
		switch c {
		case ' ':
			if leftWhite {
				white++
			}
		case '\r':
		case '\n':
			if firstLine {
				firstIsBlank = leftWhite
				firstLine = false
			}
			if !leftWhite {
				minWhite = min(minWhite, white)
				leftWhite = true
			}
			white = 0
		default:
			leftWhite = false
		}
	}
	return minWhite, firstIsBlank
}

// readCharLiteral reads a character literal starting with #.
// Formats: #65 (decimal), #$41 (hex)
func (l *Lexer) readCharLiteral() string {
	startPos := l.position
	l.readChar() // skip #

	// Hex char literal: #$41
	if l.ch == '$' {
		l.readChar() // skip $
		for isHexDigit(l.ch) {
			l.readChar()
		}
		return l.input[startPos:l.position]
	}

	// Decimal char literal: #65
	for isDigit(l.ch) {
		l.readChar()
	}

	return l.input[startPos:l.position]
}

// checkCharConstantRange reports DWScript's fatal "Invalid char constant" error when a
// just-read character literal (#65, #$41) has digits but a value beyond U+10FFFF. The
// error is anchored just past the literal, where DWScript's tokenizer stands when it
// converts the constant. It reports whether the error was raised.
func (l *Lexer) checkCharConstantRange(literal string) bool {
	digits := strings.TrimPrefix(literal, "#")
	base := 10
	if rest, ok := strings.CutPrefix(digits, "$"); ok {
		digits, base = rest, 16
	}
	if digits == "" {
		return false
	}
	if value, err := strconv.ParseUint(digits, base, 64); err == nil && value <= unicode.MaxRune {
		return false
	}
	l.addFatalConstantError(fmt.Sprintf(msgInvalidCharConstantQuote, literal[1:]), l.currentPos())
	return true
}

// isCharLiteralStandalone checks if the '#' at the current position starts a standalone
// character literal (not part of a string concatenation sequence).
// Returns true if standalone, false if followed immediately by another string/char literal.
func (l *Lexer) isCharLiteralStandalone() bool {
	// Save current state for lookahead
	state := l.SaveState()

	// Read the character literal to see what follows
	_ = l.readCharLiteral()

	// Check if immediately followed by another string/char literal (no whitespace)
	isStandalone := l.ch != '#' && l.ch != '\'' && l.ch != '"'

	// Restore state after lookahead
	l.RestoreState(state)

	return isStandalone
}

// charLiteralToRune converts a character literal string (like "#13" or "#$0D") to a rune.
// Returns the rune and true on success, or 0 and false if the literal is invalid.
func charLiteralToRune(literal string) (rune, bool) {
	if len(literal) < 2 || literal[0] != '#' {
		return 0, false
	}

	var numStr string
	var base int

	// Check for hex prefix (#$XX) or decimal (#XX)
	if len(literal) > 2 && literal[1] == '$' {
		base = 16
		numStr = literal[2:] // Skip '#$'
	} else {
		base = 10
		numStr = literal[1:] // Skip '#'
	}

	// Parse the numeric value using strconv
	value, err := strconv.ParseInt(numStr, base, 32)
	if err != nil {
		return 0, false
	}

	return rune(value), true
}

// readStringOrCharSequence reads a sequence of adjacent string and character literals
// and concatenates them into a single string value.
// This handles DWScript's implicit concatenation: 'hello'#13#10'world' → "hello\r\nworld"
// Note: Only truly adjacent literals (no whitespace) are concatenated.
// Errors are accumulated in the lexer's error list rather than returned.
func (l *Lexer) readStringOrCharSequence() string {
	var builder strings.Builder

	for {
		// Save position for potential error reporting
		pos := l.currentPos()

		switch l.ch {
		case '\'', '"':
			// Read string literal (heredoc/triple-quoted or regular)
			quote := l.ch
			var literal string
			if l.isTripleQuoteStart(quote) {
				literal = l.readTripleQuoteString(quote)
			} else {
				literal = l.readString(quote)
			}
			builder.WriteString(literal)

		case '#':
			if next := l.peekChar(); next == '\'' || next == '"' {
				builder.WriteString(l.readIndentedString())
				break
			}
			// Read character literal
			literal := l.readCharLiteral()
			if l.checkCharConstantRange(literal) {
				return builder.String()
			}
			r, ok := charLiteralToRune(literal)
			if !ok {
				l.addError("invalid character literal: "+literal, pos)
				// Continue processing to consume the invalid literal
			} else {
				builder.WriteRune(r)
			}

		default:
			// No more string/char literals to concatenate
			return builder.String()
		}

		// Check if next token is immediately adjacent (no whitespace allowed)
		// Only concatenate truly adjacent string/char literals
		if l.literalPieces || (l.ch != '\'' && l.ch != '"' && l.ch != '#') {
			// No more adjacent literals
			return builder.String()
		}
	}
}

// NextToken returns the next token from the input.
// If tokens have been buffered by Peek(), it returns from the buffer first.
func (l *Lexer) NextToken() Token {
	// Check if we have buffered tokens from Peek()
	if len(l.tokenBuffer) > 0 {
		// Return the first buffered token and remove it
		tok := l.tokenBuffer[0]
		l.tokenBuffer = l.tokenBuffer[1:]
		return tok
	}

	return l.scanToken()
}

// scanToken records each token once, before Peek can buffer it. The scanner
// points just past the original spelling, even when Literal has been decoded.
// Tokens substituted for a directive end after its closing brace.
func (l *Lexer) scanToken() Token {
	tok := l.nextTokenInternal()
	tok.EndPos = l.currentPos()
	l.trackConst(tok)
	l.trackDeclaration(tok)
	return tok
}

// handleSimpleToken creates a simple token and advances the lexer.
func (l *Lexer) handleSimpleToken(tokenType TokenType, literal string, pos Position) Token {
	tok := NewToken(tokenType, literal, pos)
	l.readChar()
	return tok
}

// handleString handles string or character literals with automatic concatenation.
func (l *Lexer) handleString(pos Position) Token {
	// DWScript concatenates adjacent string/char literals: 'hello'#13#10 → "hello\r\n"
	literal := l.readStringOrCharSequence()
	return NewToken(STRING, literal, pos)
}

// handleDefault handles characters not matched by specific cases.
// It checks the dispatch table, then handles identifiers, numbers, or illegal characters.
func (l *Lexer) handleDefault(pos Position) Token {
	// Check dispatch table for operator handlers
	if handler, ok := tokenHandlers[l.ch]; ok {
		return handler(l, pos)
	}

	switch {
	case isLetter(l.ch):
		// Identifier or keyword
		literal := l.readIdentifier()
		tokenType := LookupIdent(literal)
		if l.filterScript && tokenType == ASM {
			return l.javascript(pos)
		}
		return NewToken(tokenType, literal, pos)
	case isDigit(l.ch):
		// Number literal
		tokenType, literal := l.readNumber()
		return NewToken(tokenType, literal, pos)
	default:
		// Illegal character - add error and emit ILLEGAL token
		// Note: Don't report RuneError here, as invalid UTF-8 was already reported by readChar()
		if l.ch != utf8.RuneError {
			l.addError("illegal character: "+string(l.ch), pos)
		}
		tok := NewToken(ILLEGAL, string(l.ch), pos)
		l.readChar()
		return tok
	}
}

// handleDot handles the '.' character which could be a single dot or range (..).
func (l *Lexer) handleDot(pos Position) Token {
	if l.peekChar() == '.' {
		l.readChar()
		tok := NewToken(DOTDOT, "..", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(DOT, ".", pos)
	l.readChar()
	return tok
}

// handleColon handles the ':' character which could be a colon or assignment (:=).
func (l *Lexer) handleColon(pos Position) Token {
	if l.peekChar() == '=' {
		l.readChar()
		tok := NewToken(ASSIGN, ":=", pos)
		l.readChar()
		return tok
	}
	tok := NewToken(COLON, ":", pos)
	l.readChar()
	return tok
}

// handleDollar handles the '$' character which could be a hex literal or address-of operator.
func (l *Lexer) handleDollar(pos Position) Token {
	// Check if followed by hex digit for hex literal
	if isHexDigit(l.peekChar()) {
		tokenType, literal := l.readNumber()
		return NewToken(tokenType, literal, pos)
	}
	tok := NewToken(DOLLAR, "$", pos)
	l.readChar()
	return tok
}

// handleHash handles the '#' character for character literals or string concatenation.
func (l *Lexer) handleHash(pos Position) Token {
	// Character literal - check if standalone or part of concatenation
	if l.isCharLiteralStandalone() {
		// Standalone character literal: emit CHAR token
		literal := l.readCharLiteral()
		l.checkCharConstantRange(literal)
		return NewToken(CHAR, literal, pos)
	}
	// Part of string concatenation: 'hello'#13#10 → "hello\r\n"
	literal := l.readStringOrCharSequence()
	return NewToken(STRING, literal, pos)
}

// handleSlashToken handles the '/' character which could be division, comment, or compound assignment.
func (l *Lexer) handleSlashToken(pos Position) Token {
	switch l.peekChar() {
	case '/':
		if l.preserveComments {
			text := l.readLineComment()
			return NewToken(COMMENT, text, pos)
		}
		l.skipLineComment()
		return l.nextTokenInternal() // Skip comment and get next token
	case '*':
		// C-style multi-line comment /* */
		if l.preserveComments {
			text, ok := l.readCStyleComment()
			if !ok {
				return NewToken(ILLEGAL, "unterminated C-style comment", pos)
			}
			return NewToken(COMMENT, text, pos)
		}
		l.skipCStyleComment()
		return l.nextTokenInternal()
	default:
		return l.handleSlash(pos)
	}
}

// handleCurlyBrace handles '{' which could be a block comment or would be handled by the dispatch table.
func (l *Lexer) handleCurlyBrace(pos Position) Token {
	// Block comment or compiler directive - both skip to }
	if l.preserveComments {
		text, ok := l.readBlockComment('{')
		if !ok {
			return NewToken(ILLEGAL, "unterminated block comment", pos)
		}
		return NewToken(COMMENT, text, pos)
	}
	l.skipBlockComment('{')
	return l.nextTokenInternal()
}

// handleLeftParen handles '(' which could be a block comment (* *) or just a left parenthesis.
func (l *Lexer) handleLeftParen(pos Position) Token {
	if l.peekChar() == '*' {
		// Block comment (* *)
		if l.preserveComments {
			text, ok := l.readBlockComment('(')
			if !ok {
				return NewToken(ILLEGAL, "unterminated block comment", pos)
			}
			return NewToken(COMMENT, text, pos)
		}
		l.skipBlockComment('(')
		return l.nextTokenInternal()
	}
	tok := NewToken(LPAREN, "(", pos)
	l.readChar()
	return tok
}

// nextTokenInternal generates the next token from the input.
//
//nolint:gocyclo // Lexer complexity is acceptable for token dispatching
func (l *Lexer) nextTokenInternal() Token {
	for {
		// {$FATAL} halts the tokenizer: report EOF and compile nothing further.
		if l.stopped {
			return NewToken(EOF, "", l.currentPos())
		}

		l.skipWhitespace()

		// End of an included file: resume the file that included it.
		if l.ch == 0 && len(l.includeStack) > 0 {
			l.popInclude()
			continue
		}

		pos := l.currentPos()

		if !l.rawComments && l.ch == '{' && l.peekChar() == '$' {
			l.processDirective()
			if l.directiveToken != nil {
				tok := *l.directiveToken
				l.directiveToken = nil
				return tok
			}
			continue
		}

		if l.isSkippingTokens() {
			if l.ch == 0 {
				l.reportUnbalancedConditionals()
				return NewToken(EOF, "", pos)
			}
			if l.skipInactiveComment() {
				continue
			}
			l.inactiveConditional().skipHasToken = true
			if l.ch == '\'' || l.ch == '"' {
				// A directive-looking sequence inside a string is an ordinary
				// skipped token, not a conditional switch.
				l.readStringOrCharSequence()
			} else {
				l.readChar()
			}
			continue
		}

		switch l.ch {
		case 0:
			l.reportUnbalancedConditionals()
			return NewToken(EOF, "", pos)
		case '/':
			return l.handleSlashToken(pos)
		case '{':
			return l.handleCurlyBrace(pos)

		case '(':
			return l.handleLeftParen(pos)
		case ')':
			return l.handleSimpleToken(RPAREN, ")", pos)
		case '[':
			return l.handleSimpleToken(LBRACK, "[", pos)
		case ']':
			return l.handleSimpleToken(RBRACK, "]", pos)
		case '}':
			return l.handleSimpleToken(RBRACE, "}", pos)
		case ';':
			return l.handleSimpleToken(SEMICOLON, ";", pos)
		case ',':
			return l.handleSimpleToken(COMMA, ",", pos)
		case '.':
			return l.handleDot(pos)
		case ':':
			return l.handleColon(pos)
		case '%':
			return l.handlePercent(pos)
		case '\\':
			return l.handleSimpleToken(BACKSLASH, "\\", pos)
		case '$':
			return l.handleDollar(pos)

		case '#':
			return l.handleHash(pos)

		case '\'', '"':
			return l.handleString(pos)

		default:
			return l.handleDefault(pos)
		}
	}
}

// Helper functions

func isLetter(ch rune) bool {
	return unicode.IsLetter(ch) || ch == '_'
}

func isDigit(ch rune) bool {
	return '0' <= ch && ch <= '9'
}

func isHexDigit(ch rune) bool {
	return ('0' <= ch && ch <= '9') ||
		('a' <= ch && ch <= 'f') ||
		('A' <= ch && ch <= 'F')
}

// LexerError represents a diagnostic encountered during lexical analysis.
type LexerError struct {
	Message string
	Pos     Position
	// Severity classifies the diagnostic. The zero value is SeverityError, so
	// existing call sites keep their previous meaning.
	Severity Severity
	// Rendered, when non-empty, is the exact DWScript-formatted message the front end
	// must print verbatim instead of applying the default "Syntax Error:" framing.
	Rendered string
	// Constant marks a malformed literal. Such an error travels the
	// same channel as compiler directives but is not one: it carries a source
	// position of its own, so the unit loader must not turn it into a positionless
	// "compiler directive error" load failure (see units.UnitRegistry.LoadUnit).
	Constant bool
	// Directive marks a diagnostic raised by a compiler directive ({$HINT},
	// {$FATAL}, an unknown switch, an unbalanced {$IFDEF}, ...). DWScript's
	// tokenizer is pulled lazily by the parser, so upstream emits such a
	// diagnostic where the compiler reached the directive; the go-dws lexer runs
	// ahead, so the front end needs the origin to restore that order.
	Directive bool
	// AtEOF marks a conditional balance check reached only after the root
	// block. Its displayed position is the earlier opening switch.
	AtEOF bool
	// UnknownSwitch allows the frontend to continue after an unrecognized unit directive.
	UnknownSwitch bool
	// Stop suppresses deferred semantic checks after a lexical compiler stop.
	Stop bool
}

func (e *LexerError) Error() string {
	return e.Message
}
