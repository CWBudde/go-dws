package parser

import (
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// isCallingConvention checks if a string is a calling convention keyword.
// Calling conventions are contextual identifiers, not reserved keywords,
// so they're tokenized as IDENT by the lexer.
func isCallingConvention(literal string) bool {
	return ident.Equal(literal, "register") || ident.Equal(literal, "pascal") ||
		ident.Equal(literal, "cdecl") || ident.Equal(literal, "safecall") ||
		ident.Equal(literal, "stdcall") || ident.Equal(literal, "fastcall") ||
		ident.Equal(literal, "reference")
}

// parseFunctionLocalDeclarations reads the declarations before a routine's BEGIN.
// DWScript permits local routines here only in an explicit unit implementation.
// PRE: cursor precedes any local declarations
// POST: cursor is at last token of last declaration
//
//nolint:gocyclo // Local declaration parser handling variables, constants and nested routines.
func (p *Parser) parseFunctionLocalDeclarations(fn *ast.FunctionDecl) bool {
	cursor := p.cursor

	for {
		next := cursor.Peek(1)
		if p.inUnitImplementation && (next.Type == lexer.FUNCTION || next.Type == lexer.PROCEDURE) {
			p.nextToken()
			local := p.parseStatement()
			if local == nil || p.stopped() {
				return false
			}
			if fn.Body == nil {
				fn.Body = &ast.BlockStatement{BaseNode: ast.BaseNode{Token: next}}
			}
			fn.Body.Statements = append(fn.Body.Statements, local)
			cursor = p.cursor
			continue
		}
		if next.Type != lexer.VAR && next.Type != lexer.CONST {
			break
		}
		cursor = cursor.Advance() // move to 'var' or 'const'
		p.cursor = cursor

		if cursor.Current().Type == lexer.VAR {
			// Parse multiple variable declarations
			for {
				if cursor.Current().Type == lexer.VAR {
					if cursor.Peek(1).Type != lexer.IDENT {
						break
					}
				} else if cursor.Current().Type != lexer.IDENT {
					break
				}

				varDecl := p.parseVarDeclaration(true)
				if varDecl == nil {
					break
				}
				cursor = p.cursor

				if fn.Body == nil {
					fn.Body = &ast.BlockStatement{
						BaseNode: ast.BaseNode{Token: cursor.Current()},
					}
				}

				if blockStmt, ok := varDecl.(*ast.BlockStatement); ok && p.isVarDeclBlock(blockStmt) {
					fn.Body.Statements = append(fn.Body.Statements, blockStmt.Statements...)
				} else {
					fn.Body.Statements = append(fn.Body.Statements, varDecl)
				}

				if cursor.Peek(1).Type != lexer.IDENT {
					break
				}

				cursor = cursor.Advance() // move to next identifier
				p.cursor = cursor
			}
		} else if cursor.Current().Type == lexer.CONST {
			constDecl := p.parseConstDeclaration()
			if constDecl != nil {
				if fn.Body == nil {
					fn.Body = &ast.BlockStatement{
						BaseNode: ast.BaseNode{Token: cursor.Current()},
					}
				}
				fn.Body.Statements = append(fn.Body.Statements, constDecl)
			}
			cursor = p.cursor
		}
	}

	return true
}

// parseSingleDirective parses a single function directive and advances the cursor.
// Returns true if a directive was parsed, false if no more directives.
//
//nolint:gocyclo // Switch-based directive dispatcher has inherent complexity
func (p *Parser) parseSingleDirective(fn *ast.FunctionDecl, nextTok lexer.Token, allowExport bool) bool {
	cursor := p.cursor
	// Once export has been read, the remaining declaration phases are helper,
	// calling qualifiers, inline and deprecated. Linkage and overload precede it.
	if fn.IsExport {
		switch nextTok.Type {
		case lexer.HELPER, lexer.IDENT, lexer.INLINE, lexer.DEPRECATED:
		default:
			return false
		}
	}

	switch nextTok.Type {
	case lexer.STATIC:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsStatic = true
		fn.StaticPos = cursor.Current().Pos

	case lexer.VIRTUAL:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsVirtual = true
		fn.VirtualPos = cursor.Current().Pos

	case lexer.OVERRIDE:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsOverride = true
		fn.OverridePos = nextTok.Pos

	case lexer.FINAL:
		p.cursor = cursor.Advance()
		fn.IsFinal = true
		fn.FinalPos = nextTok.Pos

	case lexer.REINTRODUCE:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsReintroduce = true

	case lexer.DEFAULT:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsDefault = true
		fn.DefaultPos = cursor.Current().Pos

	case lexer.ABSTRACT:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsAbstract = true
		fn.AbstractPos = cursor.Current().Pos

	case lexer.EXTERNAL:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsExternal = true
		fn.ExternalPos = cursor.Current().Pos

		// Check for optional external name string
		switch name := cursor.Peek(1); name.Type {
		case lexer.STRING:
			cursor = cursor.Advance()
			p.cursor = cursor
			fn.ExternalName = cursor.Current().Literal
		case lexer.SEMICOLON, lexer.PROPERTY, lexer.ARRAY:
			// ReadExternalName permits a bare directive and dedicated forms.
		default:
			anchor := p.anchorFor(name)
			p.recordStop(NewParserError(anchor.Pos, anchor.Length(), "String expected", ErrUnexpectedToken))
			return false
		}
		// ReadProcDeclProperty checks both constraints at PROPERTY, after
		// the optional host name. Keep the semicolon for normal recovery.
		if p.peekTokenIs(lexer.PROPERTY) {
			p.nextToken()
			fn.IsExternalProperty = true
			if fn.ReturnType == nil {
				p.addError("External properties require a type", ErrInvalidSyntax)
			}
			if len(fn.Parameters) > 1 {
				p.addError("External properties can only have zero or one argument", ErrInvalidSyntax)
			}
		}

	case lexer.EXPORT:
		if !allowExport || fn.IsExport || fn.IsHelper || fn.CallingConvention != "" || fn.IsInline || fn.IsDeprecated {
			return false
		}
		cursor = cursor.Advance()
		fn.IsExport = true
		fn.ExportPos = cursor.Current().Pos
		if cursor.Peek(1).Type == lexer.STRING {
			cursor = cursor.Advance()
			fn.HasExportName = true
			fn.ExternalName = cursor.Current().Literal
		}
		p.cursor = cursor

	case lexer.OVERLOAD:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsOverload = true

	case lexer.INLINE:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsInline = true

	case lexer.EMPTY:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsEmpty = true

	case lexer.HELPER:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsHelper = true
		fn.HelperPos = cursor.Current().Pos
		if p.isIdentifierToken(cursor.Peek(1).Type) {
			cursor = cursor.Advance()
			p.cursor = cursor
			fn.HelperName = &ast.Identifier{
				BaseNode: ast.BaseNode{Token: cursor.Current()},
				Value:    cursor.Current().Literal,
			}
		}

	case lexer.FORWARD:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsForward = true
		fn.ForwardPos = cursor.Current().Pos

	case lexer.DEPRECATED:
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.IsDeprecated = true

		// Check for optional deprecation message
		if cursor.Peek(1).Type == lexer.STRING {
			cursor = cursor.Advance()
			p.cursor = cursor
			fn.DeprecatedMessage = cursor.Current().Literal
		}

	case lexer.IDENT:
		if !isCallingConvention(nextTok.Literal) {
			return false
		}
		cursor = cursor.Advance()
		p.cursor = cursor
		fn.CallingConvention = ident.Normalize(cursor.Current().Literal)
		fn.CallingConventionPos = cursor.Current().Pos

	default:
		return false
	}

	// Expect semicolon after directive
	cursor = p.cursor
	if cursor.Peek(1).Type != lexer.SEMICOLON {
		p.addExpected(lexer.SEMICOLON)
		return false
	}
	cursor = cursor.Advance() // move to SEMICOLON
	p.cursor = cursor

	return true
}

// parseFunctionDirectives parses function/procedure directives (static, virtual, override, etc.).
// PRE: cursor is at semicolon after function signature
// POST: cursor is at last semicolon after last directive
func (p *Parser) parseFunctionDirectives(fn *ast.FunctionDecl, allowExport bool, context routineDeclarationContext) {
	// Qualified implementations go straight from their signature to the body.
	if fn.ClassName != nil && context != memberRoutineDeclaration {
		return
	}
	if context != memberRoutineDeclaration {
		// Each phase is read once. A late or repeated directive belongs to the
		// body's required-BEGIN check, so leave its token untouched.
		for _, kind := range []lexer.TokenType{
			lexer.OVERLOAD, lexer.EXTERNAL, lexer.FORWARD, lexer.EXPORT,
			lexer.HELPER, lexer.IDENT, lexer.INLINE, lexer.DEPRECATED,
		} {
			nextTok := p.cursor.Peek(1)
			if nextTok.Type == kind && !p.parseSingleDirective(fn, nextTok, allowExport) {
				break
			}
		}
		return
	}
	for {
		nextTok := p.cursor.Peek(1)
		// FINAL follows the virtual qualifier and optional DEFAULT.
		if fn.IsFinal {
			switch nextTok.Type {
			case lexer.VIRTUAL, lexer.OVERRIDE, lexer.ABSTRACT, lexer.DEFAULT, lexer.FINAL, lexer.OVERLOAD, lexer.REINTRODUCE:
				p.addExpectedStop(lexer.IDENT)
				return
			}
		}
		// ReadMethodDecl consumes OVERLOAD before the virtual qualifier.
		// A later OVERLOAD belongs to the next member's name check.
		if nextTok.Type == lexer.OVERLOAD && (fn.IsVirtual || fn.IsOverride || fn.IsAbstract) {
			p.addExpectedStop(lexer.IDENT)
			return
		}
		if !p.parseSingleDirective(fn, nextTok, allowExport) {
			break
		}
	}
}

// checkResultColon mirrors ReadFuncResultType. Keep parsing the result type
// after the diagnostic so that the body can still refer to Result.
func (p *Parser) checkResultColon(kind lexer.TokenType, colon lexer.Token) {
	if kind == lexer.PROCEDURE {
		p.addParserErrorAt(colon.Pos, colon.Length(), "No result type expected", ErrInvalidSyntax)
	}
}

// parseFunctionReturnType parses and converts a return type expression to TypeAnnotation.
// PRE: cursor is at type expression
// POST: cursor is at last token of type expression
func (p *Parser) parseFunctionReturnType() *ast.TypeAnnotation {
	typeExpr := p.parseTypeExpression()
	if isInvalidTypeExpression(typeExpr) {
		p.addError("expected return type after ':'", ErrExpectedType)
		return nil
	}

	// Convert TypeExpression to TypeAnnotation
	switch te := typeExpr.(type) {
	case *ast.TypeAnnotation:
		return te
	case *ast.FunctionPointerTypeNode:
		return &ast.TypeAnnotation{
			Token:      te.Token,
			Name:       te.String(),
			InlineType: te,
		}
	case *ast.SetTypeNode:
		return &ast.TypeAnnotation{
			Token:      te.Token,
			Name:       te.String(),
			InlineType: te,
		}
	case *ast.ArrayTypeNode:
		if te == nil {
			p.addError("array type expression is nil in return type", ErrInvalidType)
			return nil
		}
		token := te.Token
		if token.Type == 0 || token.Literal == "" {
			token = lexer.Token{Type: lexer.ARRAY, Literal: "array", Pos: lexer.Position{}}
		}
		return &ast.TypeAnnotation{
			Token:      token,
			Name:       te.String(),
			InlineType: te,
		}
	default:
		p.addError("unsupported type expression in return type", ErrInvalidType)
		return nil
	}
}

// looksLikeMethodTypeParams performs a non-consuming lookahead to decide whether
// the token after the cursor opens a generic type-parameter list that closes and
// is immediately followed by a '.', as in `TTest<T>.Test`. The trailing dot is
// what distinguishes it from a comparison such as `a < b`, and it confines type
// parameters to class-name segments: a generic free function `Foo<T>(x)` is not
// supported and still takes the existing error path.
//
// Unlike looksLikeGenericTypeRef, any token is allowed inside the brackets, so
// constrained headers like `TTest<T: TObject>.Test` are recognized too —
// parseGenericParameters accepts constraints on an owner.
//
// PRE/POST: cursor unchanged.
func (p *Parser) looksLikeMethodTypeParams() bool {
	if p.cursor.Peek(1).Type != lexer.LESS {
		return false
	}
	depth := 0
	for i := 1; i <= 64; i++ {
		switch p.cursor.Peek(i).Type {
		case lexer.LESS:
			depth++
		case lexer.GREATER:
			depth--
			if depth == 0 {
				return p.cursor.Peek(i+1).Type == lexer.DOT
			}
		case lexer.GREATER_GREATER:
			depth -= 2
			if depth <= 0 {
				return depth == 0 && p.cursor.Peek(i+1).Type == lexer.DOT
			}
		case lexer.SEMICOLON, lexer.LPAREN, lexer.BEGIN, lexer.EOF:
			// A header never spans these; give up rather than scan into the body.
			return false
		}
	}
	return false
}

// A missing '>' can hide the qualified header from looksLikeMethodTypeParams.
// CheckGenericParameters reads consecutive names, so a comma left by the
// malformed list is seen again by both the '>' and method-dot checks.
func (p *Parser) stopMalformedGenericOwner() bool {
	c := p.cursor
	if c.Peek(1).Type != lexer.LESS || !p.isIdentifierToken(c.Peek(2).Type) || c.Peek(3).Type != lexer.COMMA {
		return false
	}
	for i := 4; i < 64 && p.isIdentifierToken(c.Peek(i).Type); i += 2 {
		switch c.Peek(i + 1).Type {
		case lexer.COMMA:
			continue
		case lexer.DOT:
			comma := c.Peek(3)
			p.addExpectedAt(comma, lexer.IDENT)
			p.addExpectedAt(comma, lexer.GREATER)
			p.addExpectedStopAt(comma, lexer.DOT)
			return true
		default:
			return false
		}
	}
	return false
}

// parseFunctionQualifiedName parses a function name, which may be qualified
// (ClassName.MethodName), and where the class name may carry a generic
// type-parameter list (`TTest<T>.Method`). The returned typeParams are the
// names from that list; className keeps the base name (TTest), which is what
// the monomorphizer looks up.
//
// PRE: cursor is at function/procedure name
// POST: cursor is at function name (last identifier)
func (p *Parser) parseFunctionQualifiedName(fn *ast.FunctionDecl) (name, className *ast.Identifier, typeParams []string) {
	cursor := p.cursor

	firstIdent := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
		Value: cursor.Current().Literal,
	}

	// Collect qualified identifiers for nested classes (e.g., TOuter.TInner.Method)
	parts := []string{firstIdent.Value}
	// Advance through any ".Ident" segments to build the qualified class name,
	// allowing a generic type-parameter list on each class-name segment.
	for {
		// The owner identifier ends before its optional type parameters.
		segmentEnd := cursor.Current().End()
		p.cursor = cursor
		if p.looksLikeMethodTypeParams() {
			params, _ := p.parseGenericParameters(fn)
			if params == nil {
				return nil, nil, nil // parseGenericParameters recorded the error
			}
			typeParams = append(typeParams, params...)
			fn.ClassTypeParamEnd = p.cursor.Current().Pos
			cursor = p.cursor
		} else if p.stopMalformedGenericOwner() {
			return nil, nil, nil
		}
		if cursor.Peek(1).Type == lexer.DOT && !p.isMemberNameToken(cursor.Peek(2).Type) {
			// A qualified name that ends in its dot: "Name expected" at the
			// token found, a compiler stop (method_implem3).
			p.cursor = cursor.Advance() // move to '.'
			p.addExpectedStop(lexer.IDENT)
			return nil, nil, nil
		}
		if cursor.Peek(1).Type != lexer.DOT {
			break
		}
		firstIdent.EndPos = segmentEnd
		firstIdent.NextTokenPos = p.anchorFor(cursor.Peek(1)).Pos
		cursor = cursor.Advance() // move to '.'
		cursor = cursor.Advance() // move to next ident
		p.cursor = cursor
		parts = append(parts, cursor.Current().Literal)
	}

	// If we consumed at least one dot, build className from all but last part
	if len(parts) > 1 {
		className = firstIdent
		className.Value = strings.Join(parts[:len(parts)-1], ".")
		// Update name to the final identifier
		name = &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: cursor.Current(),
			},
			Value: parts[len(parts)-1],
		}
	} else {
		// The analyzer may resolve this name to a method owner. Preserve
		// the token where ReadMethodImpl would require a dot.
		firstIdent.NextTokenPos = p.foundToken().Pos
		name = firstIdent
		className = nil
	}

	return name, className, typeParams
}

