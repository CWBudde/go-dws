package parser

import (
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
	pkgident "github.com/cwbudde/go-dws/pkg/ident"
)

// addAutoPropertyBackingField synthesizes the private backing field for a
// field-less (auto) property such as `property Alpha: Integer;`. The parser has
// already pointed the property's read/write specifiers at `F<Name>`; here we add
// the matching `F<Name>` field so the analyzer and runtime have real storage.
// The field is private so it is excluded from JSON serialization (only the
// property key is emitted). A class property backs onto a class var.
func (p *Parser) addAutoPropertyBackingField(classDecl *ast.ClassDecl, property *ast.PropertyDecl) {
	if property == nil || !property.IsAutoProperty || property.Name == nil || property.Type == nil {
		return
	}
	backingName := "F" + property.Name.Value
	// Do not duplicate a field the user declared explicitly. Match on storage
	// kind too: an instance property backs onto an instance field and a class
	// property onto a class var, so an existing F<Name> of the *opposite* kind
	// must not suppress the backing member this property actually needs.
	for _, f := range classDecl.Fields {
		if f != nil && f.Name != nil &&
			f.IsClassVar == property.IsClassProperty &&
			pkgident.Equal(f.Name.Value, backingName) {
			return
		}
	}
	field := &ast.FieldDecl{
		Name: &ast.Identifier{
			BaseNode: ast.BaseNode{Token: property.Name.Token},
			Value:    backingName,
		},
		Type:       property.Type,
		Visibility: ast.VisibilityPrivate,
		IsClassVar: property.IsClassProperty,
	}
	field.Token = property.Name.Token
	classDecl.Fields = append(classDecl.Fields, field)
}

// Syntax: type ClassName = class(Parent) ... end;
//

// Syntax: type ClassName = class(Parent)
//
//	  private
//	    field1: Type;
//	  protected
//	    field2: Type;
//	  public
//	    field3: Type;
//	end;
//
// PRE: cursor is CLASS or TYPE; peekToken is class name IDENT
// POST: cursor is END
func (p *Parser) parseClassDeclaration() *ast.ClassDecl {
	cursor := p.cursor

	// Expect class name identifier
	if cursor.Peek(1).Type != lexer.IDENT {
		p.addExpected(lexer.IDENT)
		return nil
	}
	cursor = cursor.Advance() // move to IDENT
	p.cursor = cursor

	nameIdent := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
		Value: cursor.Current().Literal,
	}

	// Expect '='
	if cursor.Peek(1).Type != lexer.EQ {
		p.addExpected(lexer.EQ)
		return nil
	}
	cursor = cursor.Advance() // move to EQ
	p.cursor = cursor

	// Expect 'class' keyword
	if cursor.Peek(1).Type != lexer.CLASS {
		p.addError("expected 'class' keyword", ErrUnexpectedToken)
		return nil
	}
	cursor = cursor.Advance() // move to CLASS
	p.cursor = cursor

	return p.parseClassDeclarationBody(nameIdent)
}

// Can be called multiple times for syntax like: class abstract(TParent)
// Only updates classDecl if not already set to avoid overwriting previous parse
//

// Can be called multiple times for syntax like: class abstract(TParent)
// Only updates classDecl if not already set to avoid overwriting previous parse
// PRE: cursor is token before parent list (CLASS, ABSTRACT, or EXTERNAL)
// POST: cursor is RPAREN if parentheses present; otherwise unchanged
func (p *Parser) parseClassParentAndInterfaces(classDecl *ast.ClassDecl) {
	cursor := p.cursor
	// This helper is revisited after modifiers. Preserve the opening parenthesis
	// once ancestry was parsed; otherwise advance the hint anchor past modifiers.
	if classDecl.Parent == nil && len(classDecl.Interfaces) == 0 {
		classDecl.ModifierEndPos = cursor.Current().Pos
		classDecl.PartialHintPos = cursor.Peek(1).Pos
	}

	if cursor.Peek(1).Type != lexer.LPAREN {
		return
	}

	cursor = cursor.Advance() // move to '('
	p.cursor = cursor

	// Parse comma-separated list of parent/interfaces
	identifiers := []*ast.Identifier{}
	defer func() {
		// Every completed entry was checked upstream before the closer was
		// read. Preserve that prefix even when the list ends at a stop.
		classDecl.AncestryTruncated = p.stopped()
		if len(identifiers) == 0 {
			return
		}
		firstIdent := identifiers[0]
		firstChar := firstIdent.Value[0]
		// Let semantic lookup distinguish qualified classes from interfaces.
		if !strings.Contains(firstIdent.Value, ".") && (isBuiltinClass(firstIdent.Value) || firstChar == 'T' || firstChar == 't') {
			if classDecl.Parent == nil {
				classDecl.Parent = firstIdent
			}
			classDecl.Interfaces = append(classDecl.Interfaces, identifiers[1:]...)
		} else {
			classDecl.Interfaces = append(classDecl.Interfaces, identifiers...)
		}
	}()

	for {
		if cursor.Peek(1).Type != lexer.IDENT {
			// Upstream reports the missing name, skips the offending token and
			// then wants the closing parenthesis, a compiler stop (class_error2/3).
			p.addExpected(lexer.IDENT)
			if cursor.Peek(1).Type != lexer.EOF {
				cursor = cursor.Advance()
				p.cursor = cursor
			}
			if cursor.Peek(1).Type != lexer.RPAREN {
				p.addExpectedStop(lexer.RPAREN)
				return
			}
			cursor = cursor.Advance() // move to ')'
			p.cursor = cursor
			break
		}
		cursor = cursor.Advance() // move to IDENT
		p.cursor = cursor

		entry, ok := p.parseQualifiedIdentifierAtCurrent()
		if !ok {
			return
		}
		cursor = p.cursor

		// Generic instantiation in the inheritance list: class (ITest<Integer>).
		// Value stays the base name; the monomorphizer replaces it with the
		// mangled specialization name and clears TypeArgs.
		if cursor.Peek(1).Type == lexer.LESS {
			p.cursor = cursor
			args := p.parseTypeArguments(&entry.EndPos)
			if args == nil {
				return // parseTypeArguments already recorded the error
			}
			entry.TypeArgs = args
			cursor = p.cursor
		}

		identifiers = append(identifiers, entry)

		// Check for comma (more items) or closing paren
		nextTok := cursor.Peek(1)
		if nextTok.Type == lexer.COMMA {
			cursor = cursor.Advance() // move to comma
			p.cursor = cursor
			continue
		} else if nextTok.Type == lexer.RPAREN {
			cursor = cursor.Advance() // move to ')'
			p.cursor = cursor
			break
		} else {
			// Anchored at the ancestor's name, the hot position DWScript took
			// before reading it (class_error4, partial_declaration3).
			p.addExpectedStopAt(entry.Token, lexer.RPAREN)
			return
		}
	}

	classDecl.AncestryEndPos = cursor.Current().Pos
}

