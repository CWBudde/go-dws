package parser

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// parseAnonymousRecordExpression parses DWScript's anonymous record constructor
// expression:
//
//	record a := 1; b := 'x'; end
//	record "i*i" := i * i; "2i" := 2 * i; end
//	record Field := 123 end
//	record Value := 1; property Current: Integer read Value; end
//
// Field names may be identifiers or string literals; a quoted name is kept
// verbatim so that names which are not valid identifiers survive into
// serialization. The trailing semicolon before 'end' is optional.
//
// This is distinct from parseGroupedExpression's record literal, which is
// written with parentheses and takes its type from context. The form parsed
// here is structurally typed and stands alone as an expression.
//
// PRE: cursor is RECORD
// POST: cursor is END
func (p *Parser) parseAnonymousRecordExpression() ast.Expression {
	recordToken := p.cursor.Current()

	recordExpr := &ast.AnonymousRecordExpression{
		BaseNode: ast.BaseNode{Token: recordToken},
		Fields:   []*ast.FieldInitializer{},
	}

	// Move past 'record' to the first field name (or straight to 'end')
	p.cursor = p.cursor.Advance()

	visibility := ast.VisibilityPublic
	for !p.stopped() {
		current := p.cursor.Current()
		if current.Type == lexer.END {
			break
		}
		if current.Type == lexer.EOF {
			p.addError("expected 'end' to close record expression", ErrMissingEnd)
			return nil
		}
		if p.filterScript && (current.Type == lexer.PRIVATE || current.Type == lexer.PUBLIC || current.Type == lexer.PUBLISHED) {
			visibility = ast.VisibilityPublic
			if current.Type == lexer.PRIVATE {
				visibility = ast.VisibilityPrivate
			}
			recordExpr.VisibilitySections = append(recordExpr.VisibilitySections, ast.RecordVisibilitySection{
				Specifier: ident.Normalize(current.Literal), Pos: current.Pos,
			})
			p.nextToken()
			continue
		}
		switch current.Type {
		case lexer.PROPERTY:
			property := p.parseRecordPropertyDeclaration()
			if property == nil {
				return nil
			}
			property.Visibility = visibility
			recordExpr.Properties = append(recordExpr.Properties, *property)
			p.cursor = p.cursor.Advance()
			continue
		case lexer.FUNCTION, lexer.PROCEDURE:
			method := p.parseFunctionDeclarationInContext(memberRoutineDeclaration, nil)
			if method == nil {
				return nil
			}
			method.Visibility = visibility
			recordExpr.Methods = append(recordExpr.Methods, method)
			p.cursor = p.cursor.Advance()
			continue
		}

		field := p.parseAnonymousRecordField()
		if field == nil {
			return nil
		}
		recordExpr.Fields = append(recordExpr.Fields, field)

		// After a field the cursor sits on the last token of its value.
		next := p.cursor.Peek(1)
		switch next.Type {
		case lexer.SEMICOLON:
			p.cursor = p.cursor.Advance() // move to ';'
			p.cursor = p.cursor.Advance() // move to next field name or 'end'
		case lexer.END:
			p.cursor = p.cursor.Advance() // move to 'end'
		default:
			p.addError(fmt.Sprintf("expected ';' or 'end' in record expression, got %s", next.Type), ErrUnexpectedToken)
			return nil
		}
	}

	recordExpr.EndPos = p.cursor.Current().End()

	return recordExpr
}

// parseAnonymousRecordField parses a single `name := value` pair of an anonymous
// record expression.
//
// PRE: cursor is the field name (IDENT or STRING)
// POST: cursor is the last token of the field's value expression
func (p *Parser) parseAnonymousRecordField() *ast.FieldInitializer {
	nameToken := p.cursor.Current()

	if nameToken.Type != lexer.IDENT && nameToken.Type != lexer.STRING {
		p.addError(fmt.Sprintf("expected record field name, got %s", nameToken.Type), ErrUnexpectedToken)
		return nil
	}
	if p.filterScript {
		return p.parseBrowserInitializer()
	}

	fieldName := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token:  nameToken,
			EndPos: p.endPosFromToken(nameToken),
		},
		Value: nameToken.Literal,
	}

	if p.cursor.Peek(1).Type != lexer.ASSIGN {
		p.addError(fmt.Sprintf("expected ':=' after record field name '%s'", fieldName.Value), ErrUnexpectedToken)
		return nil
	}

	p.cursor = p.cursor.Advance() // move to ':='
	p.cursor = p.cursor.Advance() // move to the value expression

	value := p.parseExpression(LOWEST)
	if isInvalidExpression(value) {
		return nil
	}

	return &ast.FieldInitializer{
		BaseNode: ast.BaseNode{
			Token:  nameToken,
			EndPos: value.End(),
		},
		Name:  fieldName,
		Value: value,
	}
}

// Inline types are hoisted just ahead of the statement, like inline enums.
// The expression still constructs a fresh object on every evaluation.
func (p *Parser) parseAnonymousClass() ast.Expression {
	start := p.cursor.Current()
	name := &ast.Identifier{BaseNode: ast.BaseNode{Token: start}, Value: fmt.Sprintf("$class$%d", start.Pos.Offset)}
	decl := p.classBody(name, true)
	if decl == nil || decl.IsForward || p.stopped() {
		return nil
	}
	if decl.Parent == nil {
		decl.Parent = &ast.Identifier{BaseNode: name.BaseNode, Value: "JObject"}
	}
	p.pendingTypeDecls = append(p.pendingTypeDecls, decl)
	return &ast.NewExpression{BaseNode: ast.BaseNode{Token: token.NewToken(lexer.NEW, "new", start.Pos), EndPos: p.cursor.Current().End()}, ClassName: name}
}

// Browser object literals accept both initializer operators, quoted keys,
// an optional annotation, and a separately spelled external key.
func (p *Parser) parseBrowserInitializer() *ast.FieldInitializer {
	t := p.cursor.Current()
	name := &ast.Identifier{BaseNode: ast.BaseNode{Token: t}, Value: t.Literal}
	var annotation ast.VarDeclStatement
	p.parseVarType(&annotation)
	value := p.parseFieldInitializer([]*ast.Identifier{name})
	if value == nil && annotation.Type == nil {
		p.addExpectedStop(lexer.ASSIGN)
		return nil
	}
	f := &ast.FieldInitializer{BaseNode: name.BaseNode, Type: annotation.Type, Name: name, Value: value}
	if p.peekTokenIs(lexer.SEMICOLON) && p.cursor.Peek(2).Type == lexer.EXTERNAL {
		p.cursor = p.cursor.AdvanceN(2)
		if !p.expectPeek(lexer.STRING) {
			return nil
		}
		f.ExternalName = p.cursor.Current().Literal
	}
	f.EndPos = p.cursor.Current().End()
	return f
}