// Syntax: function Name(params): Type; begin ... end;
//
//	procedure Name(params); begin ... end;
//
// PRE: cursor is FUNCTION or PROCEDURE
// POST: cursor is END or SEMICOLON (forward declaration) or last token of body
func (p *Parser) parseFunctionDeclaration() *ast.FunctionDecl {
	return p.parseFunctionDeclarationInContext(ordinaryRoutineDeclaration, nil)
}

type routineDeclarationContext uint8

const (
	ordinaryRoutineDeclaration routineDeclarationContext = iota
	memberRoutineDeclaration
	unitInterfaceRoutineDeclaration
)

// parseFunctionDeclarationInContext keeps ordinary routine directives separate
// from member declarations, whose class markers are assigned by their callers.
// PRE/POST: same cursor contract as parseFunctionDeclaration.
//
//nolint:gocyclo // Function declaration parser with multiple optional clauses
func (p *Parser) parseFunctionDeclarationInContext(context routineDeclarationContext, owner *ast.Identifier) *ast.FunctionDecl {
	cursor := p.cursor
	builder := p.StartNode()

	fn := &ast.FunctionDecl{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
	}

	// Parse function name (may be qualified: ClassName.MethodName). A keyword
	// may serve as a name (`procedure Method;`); a delimiter or literal cannot.
	if !p.isMemberNameToken(cursor.Peek(1).Type) {
		// Upstream reports the missing name and reads the routine on with an
		// empty one (proc_missing_name, constructor_no_name), so the token
		// found stays where it is.
		p.addExpected(lexer.IDENT)
		fn.Name = &ast.Identifier{BaseNode: ast.BaseNode{Token: cursor.Peek(1)}, Value: ""}
	} else {
		cursor = cursor.Advance() // move to name
		p.cursor = cursor

		fn.Name, fn.ClassName, fn.ClassTypeParams = p.parseFunctionQualifiedName(fn)
		if fn.Name == nil {
			return nil // malformed generic type-parameter list; error already recorded
		}
		cursor = p.cursor // reload cursor after parsing qualified name
	}

	// Outside a member declaration METHOD must name the owning class.
	if context == ordinaryRoutineDeclaration && fn.Token.Type == lexer.METHOD && fn.ClassName == nil {
		tok := fn.Name.Token
		p.recordStop(NewParserError(tok.Pos, tok.Length(), "Class name expected", ErrExpectedIdent))
		return nil
	}

	// Parse parameter list (if present)
	if cursor.Peek(1).Type == lexer.LPAREN {
		cursor = cursor.Advance() // move to '('
		p.cursor = cursor

		fn.Parameters = p.parseParameterList()
		cursor = p.cursor

		if cursor.Current().Type != lexer.RPAREN {
			p.addExpectedStop(lexer.RPAREN)
			return nil
		}
	}

	if cursor.Peek(1).Type == lexer.COLON {
		cursor = cursor.Advance() // move to ':'
		p.checkResultColon(fn.Token.Type, cursor.Current())
		cursor = cursor.Advance() // move past ':' to type expression
		p.cursor = cursor

		returnType := p.parseFunctionReturnType()
		if returnType == nil {
			return nil
		}
		fn.ReturnType = returnType
		cursor = p.cursor
	}

	// ReadProcDecl and ReadMethodImpl keep the first body token in lookahead
	// when the header semicolon is missing, including local declarations.
	next := cursor.Peek(1)
	headerSemicolonPos := next.Pos
	switch {
	case next.Type == lexer.SEMICOLON:
		cursor = cursor.Advance()
		p.cursor = cursor
	case (p.outline && next.Type == lexer.EOF) || (context == memberRoutineDeclaration && p.outlineMemberEnd()):
		// CodeDOM also accepts a standalone routine signature.
		builder.Finish(fn)
		return fn
	case context == ordinaryRoutineDeclaration && (next.Type == lexer.BEGIN || next.Type == lexer.VAR || next.Type == lexer.CONST):
		fn.MissingHeaderSemicolon = true
	default:
		p.addExpected(lexer.SEMICOLON)
		for p.cursor.Current().Type != lexer.SEMICOLON &&
			p.cursor.Current().Type != lexer.END &&
			p.cursor.Current().Type != lexer.EOF {
			p.cursor = p.cursor.Advance()
		}
		decl, _ := builder.Finish(fn).(*ast.FunctionDecl)
		return decl
	}

	fn.AfterSignaturePos = p.foundToken().Pos

	// Parse directives (static, virtual, override, etc.)
	allowExport := context != memberRoutineDeclaration && fn.ClassName == nil &&
		(fn.Token.Type == lexer.PROCEDURE || fn.Token.Type == lexer.FUNCTION)
	p.parseFunctionDirectives(fn, allowExport, context)
	cursor = p.cursor
	// A qualified name starts a method implementation, even in an interface.
	// Only unqualified top-level routines are implicitly forwarded.
	if context == unitInterfaceRoutineDeclaration && fn.ClassName == nil && !fn.IsExternal {
		fn.IsForward = true
	}
	if p.inUnitInterface && !fn.IsForward && !fn.IsExternal && !fn.IsEmpty {
		// ReadProcBody sees the header semicolon for a qualified method
		// and the first body token for a method declared inline. Keep
		// parsing the body so later declarations stay in their section.
		anchor := cursor.Peek(1)
		if fn.ClassName != nil {
			anchor = cursor.Current()
		}
		if fn.ClassName != nil || (context == memberRoutineDeclaration && (anchor.Type == lexer.BEGIN || anchor.Type == lexer.REQUIRE)) {
			p.addParserErrorAt(anchor.Pos, anchor.Length(), "Unexpected implementation in interface section", ErrUnitSection)
		}
	}

	// DWScript checks a routine's name against earlier declarations once the
	// header is complete: at the header's ';' when no directive follows, and
	// otherwise at the token after the last directive's ';'.
	if cursor.Current().Pos == headerSemicolonPos {
		fn.HeaderEndPos = headerSemicolonPos
	} else {
		fn.HeaderEndPos = cursor.Peek(1).Pos
	}

	// %FUNCTION% follows the body being read, including its local declarations
	// and contracts. Restore the outer routine after a nested declaration.
	outerRoutine := p.routineName
	p.routineName = fn.Name.Value
	if fn.ClassName != nil {
		owner = fn.ClassName
	}
	if owner != nil && owner.Value != "" {
		p.routineName = owner.Value + "." + p.routineName
	}
	defer func() { p.routineName = outerRoutine }()

	// Parse preconditions (require block) if present.
	unfinishedPreconditionsAtEOF := false
	if cursor.Peek(1).Type == lexer.REQUIRE {
		cursor = cursor.Advance() // move to REQUIRE
		p.cursor = cursor
		fn.PreConditions = p.parsePreConditions()
		cursor = p.cursor
		// A completed condition reader consumes its semicolon. Snapshot the
		// unfinished EOF case here, before any local declaration is read.
		unfinishedPreconditionsAtEOF = fn.PreConditions != nil &&
			cursor.Peek(1).Type == lexer.EOF && cursor.Current().Type != lexer.SEMICOLON
	}

	// Forward and external declarations have no body or local declarations.
	nextTok := cursor.Peek(1)
	if p.outline && nextTok.Type == lexer.EOF && fn.PreConditions == nil {
		builder.Finish(fn)
		return fn
	}
	if fn.IsForward || fn.IsExternal || fn.IsEmpty || (context == memberRoutineDeclaration && fn.ClassName == nil && nextTok.Type != lexer.BEGIN && nextTok.Type != lexer.VAR && nextTok.Type != lexer.CONST && nextTok.Type != lexer.REQUIRE) {
		decl, _ := builder.Finish(fn).(*ast.FunctionDecl)
		return decl
	}

	// Parse the local declarations preceding BEGIN.
	if !p.parseFunctionLocalDeclarations(fn) {
		return nil
	}
	cursor = p.cursor

	// Retain headers and the local prefix reached before a missing body. The
	// unfinished-contract EOF exception predates this reader and stays intact.
	if cursor.Peek(1).Type != lexer.BEGIN {
		if fn.IsExport || !unfinishedPreconditionsAtEOF {
			fn.BodyMissingBegin = true
			if cursor.Peek(1).Type == lexer.FORWARD {
				found := p.foundToken()
				p.recordStop(NewParserError(found.Pos, found.Length(), "There is already a forward declaration of this function", ErrUnexpectedToken))
			} else {
				p.addExpectedStop(lexer.BEGIN)
			}
		}
		if fn.Body != nil {
			fn.Body.Truncated = true
		}
		builder.Finish(fn)
		return fn
	}
	cursor = cursor.Advance() // move to BEGIN
	p.cursor = cursor

	bodyBlock := p.parseRoutineBodyBlock()
	cursor = p.cursor

	if bodyBlock != nil {
		if fn.Body == nil {
			fn.Body = bodyBlock
		} else {
			fn.Body.Statements = append(fn.Body.Statements, bodyBlock.Statements...)
			fn.Body.Truncated = fn.Body.Truncated || bodyBlock.Truncated
		}
	}

	if cursor.Current().Type == lexer.EOF {
		decl, _ := builder.Finish(fn).(*ast.FunctionDecl)
		return decl
	}

	// Check if we stopped at ENSURE inside the begin...end block
	if cursor.Current().Type == lexer.ENSURE {
		fn.PostConditions = p.parsePostConditions()
		cursor = p.cursor
		if cursor.Current().Type == lexer.EOF {
			// Preserve completed contract tests when the final message is
			// incomplete; their warnings precede the expression compiler stop.
			builder.Finish(fn)
			return fn
		}

		// Skip semicolons
		for cursor.Current().Type == lexer.SEMICOLON {
			cursor = cursor.Advance()
			p.cursor = cursor
		}

		// Advance to END if not already there
		if cursor.Current().Type != lexer.END {
			if cursor.Peek(1).Type != lexer.END {
				p.addError("expected 'end' after postconditions", ErrUnexpectedToken)
				return nil
			}
			cursor = cursor.Advance() // move to END
			p.cursor = cursor
		}
	}

	// CodeDOM fragments and the JavaScript compiler accept a final top-level
	// routine at EOF without a separator (UJSSmartLinkerTests.UnusedRecord).
	if cursor.Peek(1).Type == lexer.SEMICOLON {
		cursor = cursor.Advance()
		p.cursor = cursor
	} else if (!p.filterScript && !p.outline) || context != ordinaryRoutineDeclaration || outerRoutine != "" ||
		cursor.Current().Type != lexer.END || cursor.Peek(1).Type != lexer.EOF {
		p.addExpected(lexer.SEMICOLON)
		return nil
	}

	// Parse postconditions after end (if present and not already parsed inline)
	if cursor.Peek(1).Type == lexer.ENSURE {
		if fn.PostConditions != nil {
			p.addError("postconditions already defined inline; cannot define them again after 'end'", ErrInvalidSyntax)
			return nil
		}
		cursor = cursor.Advance() // move to ENSURE
		p.cursor = cursor

		fn.PostConditions = p.parsePostConditions()
		if fn.PostConditions != nil {
			decl, _ := builder.FinishWithNode(fn, fn.PostConditions).(*ast.FunctionDecl)
			return decl
		} else {
			decl, _ := builder.Finish(fn).(*ast.FunctionDecl)
			return decl
		}
	} else {
		decl, _ := builder.Finish(fn).(*ast.FunctionDecl)
		return decl
	}
}

