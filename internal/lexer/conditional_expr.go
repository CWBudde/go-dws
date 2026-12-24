package lexer

import "github.com/cwbudde/go-dws/pkg/ident"

// conditionalExpr evaluates the same subset of DWScript in constant
// declarations and $IF. Only the latter may query preprocessor symbols.
type conditionalExpr struct {
	lexer     *Lexer
	tokens    []Token
	switchPos Position
	failed    bool
}

func (l *Lexer) evalIfExpression(content string, start Position) bool {
	expr := conditionalExpr{lexer: l, switchPos: directiveNameColumn(start)}
	scanner := New(content, WithRawComments())
	scanner.NextToken() // IF
	for tok := scanner.NextToken(); tok.Type != EOF; tok = scanner.NextToken() {
		tok.Pos = directiveTokenPosition(tok.Pos, start)
		tok.EndPos = directiveTokenPosition(tok.EndPos, start)
		expr.tokens = append(expr.tokens, tok)
	}
	if errs := scanner.Errors(); len(errs) != 0 {
		l.addDirectiveDiagnostic(errs[0].Message, directiveTokenPosition(errs[0].Pos, start), SeverityError, "")
		return true
	}

	result := expr.evaluate()
	switch result.kind {
	case ifValInvalid:
		// Keep the branch active for parser recovery after a diagnostic.
		return true
	case ifValBool:
		return result.boolVal
	default:
		l.addDirectiveDiagnostic("Boolean expected", expr.switchPos, SeverityError, "")
		return true
	}
}

func (e *conditionalExpr) fail(pos Position, message string) ifValue {
	if !e.failed && e.switchPos.IsValid() {
		if !pos.IsValid() {
			pos = e.switchPos
		}
		e.lexer.addDirectiveDiagnostic(message, pos, SeverityError, "")
	}
	e.failed = true
	return ifValue{}
}

func (e *conditionalExpr) take() Token {
	if len(e.tokens) == 0 {
		return Token{Type: EOF}
	}
	t := e.tokens[0]
	e.tokens = e.tokens[1:]
	return t
}

func (e *conditionalExpr) evaluate() ifValue {
	v := e.parse(1, 0)
	if len(e.tokens) != 0 {
		return e.fail(e.tokens[0].Pos, "Constant expression expected")
	}
	return v
}

// Match the expression parser's arithmetic and comparison precedence.
func conditionalPrecedence(kind TokenType) int {
	switch kind {
	case OR:
		return 1
	case AND:
		return 2
	case EQ, NOT_EQ:
		return 3
	case LESS, LESS_EQ, GREATER, GREATER_EQ:
		return 4
	case PLUS, MINUS:
		return 5
	case ASTERISK, DIV, MOD:
		return 6
	default:
		return 0
	}
}

func (e *conditionalExpr) parse(minPrec, depth int) ifValue {
	if depth > 256 {
		return e.fail(e.take().Pos, "Conditional expression nested too deeply")
	}
	left := e.primary(depth)
	for !e.failed && len(e.tokens) > 0 {
		prec := conditionalPrecedence(e.tokens[0].Type)
		if prec < minPrec {
			break
		}
		op := e.take()
		right := e.parse(prec+1, depth+1)
		if e.failed {
			return ifValue{}
		}
		left = e.binary(op, left, right)
	}
	return left
}

func (e *conditionalExpr) primary(depth int) ifValue {
	t := e.take()
	switch t.Type {
	case INT:
		if v, err := ParseIntegerLiteral(t.Literal); err == nil {
			return ifValue{kind: ifValInt, intVal: v}
		}
	case STRING:
		return ifValue{kind: ifValString, strVal: t.Literal}
	case TRUE, FALSE:
		return ifValue{kind: ifValBool, boolVal: t.Type == TRUE}
	case IDENT:
		return e.name(t)
	case LPAREN:
		v := e.parse(1, depth+1)
		if e.take().Type == RPAREN {
			return v
		}
	case PLUS, MINUS:
		v := e.parse(7, depth+1)
		if v.kind == ifValInt {
			if t.Type == MINUS {
				v.intVal = -v.intVal
			}
			return v
		}
	case NOT:
		// NOT binds to a single term, as in the parser and DWScript's ReadNotTerm.
		v := e.parse(7, depth+1)
		switch v.kind {
		case ifValBool:
			v.boolVal = !v.boolVal
			return v
		case ifValInt:
			v.intVal = ^v.intVal
			return v
		}
	}
	return e.fail(t.Pos, "Constant expression expected")
}

func (e *conditionalExpr) name(t Token) ifValue {
	key := ident.Normalize(t.Literal)
	if e.switchPos.IsValid() {
		if len(e.tokens) != 0 && e.tokens[0].Type == LPAREN {
			return e.query(key)
		}
		if e.lexer.decls.names[key] == declVariable {
			return e.fail(e.switchPos, "Constant expression expected")
		}
	}
	if v, ok := e.lexer.constants.values[key]; ok {
		if v.kind == ifValInvalid {
			return e.fail(t.Pos, "Constant expression expected")
		}
		return v
	}
	if !e.switchPos.IsValid() {
		return e.fail(t.Pos, "Constant expression expected")
	}
	return ifValue{kind: ifValBool, boolVal: e.lexer.isDefined(key)}
}

func (e *conditionalExpr) query(name string) ifValue {
	e.take() // (
	arg := e.take()
	if e.take().Type != RPAREN {
		return e.fail(arg.Pos, "Constant expression expected")
	}
	if arg.Type != IDENT && arg.Type != STRING && !arg.Type.IsKeyword() {
		return e.fail(arg.Pos, "String expected")
	}
	switch name {
	case "declared":
		return ifValue{kind: ifValBool, boolVal: e.lexer.isDeclared(arg.Literal)}
	case "defined":
		return ifValue{kind: ifValBool, boolVal: e.lexer.isDefined(arg.Literal)}
	default:
		return e.fail(arg.Pos, "Constant expression expected")
	}
}

func (e *conditionalExpr) binary(op Token, left, right ifValue) ifValue {
	switch op.Type {
	case AND, OR:
		if left.kind == ifValBool && right.kind == ifValBool {
			if op.Type == AND {
				left.boolVal = left.boolVal && right.boolVal
			} else {
				left.boolVal = left.boolVal || right.boolVal
			}
			return left
		}
	case EQ, NOT_EQ, LESS, LESS_EQ, GREATER, GREATER_EQ:
		return ifValue{kind: ifValBool, boolVal: compareValues(op.Type, left, right)}
	default:
		if left.kind == ifValInt && right.kind == ifValInt {
			return e.arithmetic(op, left, right.intVal)
		}
	}
	return e.fail(op.Pos, "Constant expression expected")
}

func (e *conditionalExpr) arithmetic(op Token, left ifValue, right int64) ifValue {
	if (op.Type == DIV || op.Type == MOD) && right == 0 {
		return e.fail(op.Pos, "Division by zero")
	}
	switch op.Type {
	case PLUS:
		left.intVal += right
	case MINUS:
		left.intVal -= right
	case ASTERISK:
		left.intVal *= right
	case DIV:
		left.intVal /= right
	case MOD:
		left.intVal %= right
	default:
		return e.fail(op.Pos, "Constant expression expected")
	}
	return left
}