// isBuiltinClass checks if a class name is a built-in class that doesn't follow
// the 'T' prefix convention. These classes need special handling in parent/interface
// disambiguation since they don't start with 'T' but are parent classes, not interfaces.
func isBuiltinClass(name string) bool {
	builtinClasses := []string{
		"Exception",     // Base exception class
		"EConvertError", // Standard exception types
		"ERangeError",
		"EDivByZero",
		"EAssertionFailed",
		"EInvalidOp",
	}

	for _, builtin := range builtinClasses {
		if name == builtin {
			return true
		}
	}
	return false
}

// Called after 'type Name = class' has already been parsed.
//

// Called after 'type Name = class' has already been parsed.
// Current token should be 'class'.
// PRE: cursor is CLASS
// POST: cursor is END
// handleVisibilityKeyword checks for and handles visibility section keywords, returning true if one was found.
func (p *Parser) handleVisibilityKeyword(
	cursor *TokenCursor, currentVisibility *ast.Visibility, classDecl *ast.ClassDecl,
) bool {
	switch cursor.Current().Type {
	case lexer.PRIVATE:
		*currentVisibility = ast.VisibilityPrivate
	case lexer.PROTECTED:
		*currentVisibility = ast.VisibilityProtected
	case lexer.PUBLIC, lexer.PUBLISHED:
		// `published` behaves like `public` for member access; it stays a
		// distinct specifier only for the redundant-section hint.
		*currentVisibility = ast.VisibilityPublic
	default:
		return false
	}

	if classDecl != nil {
		classDecl.VisibilitySections = append(classDecl.VisibilitySections,
			ast.RecordVisibilitySection{
				Specifier: pkgident.Normalize(cursor.Current().Literal),
				Pos:       cursor.Current().Pos,
			})
	}
	return true
}

// parseClassMethod keeps the abstract shorthand used by explicit abstract
// classes. Otherwise a misplaced directive leaves an ordinary method that
// still needs an implementation.
func (p *Parser) parseClassMethod(owner *ast.ClassDecl) *ast.FunctionDecl {
	method := p.parseFunctionDeclarationInContext(memberRoutineDeclaration, owner.Name)
	if method != nil && method.IsAbstract && !method.IsVirtual && !owner.IsAbstract {
		p.addParserErrorAt(method.AbstractPos, len("abstract"), `"abstract" is only valid for virtual methods`, ErrInvalidSyntax)
		method.IsAbstract = false
	}
	return method
}

