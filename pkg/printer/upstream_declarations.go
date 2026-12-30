package printer

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (s *sourceLayout) markRoutine(n *ast.FunctionDecl) {
	s.markParameters(n.Name)
	if len(n.ClassTypeParams) > 0 && n.ClassName != nil {
		s.markAngles(s.index(n.ClassName.Pos()) + 1)
	}
	// The lexer also accepts names like "stdcall" as ordinary identifiers.
	if i := s.index(n.CallingConventionPos); i >= 0 {
		s.parts[i].convention = true
	}
}

func (s *sourceLayout) markParameters(name *ast.Identifier) {
	if name != nil {
		open := s.last(name.End()) + 1
		if s.kind(open) == token.LPAREN {
			s.parts[open].parameters = true
		}
	}
}

func (s *sourceLayout) markEnd(open int, end token.Position) {
	last := s.last(end)
	if s.kind(last) == token.SEMICOLON {
		last--
	}
	if open >= 0 && open < last && s.kind(last) == token.END {
		s.pair(open, last)
	}
}

func (s *sourceLayout) markTypeBody(name *ast.Identifier, end token.Position, kind token.TokenType) {
	if name == nil {
		return
	}
	first := s.index(name.Pos())
	if first >= 0 {
		s.markEnd(s.next(first+1, s.last(end), kind), end)
	}
}

func (s *sourceLayout) declaration(node ast.Node) {
	switch n := node.(type) {
	case *ast.UnitDeclaration:
		s.unitSections(n)
	case *ast.UsesClause:
		s.uses(n)
	case *ast.FunctionDecl:
		s.routine(n)
	case *ast.ClassDecl:
		s.typeDeclaration(n.Name)
	case *ast.RecordDecl:
		s.typeDeclaration(n.Name)
	case *ast.HelperDecl:
		s.typeDeclaration(n.Name)
		if i := s.index(n.Pos()); i >= 0 && n.ForType != nil && s.parts[i].mate > i {
			s.members(s.last(n.ForType.End())+1, s.parts[i].mate)
		}
	case *ast.InterfaceDecl:
		s.typeDeclaration(n.Name)
	case *ast.TypeDeclaration:
		s.typeDeclaration(n.Name)
	case *ast.ArrayDecl:
		s.typeDeclaration(n.Name)
	case *ast.EnumDecl:
		s.typeDeclaration(n.Name)
	case *ast.SetDecl:
		s.typeDeclaration(n.Name)
	}
}

func (s *sourceLayout) unitSections(u *ast.UnitDeclaration) {
	for _, section := range []*ast.BlockStatement{u.InterfaceSection, u.ImplementationSection, u.InitSection, u.FinalSection} {
		if section == nil {
			continue
		}
		i := s.index(section.Pos())
		if i < 0 {
			continue
		}
		s.breakBefore(i, 2)
		switch s.kind(i) {
		case token.INTERFACE, token.IMPLEMENTATION:
			if s.kind(i+1) != token.END {
				s.breakBefore(i+1, 2)
			}
		case token.INITIALIZATION, token.FINALIZATION:
			s.breakBefore(i+1, 1)
			s.indentRange(i+1, s.last(section.End())+1)
		}
	}
	if last := len(s.parts) - 2; s.kind(last) == token.END && s.kind(last+1) == token.DOT {
		s.breakBefore(last, 1)
	}
}

func (s *sourceLayout) uses(n *ast.UsesClause) {
	first, end := s.index(n.Pos()), s.last(n.End())+1
	if first < 0 || end <= first+1 {
		return
	}
	if (s.kind(0) == token.UNIT && len(n.Units) > 1) || !s.fits(first+1, end, len("uses")) {
		stop := end
		if s.kind(stop-1) == token.SEMICOLON {
			stop--
		}
		s.packRows(first+1, stop, 1)
		s.breakBefore(first+1, 1)
		s.indentRange(first+1, end)
	}
	if end < len(s.parts) {
		s.breakBefore(end, 2)
	}
}

