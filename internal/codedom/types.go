package codedom

import "github.com/cwbudde/go-dws/pkg/token"

func (r *reader) typeDecl() *node {
	return group("TypeDecl", r.reference(), r.match(token.EQ), r.typeSpec())
}

// PRE: after the type separator. POST: first token outside the type.
// Type names stay references even when no such type has been declared.
func (r *reader) typeSpec() *node {
	// In "class procedure P; end", "class" opens the enclosing class.
	// Use the parser's header position to distinguish a callable type.
	if r.startsRoutine() && !r.classHeaders[r.tokens[0].token.pos.Offset] {
		return r.routine(true)
	}
	switch r.kind(0) {
	case token.CLASS, token.STATIC, token.PARTIAL:
		return r.classType()
	case token.RECORD:
		n := group("RecordDecl", r.take())
		r.typeBody(n)
		return n
	case token.INTERFACE:
		return group("InterfaceDecl", r.take(), r.ancestors(), r.members("InterfaceDeclBody"), r.match(token.END))
	case token.ARRAY:
		n := group("ArrayDecl", r.take())
		if r.at(token.LBRACK) {
			n.add(r.delimited("ArrayRange", token.RBRACK))
		}
		if r.at(token.OF) {
			n.add(r.take())
			if r.at(token.CONST) {
				n.add(r.take())
			} else {
				n.add(r.typeSpec())
			}
		}
		return n
	case token.LPAREN, token.ENUM, token.FLAGS:
		return r.enum()
	case token.SET:
		if r.kind(1) == token.OF {
			return group("SetDecl", r.pair(), r.typeSpec())
		}
	}
	return r.reference()
}

func (r *reader) enum() *node {
	n := group("EnumDecl", r.match(token.ENUM, token.FLAGS), r.match(token.LPAREN))
	elements := group("EnumElements")
	for word(r.kind(0)) {
		elements.add(r.take())
		if r.at(token.EQ) {
			elements.add(group("EnumElementValue", r.take(), r.expression()))
		}
		if !r.at(token.COMMA) {
			break
		}
		elements.add(r.take())
	}
	n.add(elements, r.match(token.RPAREN))
	return n
}

func (r *reader) classType() *node {
	if r.at(token.CLASS) && r.kind(1) == token.OF {
		return group("ClassOfDecl", r.pair(), r.reference())
	}
	header := group("ClassFwd", r.match(token.PARTIAL, token.STATIC), r.match(token.CLASS),
		r.match(token.STATIC), r.match(token.ABSTRACT, token.SEALED))
	if r.at(token.EXTERNAL) {
		header.add(r.qualifier())
	}
	header.add(r.match(token.PARTIAL))
	ancestors := r.ancestors()
	if r.at(token.SEMICOLON, token.EOF) {
		if ancestors == nil {
			return header
		}
		return group("ClassDecl", header, ancestors)
	}
	body := group("ClassBody")
	r.typeBody(body)
	if ancestors != nil {
		body = group("Node", ancestors, body)
	}
	return group("ClassDecl", header, body)
}

func (r *reader) ancestors() *node {
	if !r.at(token.LPAREN) {
		return nil
	}
	n := group("ClassInh", r.take(), r.reference())
	for r.at(token.COMMA) {
		n.add(r.take(), r.reference())
	}
	n.add(r.match(token.RPAREN))
	return n
}

func (r *reader) typeBody(parent *node) {
	parent.add(r.members("TypeInnerDecl"))
	for r.at(token.PRIVATE, token.PUBLIC, token.PROTECTED, token.PUBLISHED) {
		parent.add(group("TypeVisibilitySection", r.take(), r.members("TypeInnerDecl")))
	}
	parent.add(r.match(token.END))
}

// PRE: first possible member. POST: visibility change, END or a token
// outside the member grammar. Empty visibility sections have no member node.
func (r *reader) members(label string) *node {
	n := group(label)
	for {
		switch {
		case r.at(token.PROPERTY), r.at(token.CLASS) && r.kind(1) == token.PROPERTY:
			n.add(r.property())
		case r.at(token.CLASS) && r.kind(1) == token.VAR:
			n.add(group("ClassVar", r.take(), r.take(), r.variable()))
		case r.at(token.CONST), r.at(token.CLASS) && r.kind(1) == token.CONST:
			n.add(group("ClassConst", r.match(token.CLASS), r.take(), r.constant()))
		case r.startsRoutine():
			n.add(r.routine(false))
		case r.at(token.TYPE):
			n.add(r.declaration(false))
		case r.at(token.IDENT):
			field := r.variableDecl("FieldDeclaration")
			if r.at(token.SEMICOLON) && r.kind(1) == token.READONLY {
				field.add(group("Node", r.take(), r.take()))
			}
			n.add(field)
		}
		if !r.at(token.SEMICOLON) {
			break
		}
		n.add(r.take())
	}
	if len(n.children) == 0 {
		return nil
	}
	return n
}

func (r *reader) property() *node {
	n := group("PropertyDecl", r.match(token.CLASS), r.take(), r.take())
	if r.at(token.LBRACK) {
		n.add(r.parameters("PropertyArrayDecl", token.RBRACK))
	}
	if r.at(token.COLON) {
		n.add(r.take(), r.typeSpec())
	}
	if r.at(token.INDEX) && r.kind(1) == token.INT {
		n.add(r.pair())
	}
	if r.at(token.READ) {
		n.add(group("PropertyReadDecl", r.take(), r.expression()))
	}
	if r.at(token.WRITE) {
		write := group("PropertyWriteDecl", r.take())
		if r.at(token.LPAREN) {
			write.add(group("PropertyWriteStmt", r.take(), r.statement(), r.match(token.RPAREN)))
		} else {
			write.add(r.reference())
		}
		n.add(write)
	}
	n.add(r.match(token.REINTRODUCE))
	if r.at(token.SEMICOLON) && r.kind(1) == token.DEFAULT {
		n.add(r.pair())
	}
	return n
}