// parseParameterList starts on the opening parenthesis.
func (p *Parser) parseParameterList() []*ast.Parameter {
	p.cursor = p.cursor.Advance()
	if p.cursor.Current().Type == lexer.RPAREN {
		return []*ast.Parameter{}
	}
	return p.parseParameterListAtToken(make(map[string]bool))
}

// parseParameterListAtToken reads named groups in routine declarations and
// function pointer types, from the first parameter to the closing parenthesis.
// Function pointer types check names during semantic analysis and pass nil.
func (p *Parser) parseParameterListAtToken(seen map[string]bool) []*ast.Parameter {
	var params []*ast.Parameter
	var defaultsRequired bool
	for {
		group := p.parseParameterGroup()
		if group == nil {
			return nil
		}
		// ReadParams requires a default once any earlier group used "=",
		// even if that initializer failed validation. Diagnose the group once.
		if len(group) > 0 && group[0].DefaultValueSeparatorPos.IsValid() {
			defaultsRequired = true
		} else if defaultsRequired && len(group) > 0 && group[0].Type != nil {
			anchor := p.foundToken()
			p.recordError(NewParserError(anchor.Pos, anchor.Length(), "Default value required", ErrInvalidSyntax))
		}
		if seen != nil {
			for _, param := range group {
				name := param.Name
				key := ident.Normalize(name.Value)
				if seen[key] {
					p.addParserErrorAt(name.Pos(), name.Token.Length(), `Name "`+name.Value+`" already exists`, ErrInvalidSyntax)
				}
				seen[key] = true
			}
		}
		params = append(params, group...)
		if p.cursor.Peek(1).Type != lexer.SEMICOLON {
			break
		}
		p.cursor = p.cursor.Advance().Advance()
	}

	if p.cursor.Peek(1).Type != lexer.RPAREN {
		p.addExpectedStop(lexer.RPAREN)
		return nil
	}
	p.cursor = p.cursor.Advance()
	return params
}

