package codedom

import "github.com/cwbudde/go-dws/pkg/token"

// PRE: first token of a statement sequence. POST: the unconsumed boundary.
// Preserve separators, including empty statements and final semicolons.
func (r *reader) statements(stop ...token.TokenType) *node {
	var items []*node
	for len(r.tokens) > 0 && !r.at(stop...) {
		n := r.statement()
		if n == nil {
			// Leave the parser's recovery tokens visible in source order.
			n = r.take()
		}
		items = append(items, n)
	}
	return list("StatementList", items)
}

// PRE: first statement token. POST: separator or next enclosing keyword.
// A missing body consumes nothing, e.g. the semicolon after an empty for.
func (r *reader) statement() *node {
	switch r.kind(0) {
	case token.EOF, token.SEMICOLON, token.ELSE, token.END, token.UNTIL, token.FINALLY, token.EXCEPT:
		return nil
	case token.BEGIN:
		return r.block("BeginEnd")
	case token.ASM:
		return r.asmBlock()
	case token.IF:
		return r.conditional()
	case token.WHILE:
		return group("While", r.take(), r.expression(), r.match(token.DO), r.statement())
	case token.REPEAT:
		return group("Repeat", r.take(), r.statements(token.UNTIL), r.match(token.UNTIL), r.expression())
	case token.FOR:
		return r.forLoop()
	case token.CASE:
		return r.cases()
	case token.TRY:
		return r.tryBlock()
	case token.BREAK, token.CONTINUE:
		return group("Instruction", r.take())
	case token.EXIT, token.RAISE:
		n := group("Instruction", r.take())
		if !r.at(token.END, token.ELSE, token.UNTIL, token.FINALLY, token.EXCEPT) {
			n.add(r.expression())
		}
		return n
	case token.USES:
		return r.uses()
	default:
		if d := r.declaration(false); d != nil {
			return d
		}
		return r.expressionStatement()
	}
}

func (r *reader) expressionStatement() *node {
	target := r.expression()
	if target != nil && r.at(token.ASSIGN, token.PLUS_ASSIGN, token.MINUS_ASSIGN, token.TIMES_ASSIGN, token.DIVIDE_ASSIGN) {
		return group("Assignment", target, r.take(), r.expression())
	}
	return target
}

func (r *reader) uses() *node {
	n := group("Uses", r.take(), r.reference())
	for r.at(token.COMMA) {
		n.add(r.take(), r.reference())
	}
	return n
}

func (r *reader) block(label string) *node {
	return group(label, r.take(), r.statements(token.END), r.match(token.END))
}

// Unlike a Pascal block, the contents of asm stay as individual tokens.
func (r *reader) asmBlock() *node {
	n := group("AsmBlock", r.take())
	for !r.at(token.END, token.EOF) {
		n.add(r.take())
	}
	n.add(r.match(token.END))
	return n
}

func (r *reader) conditional() *node {
	n := group("IfThenElseStmt", r.take(), r.expression(), r.match(token.THEN), r.statement())
	if r.at(token.ELSE) {
		n.add(r.take(), r.statement())
	}
	return n
}

func (r *reader) forLoop() *node {
	n := group("ForLoop", r.take(), r.match(token.VAR), r.take())
	if r.at(token.IN) {
		n.label = "ForIn"
		n.add(r.take(), r.expression())
	} else {
		n.add(r.match(token.ASSIGN), r.expression(), r.match(token.TO, token.DOWNTO), r.expression())
	}
	if r.at(token.STEP) {
		n.add(group("ForLoopStep", r.take(), r.expression()))
	}
	n.add(r.match(token.DO), r.statement())
	return n
}

func (r *reader) cases() *node {
	n := group("CaseOf", r.take(), r.expression(), r.match(token.OF))
	alternatives := group("CaseOfAlternatives")
	for !r.at(token.ELSE, token.END, token.EOF) {
		labels := r.expressionList()
		if len(labels) == 0 {
			break
		}
		branch := group("CaseOfAlternativeCases", labels...)
		alternatives.add(group("CaseOfAlternative", branch, r.match(token.COLON), r.statement()), r.match(token.SEMICOLON))
	}
	n.add(alternatives)
	if r.at(token.ELSE) {
		n.add(r.take(), r.statements(token.END))
	}
	n.add(r.match(token.END))
	return n
}

func (r *reader) tryBlock() *node {
	n := group("Try", r.take(), r.statements(token.FINALLY, token.EXCEPT, token.END))
	if r.at(token.EXCEPT) {
		block := group("TryExcept", r.take(), r.statements(token.ELSE, token.FINALLY, token.END))
		if r.at(token.ELSE) {
			block.add(group("TryExceptElse", r.take(), r.statements(token.FINALLY, token.END)))
		}
		n.add(block)
	}
	if r.at(token.FINALLY) {
		n.add(group("TryFinally", r.take(), r.statements(token.END)))
	}
	n.add(r.match(token.END))
	return n
}