func (s *sourceLayout) typeDeclaration(name *ast.Identifier) {
	if name == nil {
		return
	}
	first := s.index(name.Pos())
	if first < 0 || s.parts[first].typeName || (s.kind(first) != token.IDENT && !s.kind(first).IsKeyword()) {
		return
	}
	s.parts[first].typeName = true
	s.markAngles(first + 1)
	// Attributes belong to this declaration, even when the name is the
	// first token represented by the tree.
	s.breakBefore(first, 1)
	for s.kind(first-1) == token.RBRACK && s.parts[first-1].mate >= 0 {
		first = s.parts[first-1].mate
		s.breakBefore(first, 1)
	}
	end := s.next(first, len(s.parts), token.SEMICOLON)
	if end <= first {
		return
	}
	s.indentRange(first, end+1)
	if s.kind(end-1) == token.END && s.kind(end+1) != token.END {
		s.breakBefore(end+1, 2)
	}
}

func (s *sourceLayout) routine(n *ast.FunctionDecl) {
	first, end := s.index(n.Pos()), s.last(n.End())
	if first < 0 || end <= first {
		return
	}
	s.afterSignature(first, end+1)
	if n.Body != nil {
		if s.kind(end+1) == token.SEMICOLON {
			end++
		}
		if s.kind(end+1) != token.END {
			s.breakBefore(end+1, 2)
		}
	}
}

// A routine's or property's directives stay with the signature. A semicolon
// inside the parameter list still separates groups of parameters.
func (s *sourceLayout) afterSignature(first, end int) int {
	for semi := s.next(first, end, token.SEMICOLON); semi >= 0; semi = s.next(semi+1, end, token.SEMICOLON) {
		if semi+1 >= end || !s.parts[semi+1].routineDirective() {
			return semi + 1
		}
		s.join(semi + 1)
	}
	return end
}

func (p *sourcePart) routineDirective() bool {
	switch p.Type {
	case token.OVERRIDE, token.VIRTUAL, token.STATIC, token.ABSTRACT, token.REINTRODUCE, token.FINAL,
		token.OVERLOAD, token.EXTERNAL, token.FORWARD, token.DEPRECATED, token.INLINE, token.EXPORT,
		token.EMPTY, token.DEFAULT:
		return true
	}
	return p.convention
}

// Split a class, interface or record by visibility and then by member
// category. Iterate the written order, since the AST groups fields,
// properties and methods into separate slices.
func (s *sourceLayout) members(first, end int) {
	s.breakBefore(first, 1)
	s.breakBefore(end, 1)
	s.indentRange(first, end)
	section := -1
	previous := token.EOF
	for i := first; i < end; {
		if visibility(s.kind(i)) {
			if section >= 0 {
				s.indentRange(section, i)
			}
			if i != first {
				s.breakBefore(i, 2)
			}
			i++
			if s.kind(i-1) == token.STRICT && visibility(s.kind(i)) {
				s.join(i)
				i++
			}
			s.breakBefore(i, 1)
			section, previous = i, token.EOF
			continue
		}
		category := s.memberCategory(i)
		if previous != token.EOF && category != previous && category != token.BEGIN {
			s.breakBefore(i, 2)
		}
		if category != token.BEGIN {
			previous = category
		}
		i = s.afterSignature(i, end)
	}
	if section >= 0 {
		s.indentRange(section, end)
	}
}

func (s *sourceLayout) afterAncestry(open, end int) int {
	i := open + 1
	for i < end {
		switch s.kind(i) {
		case token.ABSTRACT, token.STATIC, token.SEALED, token.EXTERNAL, token.PARTIAL, token.DEPRECATED, token.STRING:
			i++
		case token.LPAREN:
			return s.parts[i].mate + 1
		default:
			return i
		}
	}
	return end
}

func visibility(kind token.TokenType) bool {
	switch kind {
	case token.STRICT, token.PRIVATE, token.PROTECTED, token.PUBLIC, token.PUBLISHED:
		return true
	}
	return false
}

func (s *sourceLayout) memberCategory(i int) token.TokenType {
	if s.kind(i) == token.CLASS {
		i++
	}
	switch s.kind(i) {
	case token.PROPERTY:
		return token.PROPERTY
	case token.FUNCTION, token.PROCEDURE, token.CONSTRUCTOR, token.DESTRUCTOR, token.OPERATOR:
		return token.FUNCTION
	case token.BEGIN:
		return token.BEGIN
	}
	return token.IDENT
}
