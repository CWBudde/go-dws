package bytecode

import (
	"io"
	"testing"

	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCompiler_LambdaCapturesLocal(t *testing.T) {
	intType := &ast.TypeAnnotation{Name: "Integer"}

	countIdent := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.IDENT, Literal: "count", Pos: pos(2, 5)},
		},
		Value: "count",
	}
	incrementIdent := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.IDENT, Literal: "increment", Pos: pos(3, 5)},
		},
		Value: "increment",
	}

	innerLambda := &ast.LambdaExpression{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.LAMBDA, Literal: "lambda", Pos: pos(4, 10)},
		},
		ReturnType: intType,
		Body: &ast.BlockStatement{
			BaseNode: ast.BaseNode{Token: lexer.Token{Type: lexer.BEGIN, Literal: "begin"}},
			Statements: []ast.Statement{
				&ast.AssignmentStatement{
					BaseNode: ast.BaseNode{Token: lexer.Token{Type: lexer.IDENT, Literal: "count", Pos: pos(5, 3)}},
					Operator: lexer.ASSIGN,
					Target: &ast.Identifier{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "count", Pos: pos(5, 3)},
						},
						Value: "count",
					},
					Value: &ast.BinaryExpression{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.PLUS, Literal: "+", Pos: pos(5, 15)},
						},
						Operator: "+",
						Left: &ast.Identifier{
							BaseNode: ast.BaseNode{
								Token: lexer.Token{Type: lexer.IDENT, Literal: "count", Pos: pos(5, 12)},
							},
							Value: "count",
						},
						Right: &ast.IntegerLiteral{
							BaseNode: ast.BaseNode{
								Token: lexer.Token{Type: lexer.INT, Literal: "1", Pos: pos(5, 17)},
							},
							Value: 1,
						},
					},
				},
				&ast.ReturnStatement{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.IDENT, Literal: "Result", Pos: pos(6, 3)},
					},
					ReturnValue: &ast.Identifier{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "count", Pos: pos(6, 11)},
						},
						Value: "count",
					},
				},
			},
		},
	}

	outerLambda := &ast.LambdaExpression{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.LAMBDA, Literal: "lambda", Pos: pos(1, 10)},
		},
		Body: &ast.BlockStatement{
			BaseNode: ast.BaseNode{Token: lexer.Token{Type: lexer.BEGIN, Literal: "begin"}},
			Statements: []ast.Statement{
				&ast.VarDeclStatement{
					BaseNode: ast.BaseNode{Token: lexer.Token{Type: lexer.VAR, Literal: "var", Pos: pos(2, 1)}},
					Names: []*ast.Identifier{
						countIdent,
					},
					Value: &ast.IntegerLiteral{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.INT, Literal: "0", Pos: pos(2, 15)},
						},
						Value: 0,
					},
				},
				&ast.VarDeclStatement{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.VAR, Literal: "var", Pos: pos(3, 1)},
					},
					Names: []*ast.Identifier{
						incrementIdent,
					},
					Value: innerLambda,
				},
				&ast.ReturnStatement{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.IDENT, Literal: "Result", Pos: pos(4, 1)},
					},
					ReturnValue: &ast.Identifier{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "increment", Pos: pos(4, 9)},
						},
						Value: "increment",
					},
				},
			},
		},
	}

	program := &ast.Program{
		Statements: []ast.Statement{
			&ast.VarDeclStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.VAR, Literal: "var", Pos: pos(1, 1)},
				},
				Names: []*ast.Identifier{
					{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "makeCounter", Pos: pos(1, 5)},
						},
						Value: "makeCounter",
					},
				},
				Value: outerLambda,
			},
		},
	}

	compiler := newTestCompiler("lambda_test")
	chunk, err := compiler.Compile(program)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	outerFn := firstFunctionValue(chunk.Constants)
	if outerFn == nil {
		t.Fatalf("expected outer lambda function constant")
	}
	if len(outerFn.UpvalueDefs) != 0 {
		t.Fatalf("outer lambda should not capture upvalues, got %d", len(outerFn.UpvalueDefs))
	}

	innerFn := firstFunctionValue(outerFn.Chunk.Constants)
	if innerFn == nil {
		t.Fatalf("expected inner lambda function constant")
	}
	if len(innerFn.UpvalueDefs) != 1 {
		t.Fatalf("inner lambda should capture one upvalue, got %d", len(innerFn.UpvalueDefs))
	}
	if !innerFn.UpvalueDefs[0].IsLocal {
		t.Fatalf("inner lambda upvalue should capture parent local slot")
	}

	hasLoadUpvalue := false
	hasStoreUpvalue := false
	for _, inst := range innerFn.Chunk.Code {
		switch inst.OpCode() {
		case OpLoadUpvalue:
			hasLoadUpvalue = true
		case OpStoreUpvalue:
			hasStoreUpvalue = true
		}
	}

	if !hasLoadUpvalue {
		t.Fatalf("inner lambda bytecode missing LOAD_UPVALUE instruction")
	}
	if !hasStoreUpvalue {
		t.Fatalf("inner lambda bytecode missing STORE_UPVALUE instruction")
	}
}
func TestCompiler_FunctionDeclDirectCall(t *testing.T) {
	intType := &ast.TypeAnnotation{Name: "Integer"}

	paramX := &ast.Parameter{
		Token: lexer.Token{Type: lexer.IDENT, Literal: "x", Pos: pos(1, 20)},
		Name: &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: lexer.Token{Type: lexer.IDENT, Literal: "x", Pos: pos(1, 20)},
			},
			Value: "x",
		},
	}

	addOneBody := &ast.BlockStatement{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.BEGIN, Literal: "begin"},
		},
		Statements: []ast.Statement{
			&ast.ReturnStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.IDENT, Literal: "Result", Pos: pos(2, 5)},
				},
				ReturnValue: &ast.BinaryExpression{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.PLUS, Literal: "+", Pos: pos(2, 15)},
					},
					Operator: "+",
					Left: &ast.Identifier{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "x", Pos: pos(2, 13)},
						},
						Value: "x",
					},
					Right: &ast.IntegerLiteral{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.INT, Literal: "1", Pos: pos(2, 17)},
						},
						Value: 1,
					},
				},
			},
		},
	}

	functionDecl := &ast.FunctionDecl{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.FUNCTION, Literal: "function", Pos: pos(1, 1)},
		},
		Name: &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: lexer.Token{Type: lexer.IDENT, Literal: "AddOne", Pos: pos(1, 1)},
			},
			Value: "AddOne",
		},
		ReturnType: intType,
		Parameters: []*ast.Parameter{paramX},
		Body:       addOneBody,
	}

	callAddOne := &ast.CallExpression{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.LPAREN, Literal: "(", Pos: pos(4, 12)},
		},
		Function: &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: lexer.Token{Type: lexer.IDENT, Literal: "AddOne", Pos: pos(4, 5)},
			},
			Value: "AddOne",
		},
		Arguments: []ast.Expression{
			&ast.IntegerLiteral{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.INT, Literal: "41", Pos: pos(4, 13)},
				},
				Value: 41,
			},
		},
	}

	program := &ast.Program{
		Statements: []ast.Statement{
			functionDecl,
			&ast.ReturnStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.IDENT, Literal: "Result", Pos: pos(4, 1)},
				},
				ReturnValue: callAddOne,
			},
		},
	}

	chunk := compileProgram(t, program)

	hasCall := false
	hasCallIndirect := false
	for _, inst := range chunk.Code {
		switch inst.OpCode() {
		case OpCall:
			hasCall = true
		case OpCallIndirect:
			hasCallIndirect = true
		}
	}

	if !hasCall {
		t.Fatalf("expected OpCall instruction for direct call")
	}
	if hasCallIndirect {
		t.Fatalf("did not expect OpCallIndirect for direct call to named function")
	}
}
func TestCompiler_ExecuteMatchesInterpreter(t *testing.T) {
	program := &ast.Program{
		Statements: []ast.Statement{
			&ast.VarDeclStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.VAR, Literal: "var", Pos: pos(1, 1)},
				},
				Names: []*ast.Identifier{
					{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "x", Pos: pos(1, 5)},
						},
						Value: "x",
					},
				},
				Value: &ast.IntegerLiteral{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.INT, Literal: "2", Pos: pos(1, 10)},
					},
					Value: 2,
				},
			},
			&ast.VarDeclStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.VAR, Literal: "var", Pos: pos(2, 1)},
				},
				Names: []*ast.Identifier{
					{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.IDENT, Literal: "y", Pos: pos(2, 5)},
						},
						Value: "y",
					},
				},
				Value: &ast.IntegerLiteral{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.INT, Literal: "3", Pos: pos(2, 10)},
					},
					Value: 3,
				},
			},
			&ast.ReturnStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.IDENT, Literal: "Result", Pos: pos(3, 1)},
				},
				ReturnValue: &ast.BinaryExpression{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.PLUS, Literal: "+", Pos: pos(3, 14)},
					},
					Operator: "+",
					Left: &ast.BinaryExpression{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.ASTERISK, Literal: "*", Pos: pos(3, 9)},
						},
						Operator: "*",
						Left: &ast.Identifier{
							BaseNode: ast.BaseNode{
								Token: lexer.Token{Type: lexer.IDENT, Literal: "x", Pos: pos(3, 8)},
							},
							Value: "x",
						},
						Right: &ast.Identifier{
							BaseNode: ast.BaseNode{
								Token: lexer.Token{Type: lexer.IDENT, Literal: "y", Pos: pos(3, 12)},
							},
							Value: "y",
						},
					},
					Right: &ast.IntegerLiteral{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.INT, Literal: "4", Pos: pos(3, 18)},
						},
						Value: 4,
					},
				},
			},
		},
	}

	compiler := newTestCompiler("exec_test")
	chunk, err := compiler.Compile(program)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}

	v := executeChunk(t, chunk)

	interpRunner := interp.New(io.Discard)
	interpVal := interpRunner.Eval(program)
	intResult, ok := interpVal.(*interp.IntegerValue)
	if !ok {
		t.Fatalf("interpreter returned %T, want *interp.IntegerValue", interpVal)
	}

	expected := IntValue(intResult.Value)
	if !valueEqual(v, expected) {
		t.Fatalf("bytecode value = %v, want %v", v, expected)
	}
}

