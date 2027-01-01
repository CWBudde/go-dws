package codedom

import "github.com/cwbudde/go-dws/pkg/token"

// Scripts put their statements directly under the root. A compilation
// unit has its own Main node and separate lists for each section.
func (r *reader) main() *node {
	if !r.at(token.UNIT, token.LIBRARY, token.PROGRAM) {
		return r.statements()
	}
	header := r.take()
	n := group("Main", header, r.reference(), r.match(token.SEMICOLON))
	if header.token.kind == token.PROGRAM {
		r.declarations(n)
	}
	for len(r.tokens) > 0 {
		switch r.kind(0) {
		case token.INTERFACE:
			section := group("MainInterface", r.take())
			r.declarations(section)
			n.add(section)
		case token.IMPLEMENTATION:
			section := group("MainImplementation", r.take())
			r.declarations(section)
			n.add(section)
		case token.INITIALIZATION, token.FINALIZATION:
			n.add(group("MainImplementation", r.take(), r.statements(token.FINALIZATION, token.END)))
		case token.END, token.DOT, token.SEMICOLON:
			n.add(r.take())
		default:
			n.add(r.statements())
		}
	}
	return n
}

// PRE: after the section keyword or routine header. POST: first token
// outside the declaration block. Section declarations own their final
// separators, while inline declarations leave them for StatementList.
func (r *reader) declarations(parent *node) {
	for {
		switch {
		case r.at(token.USES):
			clause := r.uses()
			clause.add(r.match(token.SEMICOLON))
			parent.add(clause)
		case r.at(token.SEMICOLON):
			parent.add(r.take())
		case r.startsRoutine():
			fn := r.routine(false)
			if parent.label == "MainInterface" {
				parent.add(fn, r.match(token.SEMICOLON))
			} else {
				parent.add(group("MainImplementation", fn, r.match(token.SEMICOLON)))
			}
		default:
			d := r.declaration(true)
			if d == nil {
				return
			}
			parent.add(d)
		}
	}
}

func (r *reader) declaration(section bool) *node {
	switch r.kind(0) {
	case token.TYPE:
		if !section {
			return group("TypeInline", r.take(), r.typeDecl())
		}
		n := group("TypeSection", r.take())
		for r.at(token.IDENT) {
			n.add(r.typeDecl(), r.match(token.SEMICOLON))
		}
		return n
	case token.VAR, token.CONST:
		label, parse := "VarSection", r.variable
		if r.at(token.CONST) {
			label, parse = "ConstSection", r.constant
		}
		n := group(label, r.take())
		if !section {
			n.add(parse())
			return n
		}
		for r.at(token.IDENT) {
			n.add(group(label, parse(), r.match(token.SEMICOLON)))
		}
		return n
	}
	if r.startsRoutine() {
		return r.routine(false)
	}
	return nil
}

func (r *reader) names() *node {
	n := group("NameList", r.take())
	for r.at(token.COMMA) {
		n.add(r.take(), r.take())
	}
	return n
}

func (r *reader) variable() *node {
	return r.variableDecl("VarDeclaration")
}

func (r *reader) variableDecl(label string) *node {
	// A member without an explicit type also uses CodeDOM's var_infer
	// rule. It has a single name and no NameList or initializer wrapper.
	if r.kind(1) == token.EQ || r.kind(1) == token.ASSIGN {
		return group("VarDeclaration", r.take(), r.take(), r.expression())
	}
	n := group(label, r.names())
	if r.at(token.COLON) {
		n.add(r.take(), r.typeSpec())
	}
	if r.at(token.EQ, token.ASSIGN) {
		n.add(group("Node", r.take(), r.expression()))
	}
	return n
}

func (r *reader) constant() *node {
	n := group("ConstDeclaration", r.take())
	if r.at(token.COLON) {
		n.add(group("ConstDeclarationType", r.take(), r.typeSpec()))
	}
	if r.at(token.EQ, token.ASSIGN) {
		n.add(r.take(), r.expression())
	}
	return n
}

func (r *reader) startsRoutine() bool {
	k := r.kind(0)
	if k == token.CLASS {
		k = r.kind(1)
	}
	switch k {
	case token.PROCEDURE, token.FUNCTION, token.METHOD, token.CONSTRUCTOR, token.DESTRUCTOR:
		return true
	}
	return false
}

// A function type omits the name. The parser's declaration span distinguishes
// a routine with locals from a forward declaration followed by another block.
func (r *reader) routine(asType bool) *node {
	modifier, keyword := r.match(token.CLASS), r.take()
	n := group("FunctionDecl", modifier, keyword)
	if !asType {
		n.add(r.reference())
	}
	if r.at(token.LPAREN) {
		n.add(r.parameters("ParameterDeclList", token.RPAREN))
	}
	if r.at(token.COLON) {
		n.add(group("FunctionReturnDecl", r.take(), r.typeSpec()))
	}
	if asType && r.at(token.OF) && r.kind(1) == token.OBJECT {
		n.add(r.pair())
	}
	for r.at(token.SEMICOLON) && r.isQualifier() {
		n.add(group("FunctionQualifier", r.take(), r.qualifier()))
	}
	end := r.routineEnd[keyword.token.pos.Offset]
	if asType || !r.at(token.SEMICOLON) || r.tokens[0].token.end.Offset >= end {
		return n
	}
	impl := group("FunctionImpl", n, r.take())
	r.declarations(impl)
	if r.at(token.BEGIN) {
		impl.add(r.block("FunctionBlock"))
	}
	return impl
}

// Some calling conventions are identifiers in compiler mode. Match the
// CodeDOM token caption so escaped names remain ordinary identifiers.
func (r *reader) isQualifier() bool {
	if len(r.tokens) < 2 {
		return false
	}
	switch r.tokens[1].token.caption() {
	case "virtual", "abstract", "override", "static", "overload", "reintroduce",
		"forward", "empty", "default", "safecall", "stdcall", "cdecl", "register",
		"pascal", "inline", "external", "helper":
		return true
	}
	return false
}

func (r *reader) qualifier() *node {
	switch r.kind(0) {
	case token.EXTERNAL:
		return group("ExternalQualifier", r.take(), r.match(token.STRING), r.match(token.PROPERTY))
	case token.HELPER:
		return group("HelperQualifier", r.take(), r.match(token.IDENT))
	}
	return r.take()
}

// Property indexes and routines use the same parameter declarations.
func (r *reader) parameters(label string, closeKind token.TokenType) *node {
	n := group(label, r.take())
	for !r.at(closeKind, token.EOF) {
		param := group("ParameterDecl", r.match(token.VAR, token.CONST, token.LAZY), r.names())
		if r.at(token.COLON) {
			param.add(r.take(), r.typeSpec())
		}
		if r.at(token.EQ) {
			param.add(r.take(), r.expression())
		}
		n.add(param)
		if !r.at(token.SEMICOLON) {
			break
		}
		n.add(r.take())
	}
	n.add(r.match(closeKind))
	return n
}

// A grammar token pair keeps the second token under the first, along
// with any intervening comments.
func (r *reader) pair() *node {
	first := r.take()
	first.add(r.take())
	return first
}