// parseParameterGroup parses a group of parameters with the same type.
// Syntax: name: Type  or  name1, name2, name3: Type  or  var name: Type  or  lazy name: Type  or  const name: Type
// PRE: cursor is VAR, CONST, LAZY, or first parameter name IDENT
// POST: cursor is last token of type expression or default value

// Syntax: name: Type  or  name1, name2, name3: Type  or  var name: Type  or  lazy name: Type  or  const name: Type
// PRE: cursor is at VAR, CONST, LAZY, or first parameter name IDENT
// POST: cursor is at last token of type expression or default value
//
//nolint:gocyclo // Parameter parser handling multiple modifiers and types
func (p *Parser) parseParameterGroup() []*ast.Parameter {
	// A parameter's type expression has no statement to hoist a synthesized
	// declaration in front of, so parseInlineSetEnum refuses one here rather
	// than leaking its members into the enclosing scope. See parseStatement.
	prevParsingParameterList := p.parsingParameterList
	p.parsingParameterList = true
	defer func() { p.parsingParameterList = prevParsingParameterList }()

	cursor := p.cursor
	params := []*ast.Parameter{}

	// ReadParams consumes one modifier, then ReadNameList requires a name.
	modifier := cursor.Current().Type
	isConst := modifier == lexer.CONST
	isLazy := modifier == lexer.LAZY
	byRef := modifier == lexer.VAR
	if isConst || isLazy || byRef {
		cursor = cursor.Advance()
		p.cursor = cursor
	}

	// Parse identifier list (name1, name2, name3)
	names := []*ast.Identifier{}

	// First identifier (allow contextual keywords like STEP)
	if !p.isIdentifierToken(cursor.Current().Type) {
		p.addExpectedStopCurrent(lexer.IDENT)
		return nil
	}

	name := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
		Value: cursor.Current().Literal,
	}
	names = append(names, name)

	// Additional identifiers separated by commas
	for cursor.Peek(1).Type == lexer.COMMA {
		cursor = cursor.Advance() // move to comma
		cursor = cursor.Advance() // move past comma
		p.cursor = cursor

		if !p.isIdentifierToken(cursor.Current().Type) {
			p.addExpectedCurrent(lexer.IDENT)
			return nil
		}

		name = &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: cursor.Current(),
			},
			Value: cursor.Current().Literal,
		}
		names = append(names, name)
	}

	// Check for ':' and type (optional for lambda parameters)
	var typeExpr ast.TypeExpression
	if cursor.Peek(1).Type == lexer.COLON {
		cursor = cursor.Advance() // move to ':'
		p.cursor = cursor
		if !p.canStartTypeExpression(cursor.Peek(1).Type) {
			// "Type expected" at the token found, which stays where it is so
			// the parameter list can still close (method_params).
			p.addTypeExpectedAt(cursor.Peek(1))
			typeExpr = &ast.InvalidTypeExpression{BaseNode: ast.BaseNode{Token: cursor.Peek(1)}}
		} else {
			cursor = cursor.Advance() // move past ':' to type expression
			p.cursor = cursor

			errorCount := len(p.errors)
			typeExpr = p.parseTypeExpression()
			if isInvalidTypeExpression(typeExpr) {
				if len(p.errors) == errorCount {
					return nil
				}
				if typeExpr == nil {
					// Already reported; keep the parameter so the analyzer sees
					// a refused type rather than a missing one (class_type).
					typeExpr = &ast.InvalidTypeExpression{BaseNode: ast.BaseNode{Token: cursor.Peek(1)}}
				}
			}

			// Update cursor after type parsing
			cursor = p.cursor
		}
	} else if !p.parsingLambdaParameters {
		// A routine's parameter must have its type: a compiler stop upstream
		// (const_param3).
		p.addExpectedStop(lexer.COLON)
		return nil
	}
	// Retain the token where ReadParams needs a colon if the surrounding
	// call cannot supply a common lambda parameter type.
	var untypedEnd lexer.Position
	if typeExpr == nil {
		untypedEnd = cursor.Peek(1).Pos
	}

	// Parse optional default value
	var defaultValue ast.Expression
	var defaultValueSeparatorPos lexer.Position
	if cursor.Peek(1).Type == lexer.EQ {
		defaultValueSeparatorPos = cursor.Peek(1).Pos
		p.addParameterDefaultModifierError(cursor.Peek(1), isLazy, byRef, isConst)

		cursor = cursor.Advance() // move to '='
		cursor = cursor.Advance() // move past '='
		p.cursor = cursor

		defaultValue = p.parseExpression(LOWEST)
		if isInvalidExpression(defaultValue) {
			err := NewStructuredError(ErrKindMissing).
				WithCode(ErrInvalidExpression).
				WithMessage("expected default value expression after '='").
				WithPosition(cursor.Current().Pos, cursor.Current().Length()).
				WithExpectedString("expression").
				WithParsePhase("function parameter").
				Build()
			p.addStructuredError(err)
			return nil
		}

		// Cursor is already updated by parseExpression
		_ = p.cursor
	}

	// Create parameter nodes for each name
	for _, name := range names {
		param := &ast.Parameter{
			Token:                    name.Token,
			Name:                     name,
			Type:                     typeExpr,
			ByRef:                    byRef,
			IsConst:                  isConst,
			IsLazy:                   isLazy,
			DefaultValue:             defaultValue,
			DefaultValueSeparatorPos: defaultValueSeparatorPos,
			EndPos:                   untypedEnd,
		}
		params = append(params, param)
	}

	return params
}