// TestCompiler_BuiltinShadowing tests that local variables can shadow builtin function names.
// This is a regression test for the bug where the builtin fast-path would fire even when
// a local/upvalue variable with the same name exists.
func TestCompiler_BuiltinShadowing(t *testing.T) {
	// Create a program: var abs := 42; <call to abs>
	// The variable "abs" shadows the builtin Abs() function
	// When we call abs, it should use OpCallIndirect (indirect call), not OpCall with a builtin

	absIdent := &ast.Identifier{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.IDENT, Literal: "abs", Pos: pos(1, 5)},
		},
		Value: "abs",
	}

	// Create a lambda that returns 42
	lambda := &ast.LambdaExpression{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.LAMBDA, Literal: "lambda", Pos: pos(1, 12)},
		},
		ReturnType: &ast.TypeAnnotation{Name: "Integer"},
		Body: &ast.BlockStatement{
			BaseNode: ast.BaseNode{Token: lexer.Token{Type: lexer.BEGIN, Literal: "begin"}},
			Statements: []ast.Statement{
				&ast.ReturnStatement{
					BaseNode: ast.BaseNode{
						Token: lexer.Token{Type: lexer.IDENT, Literal: "Result", Pos: pos(2, 3)},
					},
					ReturnValue: &ast.IntegerLiteral{
						BaseNode: ast.BaseNode{
							Token: lexer.Token{Type: lexer.INT, Literal: "42", Pos: pos(2, 13)},
						},
						Value: 42,
					},
				},
			},
		},
	}

	// Create call expression: abs()
	callAbs := &ast.CallExpression{
		BaseNode: ast.BaseNode{
			Token: lexer.Token{Type: lexer.LPAREN, Literal: "(", Pos: pos(3, 4)},
		},
		Function: &ast.Identifier{
			BaseNode: ast.BaseNode{
				Token: lexer.Token{Type: lexer.IDENT, Literal: "abs", Pos: pos(3, 1)},
			},
			Value: "abs",
		},
		Arguments: []ast.Expression{},
	}

	program := &ast.Program{
		Statements: []ast.Statement{
			&ast.VarDeclStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.VAR, Literal: "var", Pos: pos(1, 1)},
				},
				Names: []*ast.Identifier{absIdent},
				Value: lambda,
			},
			&ast.ExpressionStatement{
				BaseNode: ast.BaseNode{
					Token: lexer.Token{Type: lexer.IDENT, Literal: "abs", Pos: pos(3, 1)},
				},
				Expression: callAbs,
			},
		},
	}

	chunk := compileProgram(t, program)

	// Check that the bytecode uses OpCallIndirect (not OpCall with builtin)
	// because the local variable "abs" shadows the builtin function
	hasCallIndirect := false
	hasBuiltinCall := false
	for _, inst := range chunk.Code {
		switch inst.OpCode() {
		case OpCallIndirect:
			hasCallIndirect = true
		case OpCall:
			// Check if this is calling a builtin named "abs"
			// OpCall B() is a constant index - we need to check if it's a BuiltinValue
			constIdx := inst.B()
			if int(constIdx) < len(chunk.Constants) {
				if chunk.Constants[constIdx].Type == ValueBuiltin {
					hasBuiltinCall = true
				}
			}
		}
	}

	if !hasCallIndirect {
		t.Errorf("expected OpCallIndirect for shadowed builtin call, but found none")
	}
	if hasBuiltinCall {
		t.Errorf("did not expect OpCall with builtin constant - local variable should shadow builtin")
	}
}