// parseClassLevelMember parses class-level members (class var/const/property/method/operator).
func (p *Parser) parseClassLevelMember(cursor *TokenCursor, classDecl *ast.ClassDecl, currentVisibility ast.Visibility, attributes []ast.Expression) *TokenCursor {
	// Operators can be introduced by either "operator" or "class operator".
	classToken := cursor.Current()
	if classToken.Type == lexer.CLASS {
		cursor = cursor.Advance()
		p.cursor = cursor
	}

	if cursor.Current().Type == lexer.VAR {
		// Class variable: class var FieldName: Type;
		cursor = cursor.Advance() // move past 'var'
		p.cursor = cursor
		fields := p.parseFieldDeclarations(currentVisibility)
		for _, field := range fields {
			if field != nil {
				field.Name.Attributes = attributes
				field.IsClassVar = true // Mark as class variable
				classDecl.Fields = append(classDecl.Fields, field)
			}
		}
	} else if cursor.Current().Type == lexer.CONST {
		// Class constant: class const Name = Value;
		cursor = cursor.Advance() // move past 'const'
		p.cursor = cursor
		constant := p.parseClassConstantDeclaration(currentVisibility, true)
		if constant != nil {
			classDecl.Constants = append(classDecl.Constants, constant)
		}
	} else if cursor.Current().Type == lexer.PROPERTY {
		// Class property: class property Name: Type read GetName write SetName;
		property := p.parseClassProperty(classDecl)
		if property != nil {
			property.Name.Attributes = attributes
			property.Visibility = currentVisibility
			property.IsClassProperty = true // Mark as class property
			classDecl.Properties = append(classDecl.Properties, property)
			p.addAutoPropertyBackingField(classDecl, property)
		}
	} else if cursor.Current().Type == lexer.OPERATOR {
		operator := p.parseClassOperatorDeclaration(classToken, currentVisibility)
		if operator != nil {
			classDecl.Operators = append(classDecl.Operators, operator)
		}
	} else if cursor.Current().Type == lexer.FUNCTION || cursor.Current().Type == lexer.PROCEDURE || cursor.Current().Type == lexer.METHOD {
		// Class method: class function/procedure/method ...
		method := p.parseClassMethod(classDecl)
		if method != nil {
			method.IsClassMethod = true // Mark as class method
			method.Name.Attributes = attributes
			method.Visibility = currentVisibility
			classDecl.Methods = append(classDecl.Methods, method)
		}
	} else {
		p.addProcedureOrFunctionStop(cursor.Current())
	}

	return p.cursor
}

// parseInstanceLevelMember parses instance-level members (regular fields, methods, properties, etc.).
func (p *Parser) parseInstanceLevelMember(cursor *TokenCursor, classDecl *ast.ClassDecl, currentVisibility ast.Visibility, attributes []ast.Expression) *TokenCursor {
	currentType := cursor.Current().Type
	if classDecl.IsAnonymous && (currentType == lexer.STRING || currentType == lexer.IDENT && cursor.Peek(1).Type == lexer.EQ) {
		field := p.parseBrowserInitializer()
		if field != nil {
			decl := fieldsFromNames([]*ast.Identifier{field.Name}, field.Type, field.Value, currentVisibility, p.foundToken().Pos)[0]
			decl.ExternalName = field.ExternalName
			classDecl.Fields = append(classDecl.Fields, decl)
		}
		return p.cursor
	}

	switch currentType {
	case lexer.CONST:
		// Regular class constant: const Name = Value;
		cursor = cursor.Advance() // move past 'const'
		p.cursor = cursor
		constant := p.parseClassConstantDeclaration(currentVisibility, false)
		if constant != nil {
			classDecl.Constants = append(classDecl.Constants, constant)
		}

	case lexer.FUNCTION, lexer.PROCEDURE, lexer.METHOD:
		// Regular instance method declaration
		method := p.parseClassMethod(classDecl)
		if method != nil {
			method.Name.Attributes = attributes
			method.Visibility = currentVisibility
			classDecl.Methods = append(classDecl.Methods, method)
		}

	case lexer.CONSTRUCTOR:
		// Constructor declaration
		method := p.parseClassMethod(classDecl)
		if method != nil {
			method.IsConstructor = true
			method.Name.Attributes = attributes
			method.Visibility = currentVisibility
			classDecl.Methods = append(classDecl.Methods, method)
		}

	case lexer.DESTRUCTOR:
		// Destructor declaration
		method := p.parseClassMethod(classDecl)
		if method != nil {
			method.IsDestructor = true
			method.Name.Attributes = attributes
			method.Visibility = currentVisibility
			classDecl.Methods = append(classDecl.Methods, method)
		}

	case lexer.PROPERTY:
		// Property declaration
		property := p.parseClassProperty(classDecl)
		if property != nil {
			property.Name.Attributes = attributes
			property.Visibility = currentVisibility
			classDecl.Properties = append(classDecl.Properties, property)
			p.addAutoPropertyBackingField(classDecl, property)
		}

	case lexer.INVARIANTS:
		// ReadClassDecl treats Invariants as a field name. Preserve the
		// parser-only clause when the next token starts its condition.
		p.cursor = cursor
		switch cursor.Peek(1).Type {
		case lexer.COLON, lexer.COMMA, lexer.ASSIGN, lexer.EQ:
			p.parseInstanceFields(classDecl, currentVisibility, attributes)
			return p.cursor
		}
		if classDecl.Invariants != nil {
			p.addError("class already has invariants defined", ErrInvalidSyntax)
		} else {
			classDecl.Invariants = p.parseInvariantClause()
		}

	case lexer.IDENT:
		// Check if this is a field declaration or an error
		nextType := cursor.Peek(1).Type
		switch nextType {
		case lexer.EQ:
			if cursor.Peek(2).Type == lexer.CLASS {
				// Without "type", ReadFieldsDecl reads an anonymous class
				// initializer. Consume its body so the outer member loop
				// resumes after the inner end, even when closures are disabled.
				p.cursor = cursor.AdvanceN(2)
				p.addError("Anonymous class not allowed by compiler options", ErrInvalidExpression)
				body := p.parseClassDeclarationBody(&ast.Identifier{})
				if body != nil && !body.IsForward && !p.stopped() {
					p.addError("Constant expression expected", ErrInvalidExpression)
				}
				return p.cursor
			}
			// Bare "Name = Value;" declares a class constant, same as
			// "const Name = Value;" (DWScript semantics). Field initializers
			// use ":=" instead.
			constant := p.parseClassConstantDeclaration(currentVisibility, false)
			if constant != nil {
				classDecl.Constants = append(classDecl.Constants, constant)
			}
		case lexer.COLON, lexer.COMMA, lexer.ASSIGN:
			p.parseInstanceFields(classDecl, currentVisibility, attributes)
		default:
			// Unexpected identifier in class body - likely a field missing its type declaration
			p.addExpected(lexer.COLON)
		}

	case lexer.DOTDOT:
		// ReadNameList uses the tokenizer's hot position. DWScript's
		// caDotDot anchors the range token at its second dot.
		pos := cursor.Current().Pos
		pos.Column++
		pos.Offset++
		p.addExpectedStopAt(lexer.NewToken(lexer.DOT, ".", pos), lexer.IDENT)

	default:
		// ReadFieldsDecl enters ReadNameList for other member starts. A token
		// that cannot name a field stops compilation instead of being skipped.
		p.addExpectedStopCurrent(lexer.IDENT)
	}

	return p.cursor
}

