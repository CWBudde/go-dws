package parser

import (
	"strconv"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Type expressions can be:
//   - Simple types: Integer, String, TMyType
//   - Function pointer types: function(x: Integer): String
//   - Procedure pointer types: procedure(msg: String)
//   - Array types: array of Integer
//   - Nested arrays: array of array of String
//   - Complex combinations: array of function(x: Integer): Boolean
//
// This unified parser enables inline type syntax in parameters and variables
// without requiring type aliases.
// parseTypeExpression parses a type expression, normalizing a failed parse to a
// true nil.
//
// Several type parsers return a concrete node pointer (*ast.FunctionPointerTypeNode,
// *ast.SetTypeNode, *ast.ClassOfTypeNode), so a nil one would otherwise arrive at
// callers as a typed nil that `== nil` does not catch — isInvalidTypeExpression
// below reads it as a perfectly good type. `array of function : procedure` did
// exactly that: the unsupported return type was reported, the nil element type was
// not recognised, and parseArrayType asked it for its End() position.
func (p *Parser) parseTypeExpression() ast.TypeExpression {
	typeExpr := p.parseTypeExpressionInner()
	if isNilTypeExpression(typeExpr) {
		return nil
	}
	return typeExpr
}

func (p *Parser) parseTypeExpressionInner() ast.TypeExpression {
	cursor := p.cursor
	builder := p.StartNode()
	currentToken := cursor.Current()
	strictPrefix := false

	if currentToken.Type == lexer.TYPE {
		strictPrefix = true
		cursor = cursor.Advance()
		p.cursor = cursor
		currentToken = cursor.Current()
	}

	switch currentToken.Type {
	case lexer.IDENT:
		if ident.Equal(currentToken.Literal, "reference") && p.peekTokenIs(lexer.TO) {
			return p.parseReferenceType()
		}
		if isKnownUnitPrefixName(currentToken.Literal) && cursor.Peek(1).Type == lexer.SEMICOLON {
			cursor = cursor.Advance()
			p.cursor = cursor
			p.addParserErrorAt(cursor.Current().Pos, cursor.Current().Length(), `Dot "." expected`, ErrUnexpectedToken)
			return invalidTypeExpression(currentToken, "qualified type name expected")
		}

		// Simple or qualified type identifier (supports nested types like TOuter.TInner)
		typeIdent, ok := p.parseQualifiedIdentifierAtCurrent()
		if typeIdent == nil {
			return invalidTypeExpression(currentToken, "type expected")
		}
		if !ok {
			return invalidTypeExpression(currentToken, "qualified type name incomplete")
		}
		typeAnnotation := &ast.TypeAnnotation{
			Token:  typeIdent.Token,
			Name:   typeIdent.Value,
			EndPos: typeIdent.End(),
			Strict: strictPrefix,
		}
		// ReadType saves the last consumed token before reading the name.
		// Capture the colon itself even when comments or newlines intervene.
		if cursor.index > 0 && cursor.tokens[cursor.index-1].Type == lexer.COLON {
			typeAnnotation.ColonPos = cursor.tokens[cursor.index-1].Pos
		}
		// Generic type arguments: TTest<Integer, String>
		if p.cursor.Peek(1).Type == lexer.LESS {
			args := p.parseTypeArguments(&typeAnnotation.EndPos)
			if args == nil {
				return invalidTypeExpression(currentToken, "invalid generic type arguments")
			}
			typeAnnotation.TypeArgs = args
			return typeAnnotation
		}
		result, _ := builder.Finish(typeAnnotation).(*ast.TypeAnnotation)
		return result

	case lexer.CONST:
		// Special case: "const" can be used as a type in "array of const"
		typeAnnotation := &ast.TypeAnnotation{
			Token:  currentToken,
			Name:   "const",
			Strict: strictPrefix,
		}
		// EndPos is after the const token
		result, _ := builder.Finish(typeAnnotation).(*ast.TypeAnnotation)
		return result

	case lexer.FUNCTION, lexer.PROCEDURE:
		// Inline function or procedure pointer type
		return p.parseFunctionPointerType()

	case lexer.ARRAY:
		// Array type: array of ElementType
		return p.parseArrayType()

	case lexer.RECORD:
		return p.parseInlineRecordType()

	case lexer.SET:
		// Set type: set of ElementType
		return p.parseSetType()

	case lexer.CLASS:
		// Metaclass type: class of ClassName
		return p.parseClassOfType()

	default:
		p.addTypeExpectedAt(currentToken)
		return &ast.InvalidTypeExpression{
			BaseNode: ast.BaseNode{
				Token: currentToken,
			},
			Reason: "type expected",
		}
	}
}

func isInvalidTypeExpression(typeExpr ast.TypeExpression) bool {
	if typeExpr == nil {
		return true
	}
	_, ok := typeExpr.(*ast.InvalidTypeExpression)
	return ok
}

func invalidTypeExpression(tok lexer.Token, reason string) *ast.InvalidTypeExpression {
	return &ast.InvalidTypeExpression{
		BaseNode: ast.BaseNode{
			Token: tok,
		},
		Reason: reason,
	}
}

func isTypeExpressionStartToken(t lexer.TokenType) bool {
	switch t {
	case lexer.IDENT, lexer.CONST, lexer.FUNCTION, lexer.PROCEDURE, lexer.ARRAY, lexer.RECORD, lexer.SET, lexer.CLASS:
		return true
	default:
		return false
	}
}

func isOpenArrayConstType(typeExpr ast.TypeExpression) bool {
	typeAnnotation, ok := typeExpr.(*ast.TypeAnnotation)
	return ok && ident.Equal(typeAnnotation.Name, "const")
}

func (p *Parser) recoverArrayType() {
	cursor := p.cursor

	for {
		nextToken := cursor.Peek(1)

		switch nextToken.Type {
		case lexer.OF:
			cursor = cursor.Advance()
			p.cursor = cursor

			if !isTypeExpressionStartToken(cursor.Peek(1).Type) {
				return
			}

			cursor = cursor.Advance()
			p.cursor = cursor
			_ = p.parseTypeExpression()
			return

		case lexer.SEMICOLON, lexer.EQ, lexer.ASSIGN, lexer.COMMA, lexer.RPAREN, lexer.EOF:
			return

		default:
			cursor = cursor.Advance()
			p.cursor = cursor
		}
	}
}

// parseTypeArguments parses a generic type-argument list `<T1, T2, ...>`, used
// in type references such as `TTest<Integer, String>`.
//
// PRE:  p.cursor.Peek(1) is LESS ('<').
// POST: p.cursor is at the closing GREATER ('>').
//
// Returns nil (and records an error) on malformed input. Adjacent closing
// brackets in nested generics (`TA<TB<Integer>>`) are handled by splitting the
// lexer's single `>>` shift token into two `>` closers.
func (p *Parser) parseTypeArguments(end *lexer.Position) []ast.TypeExpression {
	p.cursor = p.cursor.Advance() // move to '<'

	var args []ast.TypeExpression
	for {
		if !p.canStartTypeExpression(p.cursor.Peek(1).Type) {
			// "Type expected" at the token found. When that token closes the
			// list the list is simply empty (array1-2); otherwise the ">" it is
			// not is a compiler stop in a type reference (record_constraint1).
			p.addTypeExpectedAt(p.cursor.Peek(1))
			if p.cursor.Peek(1).Type == lexer.GREATER {
				p.cursor = p.cursor.Advance() // consume '>'
				return args
			}
			p.addExpectedStop(lexer.GREATER)
			return nil
		}
		separator := p.cursor.Current().Pos
		p.cursor = p.cursor.Advance() // move to first token of the type expression
		arg := p.parseTypeExpression()
		if arg == nil {
			return nil
		}
		if ref, ok := arg.(*ast.TypeAnnotation); ok {
			ref.ArgumentSeparator = separator
		}
		args = append(args, arg)

		switch p.cursor.Peek(1).Type {
		case lexer.COMMA:
			p.cursor = p.cursor.Advance() // consume ','
		case lexer.GREATER:
			p.cursor = p.cursor.Advance() // consume '>'
			*end = p.endPosFromToken(p.cursor.Current())
			return args
		case lexer.GREATER_GREATER:
			// `>>` closes this list and the enclosing one. Take the first '>' and
			// leave the second in the buffer for the caller; do not advance, so
			// the enclosing list sees it as its own closer.
			p.cursor.SplitGreaterGreater(1)
			*end = p.cursor.Peek(1).Pos
			return args
		default:
			p.addExpectedStop(lexer.GREATER)
			return nil
		}
	}
}

func (p *Parser) addPeekTokenError(message string, code string) {
	peekTok := p.cursor.Peek(1)
	err := NewParserError(
		peekTok.Pos,
		peekTok.Length(),
		message,
		code,
	)
	p.recordError(err)
}

// detectFunctionPointerFullSyntax determines if we have full syntax (with parameter names)
// or shorthand syntax (types only) WITHOUT advancing the parser state.
//
// Returns:
//   - true for full syntax: "x: Type" or "x, y: Type"
//   - false for shorthand: "Type" or "Type1, Type2"
func (p *Parser) detectFunctionPointerFullSyntax() bool {
	// Use Peek() to look ahead through tokens
	// Peek(0) gives the token after peekToken
	// Scan through tokens looking for COLON, SEMICOLON, or RPAREN
	// If we find COLON before SEMICOLON/RPAREN, it's full syntax

	peekIndex := 0
	for {
		tok := p.peek(peekIndex)

		switch tok.Type {
		case lexer.COLON:
			// Found colon - this is full syntax
			return true
		case lexer.SEMICOLON, lexer.RPAREN, lexer.EOF:
			// Reached end without finding colon - this is shorthand
			return false
		case lexer.IDENT, lexer.COMMA:
			// Keep scanning
			peekIndex++
			continue
		default:
			// If we hit a type keyword or other token, likely shorthand
			// But keep scanning to be safe
			peekIndex++
			continue
		}
	}
}

// Syntax:
//
//	function(param1: Type1, param2: Type2, ...): ReturnType
//	procedure(param1: Type1, param2: Type2, ...)
//	function(...): ReturnType of object
//	procedure(...) of object
func (p *Parser) parseFunctionPointerType() *ast.FunctionPointerTypeNode {
	cursor := p.cursor
	builder := p.StartNode()

	// Current token is FUNCTION or PROCEDURE
	funcOrProcToken := cursor.Current()
	isFunction := funcOrProcToken.Type == lexer.FUNCTION

	// Create the function pointer type node
	funcPtrType := &ast.FunctionPointerTypeNode{
		Token:      funcOrProcToken,
		Parameters: []*ast.Parameter{},
		OfObject:   false,
	}

	// Check if parameter list is present
	nextToken := cursor.Peek(1)
	hasParentheses := nextToken.Type == lexer.LPAREN

	// Track the token for EndPos calculation
	var endToken lexer.Token

	if hasParentheses {
		// Parameter list present with parentheses
		cursor = cursor.Advance() // move to LPAREN
		p.cursor = cursor

		// Check if there are parameters (not just empty parens)
		if cursor.Peek(1).Type != lexer.RPAREN {
			// Detect syntax type using lookahead
			isFullSyntax := p.detectFunctionPointerFullSyntax()

			// Advance to first parameter/type token
			cursor = cursor.Advance()
			p.cursor = cursor

			if isFullSyntax {
				// Full syntax with parameter names
				funcPtrType.Parameters = p.parseParameterListAtToken(nil)
			} else {
				// Shorthand syntax with only types
				funcPtrType.Parameters = p.parseTypeOnlyParameterListAtToken()
			}

			if funcPtrType.Parameters == nil {
				return nil
			}

			// Update cursor after parameter parsing
			cursor = p.cursor
		} else {
			// Empty parameter list
			cursor = cursor.Advance() // move to RPAREN
			p.cursor = cursor
		}

		// Expect closing parenthesis
		if cursor.Current().Type != lexer.RPAREN {
			p.addExpectedStop(lexer.RPAREN)
			return nil
		}

		// Save RPAREN token for EndPos calculation
		endToken = cursor.Current()
	} else {
		// No parentheses - parameterless function/procedure pointer
		// Current token is still FUNCTION or PROCEDURE
		// Save the function/procedure token for EndPos
		endToken = funcOrProcToken
	}

	if isFunction || cursor.Peek(1).Type == lexer.COLON {
		// Expect colon and return type
		if cursor.Peek(1).Type != lexer.COLON {
			p.addExpected(lexer.COLON)
			return nil
		}
		cursor = cursor.Advance() // move to COLON
		p.cursor = cursor

		p.checkResultColon(funcOrProcToken.Type, cursor.Current())

		// Parse return type (can be any type expression)
		cursor = cursor.Advance() // move to return type
		p.cursor = cursor

		returnTypeExpr := p.parseTypeExpression()
		if returnTypeExpr == nil {
			return nil
		}

		// Retain nested callable types as return type expressions.
		switch rt := returnTypeExpr.(type) {
		case *ast.TypeAnnotation:
			funcPtrType.ReturnType = rt
		case *ast.FunctionPointerTypeNode:
			funcPtrType.ReturnType = rt
		default:
			p.addError("complex return types not yet supported in function pointers", ErrInvalidType)
			return nil
		}

		// Update cursor after type expression parsing
		cursor = p.cursor
	}

	// Callable type nodes store EndPos directly rather than embedding BaseNode.
	funcPtrType.EndPos = p.endPosFromToken(cursor.Current())

	switch {
	case p.peekTokenIs(lexer.OF):
		p.parseOfObject(funcPtrType)
		builder.Finish(funcPtrType)
	case funcPtrType.ReturnType != nil:
		builder.FinishWithNode(funcPtrType, funcPtrType.ReturnType)
	default:
		builder.FinishWithToken(funcPtrType, endToken)
	}
	return funcPtrType
}

// parseOfObject handles the suffix of both inline and declared signatures.
func (p *Parser) parseOfObject(node *ast.FunctionPointerTypeNode) {
	p.nextToken()
	if !p.peekTokenIs(lexer.OBJECT) {
		found := p.foundToken()
		p.addParserErrorAt(found.Pos, found.Length(), "OF OBJECT expected", ErrUnexpectedToken)
		return
	}
	p.nextToken()
	node.OfObject = true
	node.OfObjectPos = p.cursor.Current().Pos
	node.EndPos = p.endPosFromToken(p.cursor.Current())
}

// parseReferenceType reads the contextual reference prefix without reserving
// the identifier in expressions. The signature still owns its nested types.
func (p *Parser) parseReferenceType() *ast.FunctionPointerTypeNode {
	var to lexer.Position
	if p.peekTokenIs(lexer.TO) {
		p.nextToken()
		to = p.cursor.Current().Pos
	} else {
		p.addExpected(lexer.TO)
	}
	if !p.peekTokenIs(lexer.FUNCTION) && !p.peekTokenIs(lexer.PROCEDURE) {
		found := p.foundToken()
		p.addParserErrorAt(found.Pos, found.Length(), "PROCEDURE or FUNCTION expected", ErrUnexpectedToken)
		p.addParserErrorAt(found.Pos, found.Length(), "Function type expected", ErrUnexpectedToken)
		return nil
	}
	p.nextToken()
	node := p.parseFunctionPointerType()
	if node != nil {
		node.ReferenceToPos = to
	}
	return node
}

// A dimension uses either a range or a bounded index type. In a list,
// separator records the range operator or the delimiter after a type.
type dimensionPair struct {
	low, high            ast.Expression
	indexType            ast.TypeExpression
	delimiter, separator lexer.Position
}

// Supports both dynamic and static arrays:
//   - Dynamic: array of ElementType
//   - Static: array[low..high] of ElementType
//   - Multidimensional: array[0..1, 0..2] of Integer
//
// Multi-dimensional arrays are desugared into nested array types:
//
//	array[0..1, 0..2] of Integer → array[0..1] of array[0..2] of Integer
func (p *Parser) parseArrayType() ast.TypeExpression {
	cursor := p.cursor
	builder := p.StartNode()

	// Current token is ARRAY
	arrayToken := cursor.Current()

	// Collect all dimensions (comma-separated)
	var dimensions []dimensionPair
	var indexType ast.TypeExpression

	if cursor.Peek(1).Type == lexer.LBRACK {
		cursor = cursor.Advance() // move to '['
		p.cursor = cursor

		delimiter := cursor.Current().Pos
		cursor = cursor.Advance() // first dimension
		p.cursor = cursor
		if cursor.Current().Type == lexer.IDENT && cursor.Peek(1).Type == lexer.RBRACK {
			// A lone type may also name an associative key.
			indexType = p.arrayIndexType()
		} else {
			dimensions = p.parseArrayBoundsFromCurrent(delimiter)
			if dimensions == nil {
				return nil
			}
			if p.stopped() {
				return p.partialArrayType(arrayToken, dimensions, nil)
			}
			cursor = p.cursor
			if cursor.Peek(1).Type != lexer.RBRACK {
				err := NewStructuredError(ErrKindMissing).
					WithCode(ErrMissingRBracket).
					WithMessage(`"]" expected`).
					WithPosition(cursor.Peek(1).Pos, cursor.Peek(1).Length()).
					WithExpected(lexer.RBRACK).
					WithActual(cursor.Peek(1).Type, cursor.Peek(1).Literal).
					WithSuggestion("add ']' to close the array bounds").
					WithParsePhase("array type bounds").
					Build()
				p.addStructuredError(err)
				p.recoverArrayType()
				return p.partialArrayType(arrayToken, dimensions, nil)
			}
		}
		cursor = cursor.Advance() // move to ']'
		p.cursor = cursor
	}

	// Expect 'of' keyword
	if cursor.Peek(1).Type != lexer.OF {
		// Use structured error for missing 'of'
		err := NewStructuredError(ErrKindMissing).
			WithCode(ErrMissingOf).
			WithMessage("OF expected").
			WithPosition(cursor.Peek(1).Pos, cursor.Peek(1).Length()).
			WithExpected(lexer.OF).
			WithActual(cursor.Peek(1).Type, cursor.Peek(1).Literal).
			WithSuggestion("add 'of' keyword after 'array' or 'array[bounds]'").
			WithNote("DWScript array types use syntax: array [bounds] of ElementType").
			WithParsePhase("array type").
			Build()
		p.addStructuredError(err)
		p.recoverArrayType()
		return p.partialArrayType(arrayToken, dimensions, indexType)
	}
	cursor = cursor.Advance() // move to OF
	p.cursor = cursor

	// Parse element type
	cursor = cursor.Advance() // move to element type
	p.cursor = cursor

	if !isTypeExpressionStartToken(cursor.Current().Type) {
		err := NewStructuredError(ErrKindInvalid).
			WithCode(ErrExpectedType).
			WithMessage("expected type expression after 'array of'").
			WithPosition(cursor.Current().Pos, cursor.Current().Length()).
			WithExpectedString("type name").
			WithSuggestion("specify the element type, like 'Integer' or 'String'").
			WithParsePhase("array element type").
			Build()
		p.addStructuredError(err)
		return p.partialArrayType(arrayToken, dimensions, indexType)
	}

	errorCount := len(p.errors)
	elementType := p.parseTypeExpression()
	if isInvalidTypeExpression(elementType) {
		if len(p.errors) == errorCount {
			err := NewStructuredError(ErrKindInvalid).
				WithCode(ErrExpectedType).
				WithMessage("expected type expression after 'array of'").
				WithPosition(cursor.Current().Pos, cursor.Current().Length()).
				WithExpectedString("type name").
				WithSuggestion("specify the element type, like 'Integer' or 'String'").
				WithParsePhase("array element type").
				Build()
			p.addStructuredError(err)
		}
		return p.partialArrayType(arrayToken, dimensions, indexType)
	}

	if len(dimensions) > 0 && isOpenArrayConstType(elementType) {
		err := NewStructuredError(ErrKindInvalid).
			WithCode(ErrInvalidType).
			WithMessage("No indices expected for open array").
			WithPosition(elementType.Pos(), elementType.End().Column-elementType.Pos().Column).
			WithParsePhase("array type").
			Build()
		p.addStructuredError(err)
		return invalidTypeExpression(arrayToken, "invalid open array type")
	}

	// If enum-indexed array, return with IndexType
	if indexType != nil {
		arrayNode := &ast.ArrayTypeNode{
			Token:       arrayToken,
			ElementType: elementType,
			IndexType:   indexType,
			LowBound:    nil,
			HighBound:   nil,
		}
		// EndPos is after element type
		result, _ := builder.FinishWithNode(arrayNode, elementType).(*ast.ArrayTypeNode)
		return result
	}

	// If no dimensions, return simple dynamic array
	if len(dimensions) == 0 {
		arrayNode := &ast.ArrayTypeNode{
			Token:       arrayToken,
			ElementType: elementType,
			LowBound:    nil,
			HighBound:   nil,
		}
		// EndPos is after element type
		result, _ := builder.FinishWithNode(arrayNode, elementType).(*ast.ArrayTypeNode)
		return result
	}

	// Build nested array types from innermost to outermost
	// This desugars: array[0..1, 0..2] of Integer
	//           into: array[0..1] of (array[0..2] of Integer)
	result := elementType
	for i := len(dimensions) - 1; i >= 0; i-- {
		dimBuilder := p.StartNode()
		arrayNode := dimensions[i].arrayNode(arrayToken, result)
		// EndPos is after the element type (which could be nested)
		result = dimBuilder.FinishWithNode(arrayNode, result).(*ast.ArrayTypeNode)
	}

	return result.(*ast.ArrayTypeNode)
}

// partialArrayType preserves bounds parsed before a malformed delimiter. Semantic
// analysis can then report errors in those expressions without resolving a
// fabricated element type or producing follow-up declaration errors.
func (p *Parser) partialArrayType(tok lexer.Token, dimensions []dimensionPair, indexType ast.TypeExpression) ast.TypeExpression {
	var result ast.TypeExpression = invalidTypeExpression(tok, "invalid array type")
	for i := len(dimensions) - 1; i >= 0; i-- {
		node := dimensions[i].arrayNode(tok, result)
		node.EndPos = p.cursor.Current().Pos
		result = node
	}
	if len(dimensions) == 0 && indexType != nil {
		result = &ast.ArrayTypeNode{Token: tok, ElementType: result, IndexType: indexType}
	}
	return result
}

// parseInt parses a string as an integer.
// Helper function for parsing array bounds.
func parseInt(s string) (int, error) {
	val, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, err
	}
	return int(val), nil
}