func TestCompiler_UnsafeRoutineCalls(t *testing.T) {
	const decl = "procedure Q; begin PrintLn(42); end;\n"
	for _, tc := range []struct {
		name, body, wantErr string
	}{
		{"grouped bare", "((q));", `implicit call to "q" is not supported in bytecode mode at 2:3`},
		{"bare in routine", "procedure P; begin\n  Q; end;", `implicit call to "Q" is not supported in bytecode mode at 3:3`},
		{"grouped bare recursion", "procedure P; begin\n  ((p)); end;", `implicit call to "p" is not supported in bytecode mode at 3:5`},
		// The parent's index for Q is valid in P's constant pool but points to the integer 3.
		{"index collision", "procedure P; begin PrintLn(3);\n  q(); end;", `direct call to "q" inside a routine is not supported in bytecode mode at 3:3`},
		{"lambda", "var f := lambda begin\n  Q(); end;", `direct call to "Q" inside a routine is not supported in bytecode mode at 3:3`},
		{"routine reference", "var f := Q; f();", ""},
		{"shadowed indirect", "procedure P; begin var q := lambda begin PrintLn(7); end; Q(); end;", ""},
		{"captured shadow", "procedure P(q: Integer); begin var f := lambda begin Q; end; end;", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := parser.New(lexer.New(decl + tc.body))
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatal(p.Errors())
			}
			chunk, err := NewCompiler("test").Compile(program)
			if tc.wantErr == "" {
				if err != nil || chunk == nil {
					t.Fatalf("Compile() returned chunk %v, error %v", chunk, err)
				}
				return
			}
			if chunk != nil || err == nil || err.Error() != "bytecode compile error: "+tc.wantErr {
				t.Errorf("Compile() returned chunk %v, error %v, want nil chunk and %q", chunk, err, tc.wantErr)
			}
		})
	}
}

