package parser

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestParser_InterruptedPropertyCall(t *testing.T) {
	const prefix = "procedure Test; begin\nvar a := "
	for _, tt := range []struct {
		name, source string
		first        lexer.TokenType
		group, fatal bool
	}{
		{"implicit", "P(;", lexer.SEMICOLON, false, false},
		{"implicit integer", "P(1;", lexer.INT, false, false},
		{"explicit", "Self.P(;", lexer.SEMICOLON, false, false},
		{"inherited", "inherited P(;", lexer.SEMICOLON, false, false},
		{"inherited integer", "inherited P(1;", lexer.INT, false, false},
		{"group", "(P(;", lexer.SEMICOLON, true, false},
		{"fatal", "P({$FATAL 'stop'}", lexer.EOF, false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := testParser(prefix + tt.source + "\nPrintLn(a); end;")
			program := p.ParseProgram()
			var interruptions []*ast.CallInterruption
			var later bool
			ast.Inspect(program, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpression); ok {
					if name, ok := call.Function.(*ast.Identifier); ok && name.Value == "PrintLn" {
						later = true
					}
				}
				if interrupted := truncatedPropertyCall(n); interrupted != nil {
					interruptions = append(interruptions, interrupted)
				}
				return true
			})
			if len(interruptions) != 1 {
				t.Fatalf("got %d interrupted calls, diagnostics %v", len(interruptions), p.Errors())
			}
			got := interruptions[0]
			if got.First.Type != tt.first || got.UnclosedGroup != tt.group || got.ByDirective != tt.fatal {
				t.Fatalf("unexpected interruption: %+v", got)
			}
			if tt.first == lexer.SEMICOLON && !tt.group && !later {
				t.Fatal("the statement after a recoverable boundary was discarded")
			}
		})
	}
}

func truncatedPropertyCall(n ast.Node) *ast.CallInterruption {
	switch call := n.(type) {
	case *ast.CallExpression:
		if call.Truncated {
			return call.Interruption
		}
	case *ast.MethodCallExpression:
		return call.Interruption
	case *ast.InheritedExpression:
		return call.Interruption
	}
	return nil
}

func TestCallExpressionParsing(t *testing.T) {
	input := "Add(1, 2 * 3, foo);"

	p := testParser(input)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program has wrong number of statements. got=%d", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression is not ast.CallExpression. got=%T", stmt.Expression)
	}

	if !testIdentifier(t, call.Function, "Add") {
		return
	}

	if len(call.Arguments) != 3 {
		t.Fatalf("wrong number of arguments. got=%d", len(call.Arguments))
	}

	if !testLiteralExpression(t, call.Arguments[0], 1) {
		return
	}

	if !testInfixExpression(t, call.Arguments[1], 2, "*", 3) {
		return
	}

	if !testIdentifier(t, call.Arguments[2], "foo") {
		return
	}
}

// TestCallExpressionWithStringArgument ensures string literals work as call arguments.
func TestCallExpressionWithStringArgument(t *testing.T) {
	input := "PrintLn('hello', name);"

	p := testParser(input)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression is not ast.CallExpression. got=%T", stmt.Expression)
	}

	if len(call.Arguments) != 2 {
		t.Fatalf("wrong number of arguments. got=%d", len(call.Arguments))
	}

	if !testStringLiteralExpression(t, call.Arguments[0], "hello") {
		return
	}

	if !testIdentifier(t, call.Arguments[1], "name") {
		return
	}
}

func TestCallExpressionTrailingComma(t *testing.T) {
	input := "Foo(1, 2,);"

	p := testParser(input)
	program := p.ParseProgram()
	if errs := p.Errors(); len(errs) != 1 || !errs[0].Stop || errs[0].Message != "Expression expected" || errs[0].Pos.Column != 10 {
		t.Fatalf("want Expression expected stop at closing parenthesis, got %v", errs)
	}
	if len(program.Statements) != 1 {
		t.Fatalf("want partial call, got %d statements", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	call, ok := stmt.Expression.(*ast.CallExpression)
	if !ok {
		t.Fatalf("expression is not ast.CallExpression. got=%T", stmt.Expression)
	}

	if !call.Truncated {
		t.Fatal("call with missing argument should be truncated")
	}
	if len(call.Arguments) != 2 {
		t.Fatalf("wrong number of arguments. got=%d", len(call.Arguments))
	}

	if !testLiteralExpression(t, call.Arguments[0], 1) {
		return
	}

	if !testLiteralExpression(t, call.Arguments[1], 2) {
		return
	}
}

// TestCallExpressionPrecedence checks call precedence relative to infix operators.
func TestCallExpressionPrecedence(t *testing.T) {
	input := "foo(1 + 2) * 3;"

	p := testParser(input)
	program := p.ParseProgram()
	checkParserErrors(t, p)

	if len(program.Statements) != 1 {
		t.Fatalf("program has wrong number of statements. got=%d", len(program.Statements))
	}

	stmt, ok := program.Statements[0].(*ast.ExpressionStatement)
	if !ok {
		t.Fatalf("statement is not ast.ExpressionStatement. got=%T", program.Statements[0])
	}

	// The call expression wraps the argument, then multiplication happens
	expected := "(foo((1 + 2)) * 3)"
	if stmt.Expression.String() != expected {
		t.Errorf("expression String() = %q, want %q", stmt.Expression.String(), expected)
	}
}

// TestStatementDispatch ensures identifiers followed by parentheses parse as calls, not assignments.