func (p *Parser) parseInstanceFields(decl *ast.ClassDecl, visibility ast.Visibility, attributes []ast.Expression) {
	fields := p.parseFieldDeclarations(visibility)
	if fields != nil && p.curTokenIs(lexer.SEMICOLON) {
		p.parseClassFieldQualifiers(fields)
	}
	for _, field := range fields {
		if field != nil {
			field.Name.Attributes = attributes
			decl.Fields = append(decl.Fields, field)
		}
	}
}

// parseClassFieldQualifiers owns the directives after a successfully terminated
// class instance field. Shared helper/class-var readers have separate grammar.
func (p *Parser) parseClassFieldQualifiers(fields []*ast.FieldDecl) {
	if p.peekTokenIs(lexer.EXTERNAL) {
		p.nextToken()
		if p.peekTokenIs(lexer.STRING) {
			p.nextToken()
			if p.filterScript {
				for _, field := range fields {
					field.ExternalName = p.cursor.Current().Literal
				}
			}
		} else {
			anchor := p.foundToken()
			p.recordError(NewParserError(anchor.Pos, anchor.Length(), "String expected", ErrUnexpectedToken))
		}
		p.expectPeek(lexer.SEMICOLON)
	}
	// Without its following semicolon, readonly can be a member name.
	if p.peekTokenIs(lexer.READONLY) && p.cursor.Peek(2).Type == lexer.SEMICOLON {
		p.cursor = p.cursor.AdvanceN(2)
		for _, field := range fields {
			if field != nil {
				field.ReadOnly = true
			}
		}
	}
}

func (p *Parser) parseClassDeclarationBody(nameIdent *ast.Identifier) *ast.ClassDecl {
	return p.classBody(nameIdent, false)
}

func (p *Parser) classBody(nameIdent *ast.Identifier, anonymous bool) *ast.ClassDecl {
	builder := p.StartNode()
	cursor := p.cursor

	classDecl := &ast.ClassDecl{
		IsAnonymous: anonymous,
		BaseNode:    ast.BaseNode{Token: cursor.Current()}, // 'class' token
		Name:        nameIdent,
		NestedTypes: []ast.Statement{},
	}

	p.classModifiers(classDecl)
	if p.stopped() {
		builder.Finish(classDecl)
		return classDecl
	}

	// A CodeDOM fragment can stop after the class header, including the
	// parent list. Once a member starts, the closing END is required.
	if p.peekTokenIs(lexer.SEMICOLON) || (p.outline && p.peekTokenIs(lexer.EOF)) {
		if p.peekTokenIs(lexer.SEMICOLON) {
			p.nextToken()
		}
		classDecl.CompletionPos = p.cursor.Current().Pos
		p.parseClassDeprecatedDirective(classDecl)
		// A bare "class;" with no parent/interfaces is a forward declaration whose
		// full definition appears later. "class(TParent);" is instead a complete
		// empty subclass, so it must not be treated as forward.
		if classDecl.Parent == nil && len(classDecl.Interfaces) == 0 {
			classDecl.IsForward = true
		}
		// Do NOT initialize the slices - leave them as nil so semantic analyzer
		// can detect this as a forward declaration
		builder.Finish(classDecl)
		return classDecl
	}

	if !p.classMembers(classDecl) {
		builder.Finish(classDecl)
		annotateDeclaringClass(classDecl)
		return classDecl
	}
	cursor = p.cursor

	// Expect 'end'
	if cursor.Current().Type != lexer.END {
		if cursor.Current().Type == lexer.EOF {
			// Upstream's member loop wants another member name once the input
			// has run out (class_error5, empty_body), anchored at the last token.
			// The code says what really went wrong, for the frontend's filters.
			p.recordStop(p.errorAtToken(cursor.Current(), expectedSentence(lexer.IDENT), ErrMissingEnd))
		} else {
			p.addError("expected 'end' to close class declaration", ErrMissingEnd)
		}
		builder.Finish(classDecl)
		annotateDeclaringClass(classDecl)
		return classDecl
	}

	classDecl.CompletionPos = cursor.Current().Pos
	if anonymous {
		builder.Finish(classDecl)
		annotateDeclaringClass(classDecl)
		return classDecl
	}

	if !p.declarationEnd() {
		return nil
	}
	p.parseClassDeprecatedDirective(classDecl)

	builder.Finish(classDecl)
	annotateDeclaringClass(classDecl)
	return classDecl
}