func TestCompiler_BareCallStatements(t *testing.T) {
	const (
		class  = "type T = class x: Integer; procedure Q; begin PrintLn(42); end; end;\nvar o := new T;\n"
		lambda = "var f := lambda begin PrintLn(42); end;\n"
		helper = "type H = helper for Integer procedure Q; end;\nprocedure H.Q; begin PrintLn(42); end;\nvar i := 3;\n"
	)
	for _, tc := range []struct {
		name, source, wantErr string
	}{
		{"builtin", "PrintLn;", `implicit call to "PrintLn" is not supported in bytecode mode at 1:1`},
		{"builtin in routine", "procedure P; begin\n  Randomize; end;", `implicit call to "Randomize" is not supported in bytecode mode at 2:3`},
		{"method", class + "(o.Q);", `implicit call to "Q" is not supported in bytecode mode at 3:4`},
		{"routine variable", lambda + "f;", `implicit call to "f" is not supported in bytecode mode at 2:1`},
		{"local routine variable", "procedure P; begin " + lambda + "\n  f; end;", `implicit call to "f" is not supported in bytecode mode at 3:3`},
		{"field", class + "o.x;", ""},
		{"primitive helper", helper + "i.Q;", ""},
		{"exception object", "try PrintLn(1); except ExceptObject; end;", ""},
		{"shadowed builtin", "procedure P(PrintLn: Integer); begin PrintLn; end;", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := parser.New(lexer.New(tc.source))
			program := p.ParseProgram()
			if len(p.Errors()) != 0 {
				t.Fatal(p.Errors())
			}
			analyzer := semantic.NewAnalyzer()
			if err := analyzer.Analyze(program); err != nil {
				t.Fatal(err)
			}
			compiler := NewCompiler("test")
			compiler.SetSemanticInfo(analyzer.GetSemanticInfo())
			chunk, err := compiler.Compile(program)
			if tc.wantErr == "" {
				if err != nil {
					t.Fatalf("Compile() error = %v", err)
				}
				return
			}
			if chunk != nil || err == nil || err.Error() != "bytecode compile error: "+tc.wantErr {
				t.Errorf("Compile() returned chunk %v, error %v, want nil chunk and %q", chunk, err, tc.wantErr)
			}
		})
	}
}