// addParameterDefaultModifierError reports a forbidden default at its equals sign.
// ReadParams continues parsing the initializer after this ordinary error, keeping
// the parameter's modifier and expression available for semantic recovery.
func (p *Parser) addParameterDefaultModifierError(equals lexer.Token, isLazy, byRef, isConst bool) {
	var message string
	switch {
	case isLazy:
		message = "lazy parameter cannot have a default value"
	case byRef:
		message = "var parameter cannot have a default value"
	case isConst:
		message = "const parameter cannot have a default value"
	default:
		return
	}
	p.recordError(NewParserError(equals.Pos, equals.Length(), message, ErrInvalidSyntax))
}

// Used for shorthand function pointer syntax: function(Integer, String): Boolean
//
// Syntax:
//   - function(Integer): Boolean                  - single param
//   - function(Integer, String): Boolean          - comma-separated
//   - function(Integer; String; Boolean): Float   - semicolon-separated
//
// The parser is positioned at the first type token when this is called.
// Parameters will have nil Name fields.
//
// This format is used in type declarations but not in actual function definitions.
// Example: type TFunc = function(Integer, String): Boolean;
// PRE: cursor is first type token or modifier (CONST, VAR, LAZY)
// POST: cursor is RPAREN
func (p *Parser) parseTypeOnlyParameterListAtToken() []*ast.Parameter {
	params := []*ast.Parameter{}
	cursor := p.cursor

	// Current token is first type
	for {
		// Check for modifiers (const, var, lazy)
		isConst := false
		isLazy := false
		byRef := false
		paramToken := cursor.Current()

		if cursor.Current().Type == lexer.CONST {
			isConst = true
			cursor = cursor.Advance()
			p.cursor = cursor
		}
		if cursor.Current().Type == lexer.LAZY {
			isLazy = true
			cursor = cursor.Advance()
			p.cursor = cursor
		}
		if cursor.Current().Type == lexer.VAR {
			byRef = true
			cursor = cursor.Advance()
			p.cursor = cursor
		}

		// Parse type expression (could be complex like "array of Integer" or "function(Integer): Integer")
		typeExpr := p.parseTypeExpression()
		if isInvalidTypeExpression(typeExpr) {
			p.addError("expected type in function pointer parameter list", ErrExpectedType)
			params = append(params, &ast.Parameter{
				Token:   paramToken,
				Name:    nil,
				Type:    typeExpr,
				IsLazy:  isLazy,
				ByRef:   byRef,
				IsConst: isConst,
			})
			cursor = p.cursor

			switch {
			case cursor.Current().Type == lexer.COMMA || cursor.Current().Type == lexer.SEMICOLON:
				if cursor.Peek(1).Type == lexer.RPAREN {
					cursor = cursor.Advance()
					p.cursor = cursor
					return params
				}
				cursor = cursor.Advance()
				p.cursor = cursor
				continue
			case cursor.Current().Type == lexer.RPAREN:
				p.cursor = cursor
				return params
			default:
				return params
			}
		}

		// Update cursor after type expression parsing
		cursor = p.cursor

		// Convert TypeExpression to TypeAnnotation
		var typeAnnotation *ast.TypeAnnotation
		switch te := typeExpr.(type) {
		case *ast.TypeAnnotation:
			typeAnnotation = te
		case *ast.FunctionPointerTypeNode:
			// For nested function pointers, use the string representation as type name
			typeAnnotation = &ast.TypeAnnotation{
				Token:      te.Token,
				Name:       te.String(),
				InlineType: te,
			}
		case *ast.ArrayTypeNode:
			// For array types, use string representation
			token := te.Token
			if token.Type == 0 || token.Literal == "" {
				token = lexer.Token{Type: lexer.ARRAY, Literal: "array", Pos: lexer.Position{}}
			}
			typeAnnotation = &ast.TypeAnnotation{
				Token:      token,
				Name:       te.String(),
				InlineType: te,
			}
		case *ast.SetTypeNode:
			// For set types, use string representation
			typeAnnotation = &ast.TypeAnnotation{
				Token:      te.Token,
				Name:       te.String(),
				InlineType: te,
			}
		default:
			p.addError("unsupported type expression in function pointer parameter", ErrInvalidType)
			return nil
		}

		// Create parameter with nil name (shorthand syntax)
		param := &ast.Parameter{
			Token:   typeAnnotation.Token,
			Name:    nil, // Shorthand syntax has no parameter names
			Type:    typeAnnotation,
			IsLazy:  isLazy,
			ByRef:   byRef,
			IsConst: isConst,
		}
		params = append(params, param)

		// Check what comes next
		if cursor.Peek(1).Type == lexer.COMMA {
			// More parameters in same group
			cursor = cursor.Advance() // move to comma
			cursor = cursor.Advance() // move past comma to next type
			p.cursor = cursor
			continue
		} else if cursor.Peek(1).Type == lexer.SEMICOLON {
			// Next parameter group
			cursor = cursor.Advance() // move to semicolon
			cursor = cursor.Advance() // move past semicolon to next type
			p.cursor = cursor
			continue
		} else if cursor.Peek(1).Type == lexer.RPAREN {
			// End of parameter list
			cursor = cursor.Advance() // move to RPAREN
			p.cursor = cursor
			break
		} else {
			p.addError("expected ',', ';', or ')' in function pointer parameter list", ErrUnexpectedToken)
			return nil
		}
	}

	return params
}