func (p *Parser) classModifiers(classDecl *ast.ClassDecl) {
	cursor := p.cursor
	if cursor.Peek(1).Type == lexer.STATIC {
		cursor = cursor.Advance() // move to 'static'
		p.cursor = cursor
		classDecl.IsStaticClass = true
	}

	// Check for optional parent class and/or interfaces
	classDecl.Interfaces = []*ast.Identifier{}

	p.parseClassParentAndInterfaces(classDecl)
	cursor = p.cursor
	if p.stopped() {
		return
	}

	// ABSTRACT and SEALED share a single modifier slot before ancestry.
	if modifier := cursor.Peek(1).Type; modifier == lexer.ABSTRACT || modifier == lexer.SEALED {
		cursor = cursor.Advance()
		p.cursor = cursor
		classDecl.IsAbstract = modifier == lexer.ABSTRACT
		classDecl.IsSealed = modifier == lexer.SEALED
		p.parseClassParentAndInterfaces(classDecl)
		cursor = p.cursor
		if p.stopped() {
			return
		}
	}

	// Check for 'external' keyword
	if cursor.Peek(1).Type == lexer.EXTERNAL {
		cursor = cursor.Advance() // move to 'external'
		p.cursor = cursor
		classDecl.IsExternal = true

		// Check for optional external name string
		if cursor.Peek(1).Type == lexer.STRING {
			cursor = cursor.Advance() // move to string
			p.cursor = cursor
			classDecl.ExternalName = cursor.Current().Literal
		} else if cursor.Peek(1).Type == lexer.INT || cursor.Peek(1).Type == lexer.FLOAT {
			// A number in the name's place is not a name (external1).
			p.addExpected(lexer.IDENT)
			cursor = cursor.Advance() // skip it
			p.cursor = cursor
		}
		// Check again for parent/interfaces after external
		p.parseClassParentAndInterfaces(classDecl)
		cursor = p.cursor
		if p.stopped() {
			return
		}
	}

	// ReadClassDecl accepts partial after the other modifiers and before ancestry.
	if cursor.Peek(1).Type == lexer.PARTIAL && !classDecl.AncestryEndPos.IsValid() {
		p.cursor = cursor.Advance()
		classDecl.IsPartial = true
		p.parseClassParentAndInterfaces(classDecl)
	}
}

func (p *Parser) classMembers(classDecl *ast.ClassDecl) bool {
	// Parse class body (fields and methods) until 'end'
	cursor := p.cursor.Advance() // move past 'class' or ')' or 'abstract' or 'external' or external name
	p.cursor = cursor

	classDecl.Fields = []*ast.FieldDecl{}
	classDecl.Methods = []*ast.FunctionDecl{}
	classDecl.Operators = []*ast.OperatorDecl{}
	classDecl.Properties = []*ast.PropertyDecl{}
	classDecl.Constants = []*ast.ConstDecl{}

	// Default visibility is public
	currentVisibility := ast.VisibilityPublic

	for cursor.Current().Type != lexer.END && cursor.Current().Type != lexer.EOF {
		// Skip semicolons
		if cursor.Current().Type == lexer.SEMICOLON {
			cursor = cursor.Advance()
			p.cursor = cursor
			continue
		}

		var attributes []ast.Expression
		if cursor.Current().Type == lexer.LBRACK {
			var opens []lexer.Token
			for cursor.Current().Type == lexer.LBRACK {
				opens = append(opens, cursor.Current())
				attr := p.parseAttribute()
				if attr == nil {
					return false
				}
				attributes = append(attributes, attr)
				cursor = p.cursor.Advance()
				p.cursor = cursor
			}
			// A section boundary or an unsupported declaration consumes the
			// entire group. Never transfer it to a later member.
			if !attributeTarget(cursor) {
				for _, open := range opens {
					p.recordError(NewParserError(open.Pos, open.Length(), "Dangling attribute declaration", ErrInvalidSyntax))
				}
				continue
			}
		}

		// Nested type declarations inside the class body
		if cursor.Current().Type == lexer.TYPE {
			p.cursor = cursor
			nestedStmt := p.parseTypeDeclaration()
			if nestedStmt != nil {
				p.appendNestedType(classDecl, nestedStmt, classDecl.Name)
			}
			cursor = p.cursor
			cursor = cursor.Advance()
			p.cursor = cursor
			continue
		}

		// Check for visibility section keywords
		if p.handleVisibilityKeyword(cursor, &currentVisibility, classDecl) {
			cursor = cursor.Advance()
			p.cursor = cursor
			continue
		}

		if cursor.Current().Type == lexer.CLASS || cursor.Current().Type == lexer.OPERATOR {
			cursor = p.parseClassLevelMember(cursor, classDecl, currentVisibility, attributes)
		} else {
			cursor = p.parseInstanceLevelMember(cursor, classDecl, currentVisibility, attributes)
		}

		if p.stopped() {
			return false
		}

		cursor = cursor.Advance()
		p.cursor = cursor
	}

	return true
}

