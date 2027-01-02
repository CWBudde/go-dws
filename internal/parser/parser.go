// Package parser implements the DWScript parser using Pratt parsing.
//
// Key patterns:
//   - Position tracking: Set EndPos on all AST nodes after parsing
//   - Lookahead: peek(n) for N tokens after peekToken, peekAhead(n) from curToken
//   - Error recovery: pushBlockContext/popBlockContext + synchronize() for panic-mode
//   - Structured errors: NewStructuredError() with auto-injected block context
//
// See docs/parser-architecture.md for detailed explanation.
package parser

import (
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// Precedence levels for operators (lowest to highest).
const (
	_ int = iota
	LOWEST
	ASSIGN      // :=
	COALESCE    // ?? (higher than ASSIGN so it works in assignment RHS)
	IMPLIES     // implies (lowest-precedence boolean connective)
	OR          // or
	AND         // and
	EQUALS      // = <>
	LESSGREATER // < > <= >=
	SUM         // + -
	SHIFT       // shl shr
	PRODUCT     // * / div mod
	PREFIX      // -x, not x, +x
	CALL        // function(args)
	INDEX       // array[index]
	MEMBER      // obj.field
)

// precedences maps token types to their precedence levels.
var precedences = map[lexer.TokenType]int{
	lexer.QUESTION_QUESTION: COALESCE,
	lexer.ASSIGN:            ASSIGN,
	lexer.IMPLIES:           IMPLIES,
	lexer.OR:                OR,
	lexer.XOR:               OR,
	lexer.AND:               AND,
	lexer.EQ:                EQUALS,
	lexer.INC:               EQUALS, // DWScript reads ++ and -- alongside comparisons.
	lexer.DEC:               EQUALS,
	lexer.NOT_EQ:            EQUALS,
	lexer.EQ_EQ:             EQUALS,
	lexer.EQ_EQ_EQ:          EQUALS,
	lexer.EXCL_EQ:           EQUALS,
	lexer.IN:                EQUALS, // Set membership test
	lexer.IS:                EQUALS, // Type checking: obj is TClass
	lexer.AS:                EQUALS, // Type casting: obj as IInterface
	lexer.IMPLEMENTS:        EQUALS, // Interface check: obj implements IInterface
	lexer.LESS:              LESSGREATER,
	lexer.GREATER:           LESSGREATER,
	lexer.LESS_EQ:           LESSGREATER,
	lexer.GREATER_EQ:        LESSGREATER,
	lexer.PLUS:              SUM,
	lexer.MINUS:             SUM,
	lexer.SHL:               SHIFT,
	lexer.SHR:               SHIFT,
	lexer.SAR:               SHIFT,
	lexer.LESS_LESS:         SHIFT,
	lexer.GREATER_GREATER:   SHIFT,
	lexer.ASTERISK:          PRODUCT,
	lexer.SLASH:             PRODUCT,
	lexer.DIV:               PRODUCT,
	lexer.MOD:               PRODUCT,
	lexer.LPAREN:            CALL,
	lexer.LBRACK:            INDEX,
	lexer.DOT:               MEMBER,
	// Note: Compound assignment operators (+=, -=, *=, /=) are NOT in this table
	// because they are statement-level operators, not expression operators.
	// They are handled in parseAssignmentOrExpression() in statements.go
}

// prefixParseFn parses prefix expressions (literals, unary ops, grouping).
type prefixParseFn func(lexer.Token) ast.Expression

// infixParseFn parses infix expressions (binary ops, calls, member access).
type infixParseFn func(ast.Expression, lexer.Token) ast.Expression

// BlockContext represents the context of a block being parsed.
// Used for better error messages and error recovery.
type BlockContext struct {
	BlockType string         // "begin", "if", "while", "for", "case", "try", "class", "function", etc.
	StartPos  lexer.Position // Position where the block started
	StartLine int            // Line number where the block started
}

// Parser represents the DWScript parser.
type Parser struct {
	dwscriptCompatibility bool
	filterScript          bool
	jsonQueries           bool
	outline               bool
	routineName           string
	l                     *lexer.Lexer
	prefixParseFns        map[lexer.TokenType]prefixParseFn
	infixParseFns         map[lexer.TokenType]infixParseFn
	ctx                   *ParseContext
	cursor                *TokenCursor
	errors                []*ParserError
	warnings              []*ParserError
	blockStack            []BlockContext
	pendingTypeDecls      []ast.Statement
	parsingInlineEnum     bool
	parsingParameterList  bool
	// A call that resolves to a property can leave its first argument
	// unread. An enclosing ReadArguments or ReadBracket then needs ')'.
	insideParentheses bool
	// parsingLambdaParameters is set while a lambda's parameter list is read,
	// where a parameter may omit its type.
	parsingLambdaParameters bool
	parsingPostCondition    bool
	inUnitInterface         bool
	inUnitImplementation    bool
	inUnitDeclarations      bool
}

// ParserState is a heavyweight snapshot for speculative parsing with full backtracking.
// Use saveState()/restoreState() when you need to preserve/discard errors.
// For lightweight position-only backtracking, use cursor.Mark()/ResetTo() instead.
type ParserState struct {
	ctx                  *ParseContext
	cursor               *TokenCursor
	errors               []*ParserError
	warnings             []*ParserError
	blockStack           []BlockContext
	pendingTypeDecls     []ast.Statement
	lexerState           lexer.LexerState
	parsingPostCondition bool
}

// New creates a new Parser with default settings.
// For custom configuration, use NewParserBuilder(l).WithStrictMode(true).Build().
func New(l *lexer.Lexer) *Parser {
	return NewParserBuilder(l).Build()
}

// NewForOutline parses a Pascal source fragment. Both conditional branches
// are visible, and switches have no effect. Use New for compilation.
func NewForOutline(code string) *Parser {
	p := New(lexer.New(code, lexer.WithRawComments(), lexer.WithPreserveComments(false)))
	p.outline = true
	return p
}

// NewCursorParser creates a new Parser (backward compatibility alias for New).
func NewCursorParser(l *lexer.Lexer) *Parser {
	return NewParserBuilder(l).Build()
}

// Errors returns the list of parsing errors.
func (p *Parser) Errors() []*ParserError {
	return p.errors
}

// Warnings returns non-fatal parser diagnostics in source order.
func (p *Parser) Warnings() []*ParserError { return p.warnings }

// LexerErrors returns all lexer errors accumulated during tokenization.
// This should be checked in addition to parser errors for complete error reporting.
func (p *Parser) LexerErrors() []lexer.LexerError {
	return p.l.Errors()
}

// LexerIncludeErrors returns the lexer errors produced while resolving {$INCLUDE}
// directives. These are fatal (a broken include means missing code) and are
// surfaced through the normal error path, unlike other advisory lexer errors.
func (p *Parser) LexerIncludeErrors() []lexer.LexerError {
	return p.l.IncludeErrors()
}

// LexerDirectiveDiagnostics returns the lexer diagnostics produced by compiler
// directives ({$HINT}, {$WARNING}, {$ERROR}, {$FATAL} and malformed conditional
// directives). These are surfaced through the normal diagnostic path.
func (p *Parser) LexerDirectiveDiagnostics() []lexer.LexerError {
	return p.l.DirectiveDiagnostics()
}

// nextToken advances the cursor.
func (p *Parser) nextToken() {
	p.cursor = p.cursor.Advance()
}

// curTokenIs checks if the current token is of the given type.
func (p *Parser) curTokenIs(t lexer.TokenType) bool {
	return p.cursor.Current().Type == t
}

// peekTokenIs checks if the peek token is of the given type.
func (p *Parser) peekTokenIs(t lexer.TokenType) bool {
	return p.cursor.Peek(1).Type == t
}

// peek returns token N positions after peekToken. peek(0) = 2 ahead, peek(1) = 3 ahead.
func (p *Parser) peek(n int) lexer.Token {
	return p.cursor.Peek(n + 2)
}

// peekAhead returns token N positions ahead from curToken. peekAhead(1) = peekToken.
func (p *Parser) peekAhead(n int) lexer.Token {
	if n <= 0 {
		return p.cursor.Current()
	}
	return p.cursor.Peek(n)
}

// expectPeek advances if peek token matches, otherwise adds error and returns false.
func (p *Parser) expectPeek(t lexer.TokenType) bool {
	if p.peekTokenIs(t) {
		p.nextToken()
		return true
	}
	// Allow contextual keywords as identifiers (e.g., HELPER as method name)
	if t == lexer.IDENT && p.peekTokenIs(lexer.HELPER) {
		p.nextToken()
		return true
	}
	p.peekError(t)
	return false
}

// isIdentifierToken accepts names and contextual keywords. OLD only has special meaning as `old(expr)`
// inside contract postconditions (parsed via its prefix function), so it is a
// valid ordinary identifier in name positions (e.g. `var old : TFunc`).
func (p *Parser) isIdentifierToken(t lexer.TokenType) bool {
	return t == lexer.IDENT || t == lexer.STEP || t == lexer.SELF || t == lexer.HELPER || t == lexer.OLD ||
		t == lexer.EMPTY || t == lexer.INLINE || t == lexer.INDEX || t == lexer.FLAGS || t == lexer.INVARIANTS
}

// isMemberNameToken returns true for tokens that DWScript allows after a dot.
// This is broader than plain identifiers because keywords may be used as member names.
func (p *Parser) isMemberNameToken(t lexer.TokenType) bool {
	if p.isIdentifierToken(t) {
		return true
	}

	switch t {
	case lexer.SEMICOLON, lexer.INT, lexer.FLOAT, lexer.STRING, lexer.FunctionMacro,
		lexer.LPAREN, lexer.RPAREN, lexer.LBRACK, lexer.RBRACK,
		lexer.COMMA, lexer.COLON, lexer.DOT, lexer.EOF:
		return false
	default:
		return true
	}
}

// expectIdentifier advances if peek token can be used as an identifier.
func (p *Parser) expectIdentifier() bool {
	peekType := p.cursor.Peek(1).Type

	if p.isIdentifierToken(peekType) {
		p.nextToken()
		return true
	}
	p.peekError(lexer.IDENT)
	return false
}

// peekError records DWScript's "X expected" for a missing peek token, anchored at
// the token found instead.
func (p *Parser) peekError(t lexer.TokenType) {
	p.addExpected(t)
}

// recordError appends a parser diagnostic unless it is an artifact of {$FATAL}
// truncation.
//
// A fatal directive ends tokenization wherever it appears, so any construct still open
// at that point looks unterminated to the parser. The resulting "end expected" style
// diagnostics describe the truncation, not the source, and DWScript does not emit them:
// the fatal message is the authoritative one. Errors raised before the truncated tail is
// reached are unaffected.
func (p *Parser) recordError(err *ParserError) {
	if p.l != nil && p.l.StoppedByFatal() && p.atTruncatedEnd() {
		return
	}
	if p.stopped() {
		return
	}
	p.errors = append(p.errors, err)
}

// recordStop records err as a compiler stop. DWScript's AddCompilerStop raises out of
// the compiler, so every diagnostic the parser would otherwise produce afterwards is
// recovery noise that upstream never emits.
func (p *Parser) recordStop(err *ParserError) {
	err.Stop = true
	p.recordError(err)
}

// deferExpressionStop keeps the parse-only fallback when only name
// resolution can decide whether the expression is required.
func (p *Parser) deferExpressionStop(found lexer.Token) {
	err := p.errorAtToken(found, "Expression expected", ErrInvalidExpression)
	err.Stop, err.Provisional = true, true
	p.recordError(err)
}

// stopped reports whether a compiler stop has been recorded. It is derived from the
// error list so speculative parses that restore an earlier error list also undo it.
func (p *Parser) stopped() bool {
	for i := len(p.errors) - 1; i >= 0; i-- {
		if p.errors[i].Stop && !p.errors[i].Provisional && p.errors[i].DeferredIndex == nil {
			return true
		}
	}
	return false
}

// stoppedSince reports whether a compiler stop was recorded at or after the
// error-list mark (a len(p.errors) taken earlier).
func (p *Parser) stoppedSince(mark int) bool {
	for i := len(p.errors) - 1; i >= mark && i >= 0; i-- {
		if p.errors[i].Stop && !p.errors[i].Provisional && p.errors[i].DeferredIndex == nil {
			return true
		}
	}
	return false
}

func (p *Parser) enterParentheses() func() {
	outer := p.insideParentheses
	p.insideParentheses = true
	return func() { p.insideParentheses = outer }
}

// parseCallArguments reads the argument list of any call form. When a compiler
// stop cuts the list short, upstream's ReadArguments has already compiled the
// arguments it finished, so their diagnostics stand, but the call itself is never
// resolved. truncated reports that case. args can end in an interrupted
// call carrying diagnostics of its own (see finishArgument).
// PRE: cursor is LPAREN
// POST: cursor is RPAREN, or where the stop left it
func (p *Parser) parseCallArguments() (args []ast.Expression, truncated bool, commas []lexer.Position) {
	args, commas = p.parseExpressionList()
	return args, p.stopped(), commas
}

// finishArgument distinguishes retention from continuation. A stopped
// argument can contain an interrupted call with a reached name or completed
// children. Keep that information, but never read another separator or
// argument past the stop. Other partial expressions are not safe to check.
func (p *Parser) finishArgument(arg ast.Expression, mark int) (keep, stop bool) {
	// A boundary inside an unfinished list is a real stop for the outer
	// call. Keep the token position of the provisional diagnostic.
	for _, err := range p.errors[mark:] {
		err.Provisional = false
	}
	stop = p.stoppedSince(mark)
	if !stop {
		return arg != nil, false
	}
	return interruptedCall(arg), true
}

// Only the final operand can be interrupted. Earlier operands completed
// before the parser reached the call and must stay in source order.
func interruptedCall(expr ast.Expression) bool {
	for {
		switch n := expr.(type) {
		case *ast.CallExpression:
			return n.Truncated
		case *ast.NewExpression:
			return n.Truncated
		case *ast.MethodCallExpression:
			return n.Truncated
		case *ast.InheritedExpression:
			return n.Truncated
		case *ast.DebugBreakExpression:
			return n.Incomplete
		case *ast.AddressOfExpression:
			expr = n.Operator
		case *ast.ArrayLiteralExpression:
			if len(n.Elements) == 0 {
				return false
			}
			expr = n.Elements[len(n.Elements)-1]
		case *ast.UnaryExpression:
			expr = n.Right
		case *ast.BinaryExpression:
			expr = n.Right
		default:
			return false
		}
	}
}

// atTruncatedEnd reports whether the parser has reached the synthetic end of input.
func (p *Parser) atTruncatedEnd() bool {
	return p.cursor.Current().Type == lexer.EOF || p.cursor.Peek(1).Type == lexer.EOF
}

// addError adds a generic error message with the specified error code.
func (p *Parser) addError(msg string, code string) {
	curTok := p.cursor.Current()

	err := NewParserError(
		curTok.Pos,
		curTok.Length(),
		msg,
		code,
	)
	p.recordError(err)
}

// addStructuredError adds a structured error with auto-injected block context.
func (p *Parser) addStructuredError(structErr *StructuredParserError) {
	if structErr.BlockContext == nil {
		structErr.BlockContext = p.currentBlockContext()
	}
	p.recordError(structErr.ToParserError())
}

// addStructuredStop records a structured error as a compiler stop, the way
// addStructuredError records an ordinary one.
func (p *Parser) addStructuredStop(structErr *StructuredParserError) {
	if structErr.BlockContext == nil {
		structErr.BlockContext = p.currentBlockContext()
	}
	p.recordStop(structErr.ToParserError())
}

// noPrefixParseFnError adds a localized syntax error for tokens that cannot start an expression.
func (p *Parser) noPrefixParseFnError(tok lexer.Token) {
	var msg string

	switch tok.Type {
	case lexer.DOTDOT:
		// The range token leaves the scanner on its second dot.
		tok.Pos.Column++
		tok.Pos.Offset++
		tok.Literal = "."
		msg = "Expression expected"
	case lexer.EOF, lexer.SEMICOLON, lexer.RPAREN, lexer.RBRACK, lexer.END, lexer.ELSE, lexer.THEN, lexer.DO, lexer.OF, lexer.DOT:
		msg = "Expression expected"
	default:
		msg = fmt.Sprintf("Expression expected before %s", tok.Type)
	}

	err := p.errorAtToken(tok, msg, ErrInvalidExpression)
	if msg == "Expression expected" {
		// ReadTerm's "no expression found" is an AddCompilerStop upstream.
		p.recordStop(err)
		return
	}
	p.recordError(err)
}

// registerPrefix registers a prefix parse function for a token type.
func (p *Parser) registerPrefix(tokenType lexer.TokenType, fn prefixParseFn) {
	p.prefixParseFns[tokenType] = fn
}

// registerInfix registers an infix parse function for a token type.
func (p *Parser) registerInfix(tokenType lexer.TokenType, fn infixParseFn) {
	p.infixParseFns[tokenType] = fn
}

// getPrecedence returns the precedence of a token type (LOWEST if not found).
func getPrecedence(tokenType lexer.TokenType) int {
	if prec, ok := precedences[tokenType]; ok {
		return prec
	}
	return LOWEST
}

// saveState captures full parser state for speculative parsing with backtracking.
func (p *Parser) saveState() ParserState {
	// Peek extends the cursor buffer in place. Preserve its length together with
	// the lexer position, so restoring speculation cannot duplicate tokens.
	cursorCopy := p.cursor.Clone()
	errorsCopy := make([]*ParserError, len(p.errors))
	copy(errorsCopy, p.errors)
	blockStackCopy := make([]BlockContext, len(p.blockStack))
	copy(blockStackCopy, p.blockStack)
	pendingCopy := make([]ast.Statement, len(p.pendingTypeDecls))
	copy(pendingCopy, p.pendingTypeDecls)

	return ParserState{
		errors:               errorsCopy,
		warnings:             slices.Clone(p.warnings),
		lexerState:           p.l.SaveState(),
		parsingPostCondition: p.parsingPostCondition,
		blockStack:           blockStackCopy,
		pendingTypeDecls:     pendingCopy,
		ctx:                  p.ctx.Snapshot(),
		cursor:               cursorCopy,
	}
}

// restoreState restores parser to a previously saved state (undoes all changes).
func (p *Parser) restoreState(state ParserState) {
	p.errors = state.errors
	p.warnings = state.warnings
	p.parsingPostCondition = state.parsingPostCondition
	p.blockStack = state.blockStack
	p.pendingTypeDecls = state.pendingTypeDecls
	p.l.RestoreState(state.lexerState)
	p.ctx.Restore(state.ctx)
	p.cursor = state.cursor.Clone()
}

// pushBlockContext tracks block nesting for better error messages.
func (p *Parser) pushBlockContext(blockType string, startPos lexer.Position) {
	p.ctx.PushBlock(blockType, startPos)
	p.blockStack = append(p.blockStack, BlockContext{
		BlockType: blockType,
		StartPos:  startPos,
		StartLine: startPos.Line,
	})
}

// popBlockContext exits the current block context.
func (p *Parser) popBlockContext() {
	p.ctx.PopBlock()
	if len(p.blockStack) > 0 {
		p.blockStack = p.blockStack[:len(p.blockStack)-1]
	}
}

// currentBlockContext returns the innermost block context, or nil if none.
func (p *Parser) currentBlockContext() *BlockContext {
	return p.ctx.CurrentBlock()
}

// Synchronization token sets for error recovery (safe points to resume parsing).
var (
	statementStarters = []lexer.TokenType{
		lexer.VAR, lexer.CONST, lexer.TYPE,
		lexer.IF, lexer.WHILE, lexer.FOR, lexer.REPEAT, lexer.CASE,
		lexer.BEGIN, lexer.TRY, lexer.RAISE,
		lexer.BREAK, lexer.CONTINUE, lexer.EXIT,
		lexer.FUNCTION, lexer.PROCEDURE,
		lexer.CLASS, lexer.RECORD, lexer.INTERFACE,
		lexer.IDENT,
	}

	blockClosers = []lexer.TokenType{
		lexer.END, lexer.UNTIL, lexer.ELSE, lexer.EXCEPT, lexer.FINALLY,
	}
	declarationStarters = []lexer.TokenType{
		lexer.VAR, lexer.CONST, lexer.TYPE,
		lexer.FUNCTION, lexer.PROCEDURE,
		lexer.CLASS, lexer.RECORD, lexer.INTERFACE,
	}
)

// synchronize advances to a safe point after an error.
// Stops at syncTokens, statement starters, block closers, or EOF.
func (p *Parser) synchronize(syncTokens []lexer.TokenType) bool {
	syncMap := make(map[lexer.TokenType]bool)
	for _, t := range syncTokens {
		syncMap[t] = true
	}
	for _, t := range statementStarters {
		syncMap[t] = true
	}
	for _, t := range blockClosers {
		syncMap[t] = true
	}

	for p.cursor.Current().Type != lexer.EOF {
		if syncMap[p.cursor.Current().Type] {
			return true
		}
		p.cursor = p.cursor.Advance()
	}
	return false
}

// addErrorWithContext adds an error with block context info appended.
func (p *Parser) addErrorWithContext(msg string, code string) {
	if ctx := p.currentBlockContext(); ctx != nil {
		msg = fmt.Sprintf("%s (in %s block starting at line %d)", msg, ctx.BlockType, ctx.StartLine)
	}
	p.addError(msg, code)
}

// endPosFromToken calculates the end position of a token for AST EndPos fields.
func (p *Parser) endPosFromToken(tok lexer.Token) lexer.Position {
	return tok.End()
}

// ListParseOptions configures parseSeparatedList behavior.
type ListParseOptions struct {
	Separators             []lexer.TokenType // Token types that separate items (e.g., COMMA)
	Terminator             lexer.TokenType   // Token that ends the list (e.g., RPAREN)
	AllowTrailingSeparator bool              // Allow (1, 2, 3,) with trailing separator
	AllowEmpty             bool              // Allow empty lists
	RequireTerminator      bool              // Automatically consume terminator at end
}

// parseSeparatedList parses a delimited list using the provided callback.
// Entry: curToken is first item or terminator. Exit: curToken is terminator (if required).
func (p *Parser) parseSeparatedList(opts ListParseOptions, parseItem func() bool) (itemCount int, success bool) {
	if p.curTokenIs(opts.Terminator) {
		if !opts.AllowEmpty {
			return 0, false
		}
		return 0, true
	}

	// Parse first item
	if !parseItem() {
		return 0, false
	}
	itemCount = 1

	// Parse remaining items
	for p.peekTokenIsSomeOf(opts.Separators...) {
		p.nextToken() // consume separator
		if opts.AllowTrailingSeparator && p.peekTokenIs(opts.Terminator) {
			if opts.RequireTerminator {
				p.nextToken()
			}
			return itemCount, true
		}
		p.nextToken() // move to next item

		// Parse the item
		if !parseItem() {
			return itemCount, false
		}
		itemCount++
	}

	// Expect terminator
	if opts.RequireTerminator {
		if !p.expectPeek(opts.Terminator) {
			return itemCount, false
		}
	}

	return itemCount, true
}

// peekTokenIsSomeOf checks if peekToken is one of the given types.
func (p *Parser) peekTokenIsSomeOf(types ...lexer.TokenType) bool {
	for _, t := range types {
		if p.peekTokenIs(t) {
			return true
		}
	}
	return false
}

// parseSeparatedListBeforeStart is like parseSeparatedList but curToken is before list (e.g., LPAREN).
func (p *Parser) parseSeparatedListBeforeStart(opts ListParseOptions, parseItem func() bool) (itemCount int, success bool) {
	if p.peekTokenIs(opts.Terminator) {
		if !opts.AllowEmpty {
			return 0, false
		}
		p.nextToken()
		return 0, true
	}

	// Advance to first item
	p.nextToken()
	return p.parseSeparatedList(opts, parseItem)
}

// ParseProgram parses the entire program and returns the AST root node.
func (p *Parser) ParseProgram() *ast.Program {
	program := &ast.Program{}
	program.Statements = []ast.Statement{}

	// If the file starts with 'unit', parse it as a unit
	if p.curTokenIs(lexer.UNIT) {
		unit := p.parseUnit()
		if unit != nil {
			program.Statements = append(program.Statements, unit)
		}
		program.EndPos = p.cursor.Current().End()
		return program
	}

	// Only a named program starts in a declaration section. ReadStatement
	// switches to mixed declarations and statements at the first instruction.
	programDeclarations := p.curTokenIs(lexer.PROGRAM)
	if programDeclarations {
		p.parseProgramDeclaration()
		p.nextToken()
	}

	// Otherwise, parse as a regular program
	for !p.curTokenIs(lexer.EOF) {
		if p.curTokenIs(lexer.SEMICOLON) {
			p.nextToken()
			continue
		}

		// Block readers consume their own END. At the root, ReadRootStatement
		// reports it as an ordinary error and continues with later statements.
		if p.curTokenIs(lexer.END) {
			if !p.stopped() {
				tok := p.cursor.Current()
				p.recordError(NewParserError(tok.Pos, tok.Length(), "Unexpected END", ErrUnexpectedToken))
			}
			p.nextToken()
			continue
		}

		// A detached ELSE or OVERLOAD has no owner at statement level.
		if p.curTokenIs(lexer.ELSE) || p.curTokenIs(lexer.OVERLOAD) {
			tok := p.cursor.Current()
			message := `Unexpected "else"`
			if tok.Type == lexer.OVERLOAD {
				message = `Unexpected "overload"`
			}
			p.recordStop(NewParserError(tok.Pos, tok.Length(), message, ErrUnexpectedToken))
			break
		}

		// A DOT after the main program block terminates parsing
		if p.curTokenIs(lexer.DOT) {
			p.nextToken()
			break
		}

		programDeclarations = programDeclarations && isDeclarationStart(p.cursor.Current().Type)
		stmt := p.parseStatementInContext(ordinaryRoutineDeclaration, programDeclarations)
		if stmt != nil {
			// Unwrap var declaration blocks to avoid extra scope nesting
			if blockStmt, ok := stmt.(*ast.BlockStatement); ok && p.isVarDeclBlock(blockStmt) {
				program.Statements = append(program.Statements, blockStmt.Statements...)
			} else {
				program.Statements = append(program.Statements, stmt)
			}
		}
		p.nextToken()
	}

	// Program has no BaseNode for NodeBuilder to finish. Keep the final
	// token, including directives after the last statement, for end checks.
	program.EndPos = p.cursor.Current().End()
	return program
}

// isVarDeclBlock checks if a BlockStatement wraps var declarations (VAR token, not BEGIN).
func (p *Parser) isVarDeclBlock(block *ast.BlockStatement) bool {
	if block.Token.Type != lexer.VAR || len(block.Statements) == 0 {
		return false
	}
	for _, stmt := range block.Statements {
		if _, ok := stmt.(*ast.VarDeclStatement); !ok {
			return false
		}
	}
	return true
}

// parseFieldInitializer parses an optional field initializer (= Value or := Value).
// PRE: cursor is last token of type annotation. POST: cursor is last token of init expr if present.
func (p *Parser) parseFieldInitializer(fieldNames []*ast.Identifier) ast.Expression {
	if !p.peekTokenIs(lexer.EQ) && !p.peekTokenIs(lexer.ASSIGN) {
		return nil
	}
	if len(fieldNames) > 1 {
		p.addError("initialization not allowed for comma-separated field declarations", ErrInvalidExpression)
		return nil
	}

	p.nextToken() // move to '=' or ':='
	p.nextToken() // move to value expression

	// Parse initialization expression
	initValue := p.parseExpression(LOWEST)
	if initValue == nil {
		p.addError("expected initialization expression after = or :=", ErrInvalidExpression)
		return nil
	}
	return initValue
}
