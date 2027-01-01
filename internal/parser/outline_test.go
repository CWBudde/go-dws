package parser

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// UCodeDOMTests accepts a final declaration as a fragment. The compiler
// requires a terminator. Neither path should ignore a missing separator
// between declarations or a missing value, type, or class body terminator.
func TestOutlineDeclarationEnd(t *testing.T) {
	for _, code := range []string{
		"type T = class end", "type T = class(TBase, ITest)", "type T = class F: Integer end", "type T = class F: Integer; readonly; end",
		"type TClass = class of TObject", "type T = (a,b)", "type T = array[0..1] of Byte", "type T = array[Integer] of String",
		"var a: array of String", "var a = not True", "type Z = Integer", "type T = record X: Integer end", "type T = set of Integer",
		"type T = interface end", "type T = procedure", "type T = function: Integer",
		"type T = class procedure P end;", "type T = class property X: Integer read F end;",
		"procedure P", "function F: Integer", "procedure P;", "procedure P; begin end",
	} {
		t.Run(code, func(t *testing.T) {
			compiler := New(lexer.New(code))
			compiler.ParseProgram()
			if len(compiler.Errors()) == 0 {
				t.Errorf("compiler accepted unterminated declaration")
			}
			outline := NewForOutline(code)
			prog := outline.ParseProgram()
			if len(outline.Errors()) > 0 || len(prog.Statements) != 1 {
				t.Errorf("outline: got %d statements and %v", len(prog.Statements), outline.Errors())
				return
			}
			if end := prog.End().Offset; end != len(code) {
				t.Errorf("end offset %d, want %d", end, len(code))
			}
		})
	}
}

func TestOutlineDeclarationControls(t *testing.T) {
	for _, code := range []string{
		"type T = class F: Integer",
		"type T = class F: Integer G: Integer; end;",
		"type T = class(Missing", "type T = array of", "type T = class of", "var a := ;", "var a := 1 var b:=2;",
		"type T = interface", "type T = function:", "type T = class procedure P procedure Q; end;",
		"procedure P(", "procedure P; begin", "procedure P; var x: Integer;", "procedure P; begin end procedure Q;",
	} {
		p := NewForOutline(code)
		p.ParseProgram()
		if len(p.Errors()) == 0 {
			t.Errorf("missing error for %q", code)
		}
	}
	const code = "type T = class F: Integer; end; var a: array of String;"
	for _, p := range []*Parser{New(lexer.New(code)), NewForOutline(code)} {
		program := p.ParseProgram()
		if len(p.Errors()) != 0 || len(program.Statements) != 2 {
			t.Fatalf("control: %v, %v", program.Statements, p.Errors())
		}
		cl, ok := program.Statements[0].(*ast.ClassDecl)
		if !ok || len(cl.Fields) != 1 || cl.Fields[0].Name.Value != "F" {
			t.Errorf("field lost in %v", program.Statements[0])
		}
	}
}