// annotateDeclaringClass records the owning class name on every routine declared
// inline in the class body. An out-of-line implementation (`procedure TFoo.Bar;`)
// already carries its qualifier in ClassName; an inline one has none to parse,
// yet DWScript still names it "TFoo.Bar" in a stack frame.
func annotateDeclaringClass(decl *ast.ClassDecl) {
	annotateDeclaringClassIn(decl, "")
}

// annotateDeclaringClassIn does the work of annotateDeclaringClass. ownerPrefix
// is the already-qualified name of the enclosing class ("TOuter.TInner"), empty
// at the top level. It has to be threaded through the recursion because
// ClassDecl.EnclosingClass only ever names the *immediate* parent, which would
// render a class nested more than one level deep as "TInner.TDeep" instead of
// "TOuter.TInner.TDeep".
func annotateDeclaringClassIn(decl *ast.ClassDecl, ownerPrefix string) {
	if decl == nil || decl.Name == nil || decl.Name.Value == "" {
		return
	}
	className := decl.Name.Value
	switch {
	case ownerPrefix != "":
		className = ownerPrefix + "." + className
	case decl.EnclosingClass != nil && decl.EnclosingClass.Value != "":
		className = decl.EnclosingClass.Value + "." + className
	}

	annotate := func(fn *ast.FunctionDecl) {
		if fn != nil {
			fn.DeclaringClassName = className
		}
	}
	for _, method := range decl.Methods {
		annotate(method)
	}
	annotate(decl.Constructor)
	annotate(decl.Destructor)

	// A nested class only learns its enclosing class once the outer body has
	// been assembled, so re-annotate it here with the qualified owner.
	for _, nested := range decl.NestedTypes {
		if nestedClass, ok := nested.(*ast.ClassDecl); ok {
			annotateDeclaringClassIn(nestedClass, className)
		}
	}
}

// parseClassDeprecatedDirective parses an optional deprecated marker after a class declaration.
func (p *Parser) parseClassDeprecatedDirective(classDecl *ast.ClassDecl) {
	nextToken := p.cursor.Peek(1)
	if nextToken.Type != lexer.DEPRECATED {
		return
	}

	p.cursor = p.cursor.Advance() // move to deprecated
	classDecl.IsDeprecated = true

	nextToken = p.cursor.Peek(1)
	if nextToken.Type == lexer.STRING {
		p.cursor = p.cursor.Advance() // move to string
		classDecl.DeprecatedMessage = p.cursor.Current().Literal
	}

	nextToken = p.cursor.Peek(1)
	if nextToken.Type == lexer.SEMICOLON {
		p.cursor = p.cursor.Advance() // consume trailing semicolon
	}
}

// appendNestedType flattens nested type declarations and annotates nested classes
// with their enclosing class name (e.g., TOuter for TOuter.TInner).
func (p *Parser) appendNestedType(classDecl *ast.ClassDecl, stmt ast.Statement, enclosingName *ast.Identifier) {
	outerName := enclosingName.Value
	if classDecl.EnclosingClass != nil && classDecl.EnclosingClass.Value != "" {
		outerName = classDecl.EnclosingClass.Value + "." + enclosingName.Value
	}

	switch n := stmt.(type) {
	case *ast.BlockStatement:
		for _, inner := range n.Statements {
			p.appendNestedType(classDecl, inner, enclosingName)
		}
	case *ast.ClassDecl:
		if n.EnclosingClass == nil {
			n.EnclosingClass = &ast.Identifier{
				BaseNode: ast.BaseNode{
					Token: enclosingName.Token,
				},
				Value: outerName,
			}
		}
		classDecl.NestedTypes = append(classDecl.NestedTypes, n)
	default:
		classDecl.NestedTypes = append(classDecl.NestedTypes, n)
	}
}

// Syntax: FieldName: Type; or FieldName1, FieldName2, FieldName3: Type;
// Returns a slice of FieldDecl nodes (one per field name) since DWScript supports
// comma-separated field names with a single type annotation.
//