// parseArrayBound parses an array bound expression (integer literals,
// identifiers, or constant expressions like size - 1).
func (p *Parser) parseArrayBound() ast.Expression {
	// Parse as a general expression
	// This handles:
	// - Integer literals: 10
	// - Unary expressions: -5
	// - Identifiers: size
	// - Binary expressions: size - 1
	return p.parseExpression(LOWEST)
}

func (dim dimensionPair) arrayNode(tok lexer.Token, element ast.TypeExpression) *ast.ArrayTypeNode {
	node := &ast.ArrayTypeNode{Token: tok, ElementType: element}
	if dim.indexType != nil {
		node.IndexType = dim.indexType
		node.IndexDelimiter = dim.separator
	} else {
		node.LowBound, node.HighBound = dim.low, dim.high
		node.LowBoundDelimiter = dim.delimiter
		node.HighBoundSeparator = dim.separator
	}
	return node
}

func (p *Parser) arrayIndexType() ast.TypeExpression {
	tok := p.cursor.Current()
	index := &ast.TypeAnnotation{Token: tok, Name: tok.Literal}
	p.StartNode().Finish(index)
	return index
}

// parseArrayBoundsFromCurrent starts at the first bound. A type name may
// occupy a whole dimension alongside ranges in the same bracket pair.
func (p *Parser) parseArrayBoundsFromCurrent(delimiter lexer.Position) []dimensionPair {
	var dimensions []dimensionPair
	for {
		next := p.cursor.Peek(1)
		if p.cursor.Current().Type == lexer.IDENT && (next.Type == lexer.COMMA || next.Type == lexer.RBRACK) {
			dimensions = append(dimensions, dimensionPair{indexType: p.arrayIndexType(), separator: next.Pos})
		} else {
			low := p.parseArrayBound()
			if isInvalidExpression(low) {
				p.addError("invalid array lower bound expression", ErrInvalidExpression)
				return nil
			}
			if !p.peekTokenIs(lexer.DOTDOT) {
				p.addPeekTokenError(`".." expected`, ErrUnexpectedToken)
				return append(dimensions, dimensionPair{
					low: low, delimiter: delimiter,
					high: &ast.InvalidExpression{
						Reason:   "missing upper array bound",
						BaseNode: ast.BaseNode{Token: p.cursor.Peek(1)},
					},
				})
			}
			p.nextToken()
			separator := p.cursor.Current().Pos
			p.nextToken()
			high := p.parseArrayBound()
			if isInvalidExpression(high) {
				p.addError("invalid array upper bound expression", ErrInvalidExpression)
				return nil
			}
			dimensions = append(dimensions, dimensionPair{low: low, high: high, delimiter: delimiter, separator: separator})
		}
		if !p.peekTokenIs(lexer.COMMA) {
			return dimensions
		}
		p.nextToken()
		delimiter = p.cursor.Current().Pos
		p.nextToken()
		if p.cursor.Current().Type == lexer.RBRACK {
			p.noPrefixParseFnError(p.cursor.Current())
			return dimensions
		}
	}
}

// Syntax: class of ClassName
// Examples: class of TMyClass, class of TObject
func (p *Parser) parseClassOfType() *ast.ClassOfTypeNode {
	cursor := p.cursor
	builder := p.StartNode()

	classToken := cursor.Current() // The 'class' token

	// Expect 'of' keyword. Without it "class" is no type here: upstream reports
	// "Type expected" at the token after it (class_type).
	if cursor.Peek(1).Type != lexer.OF {
		p.addTypeExpectedAt(cursor.Peek(1))
		return nil
	}
	cursor = cursor.Advance() // move to OF
	p.cursor = cursor

	// Parse class type (typically a simple identifier like TMyClass)
	cursor = cursor.Advance() // move to class type
	p.cursor = cursor

	classType := p.parseTypeExpression()
	if isInvalidTypeExpression(classType) {
		p.addError("expected class type after 'class of'", ErrExpectedType)
		return nil
	}

	classOfNode := &ast.ClassOfTypeNode{
		Token:     classToken,
		ClassType: classType,
	}

	// EndPos is after the class type
	result, _ := builder.FinishWithNode(classOfNode, classType).(*ast.ClassOfTypeNode)
	return result
}