// Syntax: FieldName: Type; or FieldName1, FieldName2, FieldName3: Type;
// The visibility parameter specifies the access level for this field.
// Returns a slice of FieldDecl nodes (one per field name) since DWScript supports
// comma-separated field names with a single type annotation.
// PRE: cursor is first field name IDENT
// POST: cursor is SEMICOLON or last token of initialization value
func (p *Parser) parseFieldDeclarations(visibility ast.Visibility) []*ast.FieldDecl {
	// Parse comma-separated field names using combinator
	// Note: IdentifierList uses parser state, so it should work with synced cursor
	fieldNames := p.IdentifierList(IdentifierListConfig{
		ErrorContext:      "field declaration",
		RequireAtLeastOne: true,
	})
	if fieldNames == nil {
		return nil
	}
	externalName := ""
	if p.filterScript && p.peekTokenIs(lexer.EXTERNAL) {
		p.nextToken()
		if !p.expectPeek(lexer.STRING) {
			return nil
		}
		externalName = p.cursor.Current().Literal
	}
	cursor := p.cursor

	// Parse optional type and/or initialization
	var fieldType ast.TypeExpression
	var initValue ast.Expression

	// Check for type annotation (: Type) or direct initialization (:= Value)
	if cursor.Peek(1).Type == lexer.COLON {
		cursor = cursor.Advance() // move to ':'
		cursor = cursor.Advance() // move to type
		p.cursor = cursor

		// Parse type expression (supports simple types, array types, function pointer types)
		fieldType = p.parseTypeExpression()
		if fieldType == nil {
			return nil
		}
		if p.stopped() {
			// Keep a partial inline type so its earlier member diagnostics survive.
			return fieldsFromNames(fieldNames, fieldType, nil, visibility, lexer.Position{})
		}

		// Parse optional field initializer after type
		initValue = p.parseFieldInitializer(fieldNames)
	} else if cursor.Peek(1).Type == lexer.ASSIGN || cursor.Peek(1).Type == lexer.EQ {
		// Direct field initialization without type annotation: FField := Value; or FField = Value;
		// This is a shorthand syntax for field initialization from constants
		if len(fieldNames) > 1 {
			p.addError("initialization without type annotation not allowed for comma-separated field declarations", ErrInvalidExpression)
			return nil
		}

		cursor = cursor.Advance() // move to ':=' or '='
		cursor = cursor.Advance() // move to value expression
		p.cursor = cursor

		// Parse initialization expression
		initValue = p.parseExpression(LOWEST)
		if initValue == nil {
			p.addError("expected initialization expression after := or =", ErrInvalidExpression)
			return nil
		}
	}

	end, ok := p.classFieldEnd(fieldType != nil || initValue != nil)
	if !ok {
		return nil
	}

	fields := fieldsFromNames(fieldNames, fieldType, initValue, visibility, end)
	for _, field := range fields {
		field.ExternalName = externalName
	}
	return fields
}

// classFieldEnd returns the initializer check position. The anchor is the
// semicolon, or the end of the last real token for a complete outline member.
// PRE: final field token. POST: semicolon if present, otherwise unchanged.
func (p *Parser) classFieldEnd(complete bool) (lexer.Position, bool) {
	if complete && p.outlineMemberEnd() {
		return p.cursor.Current().End(), true
	}
	if !p.expectPeek(lexer.SEMICOLON) {
		return lexer.Position{}, false
	}
	return p.cursor.Current().Pos, true
}

// Handles obj.field, obj.method(), and TClass.Create() syntax.
// This is registered as an infix operator for the DOT token.
//

// Handles obj.field, obj.method(), and TClass.Create() syntax.
// This is registered as an infix operator for the DOT token.
// PRE: cursor is DOT
// POST: cursor is member name IDENT, RPAREN (for method calls), or last token of right operand
func (p *Parser) parseMemberAccess(left ast.Expression) ast.Expression {
	builder := p.StartNode()

	dotToken := p.cursor.Current() // Save the '.' token

	// Advance to the member name
	p.cursor = p.cursor.Advance()
	memberToken := p.cursor.Current()

	// The member name can be an identifier or a keyword (DWScript allows keywords as member names)
	// But it cannot be operators, numbers, or other invalid tokens
	if memberToken.Type == lexer.SEMICOLON || memberToken.Type == lexer.INT ||
		memberToken.Type == lexer.FLOAT || memberToken.Type == lexer.STRING ||
		memberToken.Type == lexer.LPAREN || memberToken.Type == lexer.RPAREN ||
		memberToken.Type == lexer.LBRACK || memberToken.Type == lexer.RBRACK ||
		memberToken.Type == lexer.COMMA || memberToken.Type == lexer.SLASH ||
		memberToken.Type == lexer.EOF {
		// Upstream reports this from ReadSymbolMemberExpr via AddCompilerStop
		// (dwsCompiler.pas), which raises ECompileError and abandons the
		// compilation, so nothing after the dot is compiled or tokenized.
		anchor := p.anchorFor(memberToken)
		p.recordStop(NewParserError(anchor.Pos, anchor.Length(), "Name expected", ErrExpectedIdent))
		p.synchronize([]lexer.TokenType{lexer.SEMICOLON, lexer.END, lexer.EOF})
		var receiver *ast.MemberAccessExpression
		if member, ok := left.(*ast.MemberAccessExpression); ok {
			receiver = member
		}
		return builder.Finish(&ast.InvalidExpression{
			BaseNode:       ast.BaseNode{Token: dotToken},
			MemberReceiver: receiver,
			Reason:         "name expected after dot",
		}).(ast.Expression)
	}

	memberName := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: memberToken,
		},
		Value: memberToken.Literal,
	}

	// Check if this is a method call (followed by '(')
	nextToken := p.cursor.Peek(1)
	if nextToken.Type == lexer.LPAREN {
		// Check if this is object creation: TClass.Create()
		if ident, ok := left.(*ast.Identifier); ok && memberName.Value == "Create" {
			// This is a NewExpression
			p.cursor = p.cursor.Advance() // move to '('

			newExpr := &ast.NewExpression{
				BaseNode: ast.BaseNode{
					Token: ident.Token,
				},
				ClassName:      ident,
				Arguments:      []ast.Expression{},
				ConstructorPos: memberToken.Pos,
			}

			// Parse arguments - cursor will be at RPAREN after parseExpressionList
			newExpr.Arguments, newExpr.Truncated, _ = p.parseCallArguments()

			expr := builder.Finish(newExpr).(*ast.NewExpression)

			return expr
		}

		// Regular method call: obj.Method()
		p.cursor = p.cursor.Advance() // move to '('

		methodCall := &ast.MethodCallExpression{
			BaseNode: ast.BaseNode{
				Token: dotToken,
			},
			ParenPos:           p.cursor.Current().Pos,
			FirstArgumentToken: p.cursor.Peek(1),
			Object:             left,
			Method:             memberName,
			Arguments:          []ast.Expression{},
		}

		if boundary := p.callBoundary(methodCall.FirstArgumentToken); boundary != nil {
			methodCall.Truncated = true
			methodCall.Interruption = boundary
			methodCall.StopDeferred = !boundary.ByDirective
		} else {
			methodCall.Arguments, methodCall.Truncated, methodCall.ArgumentCommas = p.parseCallArguments()
			if methodCall.Truncated || (p.insideParentheses && len(methodCall.Arguments) != 0) {
				methodCall.Interruption = p.propertyPunctuation(methodCall.FirstArgumentToken)
			}
		}

		expr := builder.Finish(methodCall).(*ast.MethodCallExpression)

		return expr
	}

	// Otherwise, this is simple member access: obj.field
	memberName.NextTokenPos = p.anchorFor(nextToken).Pos
	memberAccess := &ast.MemberAccessExpression{
		BaseNode: ast.BaseNode{
			Token: dotToken,
		},
		Object: left,
		Member: memberName,
	}

	expr := builder.FinishWithNode(memberAccess, memberName).(*ast.MemberAccessExpression)

	return expr
}

// Syntax: const Name = Value; or const Name: Type = Value;
// Also: class const Name = Value;
//

// Syntax: const Name = Value; or const Name: Type = Value;
// Also: class const Name = Value;
// The visibility parameter specifies the access level for this constant.
// The isClassConst parameter indicates if it was declared with 'class const'.
// PRE: cursor is constant name IDENT
// POST: cursor is last token of value expression
func (p *Parser) parseClassConstantDeclaration(visibility ast.Visibility, isClassConst bool) *ast.ConstDecl {
	builder := p.StartNode()
	cursor := p.cursor

	// Current token should be the constant name identifier
	if cursor.Current().Type != lexer.IDENT {
		p.addExpected(lexer.IDENT)
		return nil
	}

	constToken := cursor.Current()
	nameIdent := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: cursor.Current(),
		},
		Value: cursor.Current().Literal,
	}

	// Check for optional type annotation: const Name: Type = Value;
	// Declared as the TypeExpression interface (not *ast.TypeAnnotation) so that an
	// absent annotation stays a true nil interface. Assigning a nil *ast.TypeAnnotation
	// to the interface field would make ConstDecl.Type != nil (nil-pointer-in-interface),
	// which downstream code misreads as an explicit (empty) type.
	var typeAnnotation ast.TypeExpression
	if cursor.Peek(1).Type == lexer.COLON {
		cursor = cursor.Advance() // move to ':'
		cursor = cursor.Advance() // move to type
		p.cursor = cursor

		typeExpr := p.parseTypeExpression()
		if typeExpr != nil {
			cursor = p.cursor
			typeAnnotation = &ast.TypeAnnotation{
				Token:      cursor.Current(),
				InlineType: typeExpr,
			}
		}
	}

	// Expect '=' for the constant value
	if cursor.Peek(1).Type != lexer.EQ {
		p.addExpected(lexer.EQ)
		return nil
	}
	cursor = cursor.Advance() // move to '='
	p.cursor = cursor

	// Parse the constant value expression
	cursor = cursor.Advance() // move to value expression
	p.cursor = cursor

	value := p.parseExpression(LOWEST)
	if value == nil {
		p.addError("expected constant value expression", ErrInvalidExpression)
		return nil
	}
	cursor = p.cursor

	// Expect semicolon
	if cursor.Peek(1).Type != lexer.SEMICOLON {
		p.addExpected(lexer.SEMICOLON)
		return nil
	}
	cursor = cursor.Advance() // move to SEMICOLON
	p.cursor = cursor

	constant := &ast.ConstDecl{
		BaseNode: ast.BaseNode{
			Token: constToken,
		},
		Name:         nameIdent,
		Type:         typeAnnotation,
		Value:        value,
		Visibility:   visibility,
		IsClassConst: isClassConst,
	}

	decl := builder.Finish(constant).(*ast.ConstDecl)

	return decl
}
