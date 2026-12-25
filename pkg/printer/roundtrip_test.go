package printer_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
	"github.com/cwbudde/go-dws/pkg/token"
)

// The AST printer must work on its own, before the CLI restores trivia and
// the optional final statement separator from the original source.
func TestProgramRoundTrip(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, compact, output string }{
		{"grouping", "PrintLn(8-(4-1));", "PrintLn(8 - (4 - 1))", "5\n"},
		{"membership and strings", "if 1 not in [0,2] then PrintLn('a'#0'b', - -1);",
			`if 1 not in [0,2]then PrintLn("a"#0"b",- -1)`, "a\x00b1\n"},
		{"escaped keyword", "var &begin:=1; if &begin=1 then PrintLn(&begin);",
			"var &begin:=1;if &begin = 1 then PrintLn(&begin)", "1\n"},
		{"escaped contextual keyword", "var &step:=1; PrintLn(&step);", "var &step:=1;PrintLn(&step)", "1\n"},
		{"escaped unicode", "var &π:=1; PrintLn(&π);", "var &π:=1;PrintLn(&π)", "1\n"},
		{"contextual keyword", "var step:=1; PrintLn(step);", "var step:=1;PrintLn(step)", "1\n"},
		{"escaped variable type", "type &end = Integer; var x: &end := 1; PrintLn(x);",
			"type &end=Integer;var x:&end:=1;PrintLn(x)", "1\n"},
		{"escaped routine types", "type &for = Integer; function F(n: &for): &for; begin Result:=n; end; PrintLn(F(2));",
			"type &for=Integer;function F(n:&for): &for;begin Result:=n;end;PrintLn(F(2))", "2\n"},
		{"escaped element type", "type &array = Integer; var a: array of &array := [1,2]; PrintLn(a[1]);",
			"type &array=Integer;var a:array of &array:=[1,2];PrintLn(a[1])", "2\n"},
		{"escaped alias", "type &type = Integer; type T = &type; var x:T:=3; PrintLn(x);",
			"type &type=Integer;type T=&type;var x:T:=3;PrintLn(x)", "3\n"},
		{"final variable", "var x:=1;", "var x:=1;", ""},
		{"optional constant terminator", "const x=1", "const x=1", ""},
		{"final routine", "procedure P; export 'a'; begin end;", "procedure P; export 'a';begin end;", ""},
		{"bodyless export", "procedure P; external 'host'; export; PrintLn(1);",
			"procedure P; external 'host'; export;PrintLn(1)", "1\n"},
		{"forward export", "procedure P; forward; export 'a'; procedure P; begin end; P;",
			"procedure P; forward; export 'a';procedure P;begin end;P", ""},
		{"final helper", "type H = helper for Integer end;", "type H=helper for Integer end;", ""},
		{"final operator", "function F(a:TObject;b:TObject):Integer; begin end; operator + (TObject,TObject):Integer uses F;",
			"function F(a:TObject;b:TObject): Integer;begin end;operator+(TObject,TObject):Integer uses F;", ""},
		{"final class", "type T = class end;", "type T=class end;", ""},
		{"final alias", "type T = Integer;", "type T=Integer;", ""},
		{"final record", "type T = record x: Integer; end;", "type T=record x:Integer;end;", ""},
		{"final interface", "type I = interface end;", "type I=interface end;", ""},
		{"final array", "type T = array of Integer;", "type T=array of Integer;", ""},
		{"final enum", "type T = (a,b);", "type T=(a,b);", ""},
		{"final set", "type T = (a,b); type S = set of T;", "type T=(a,b);type S=set of T;", ""},
		{"inline for", "for var i:=3 downto 1 step 2 do PrintLn(i);",
			"for var i:=3 downto 1 step 2 do PrintLn(i)", "3\n1\n"},
		{"declared for", "var i:Integer; for i:=1 to 2 do PrintLn(i);",
			"var i:Integer;for i:=1 to 2 do PrintLn(i)", "1\n2\n"},
		{"inline for in", "for var i in [3,5,7] step 2 do PrintLn(i);",
			"for var i in[3,5,7]step 2 do PrintLn(i)", "3\n7\n"},
		{"declared for in", "var i:Integer; for i in [3,5,7] step 2 do PrintLn(i);",
			"var i:Integer;for i in[3,5,7]step 2 do PrintLn(i)", "3\n7\n"},
		{"empty for", "for var i := 1 to 3 do ;", "for var i:=1 to 3 do;", ""},
		{"empty for in", "for var i in [3,5,7] step 2 do;", "for var i in[3,5,7]step 2 do;", ""},
		{"empty while", "while False do;", "while False do;", ""},
		{"implicit empty then", "if False then", "if False then", ""},
		{"empty then", "if False then;", "if False then;", ""},
		{"empty else", "if False then PrintLn(1) else;", "if False then PrintLn(1)else;", ""},
		{"empty for before else", "if False then for var i:=1 to 2 do; else PrintLn(1);",
			"if False then for var i:=1 to 2 do;else PrintLn(1)", "1\n"},
		{"empty while before else", "if False then while False do; else PrintLn(1);",
			"if False then while False do;else PrintLn(1)", "1\n"},
		{"empty then before else", "if False then; else PrintLn(1);",
			"if False then;else PrintLn(1)", "1\n"},
		{"implicit empty then before else", "if False then else PrintLn(1);",
			"if False then else PrintLn(1)", "1\n"},
		{"nested empty loop", "if True then for var i:=1 to 2 do while False do;",
			"if True then for var i:=1 to 2 do while False do;", ""},
		{"nested repeat", "repeat repeat PrintLn(1) until true; until true;",
			"repeat repeat PrintLn(1)until true;until true", "1\n"},
		{"two blocks", "var n:=0; repeat begin Inc(n); end; begin PrintLn(n); end; until n=1;",
			"var n:=0;repeat begin Inc(n);end;begin PrintLn(n);end;until n = 1", "1\n"},
		{"empty repeat with semicolon", "repeat ; until true;", "repeat;until true", ""},
		{"empty repeat", "repeat until true;", "repeat until true", ""},
		{"repeat call", "repeat PrintLn(1) until true;", "repeat PrintLn(1)until true", "1\n"},
		{"terminated repeat call", "repeat PrintLn(1); until true;", "repeat PrintLn(1);until true", "1\n"},
		{"repeat assignment", "var i:=0; repeat i+=1 until i=2; PrintLn(i);",
			"var i:=0;repeat i+=1 until i = 2;PrintLn(i)", "2\n"},
		{"terminated repeat assignment", "var i:=0; repeat i+=1; until i=2; PrintLn(i);",
			"var i:=0;repeat i+=1;until i = 2;PrintLn(i)", "2\n"},
		{"repeat block", "repeat begin PrintLn(1); end until true;",
			"repeat begin PrintLn(1);end until true", "1\n"},
		{"terminated repeat block", "repeat begin PrintLn(1); end; until true;",
			"repeat begin PrintLn(1);end;until true", "1\n"},
		{"repeat statements", "var i:=0; repeat i+=1; PrintLn(i); until i=2;",
			"var i:=0;repeat i+=1;PrintLn(i);until i = 2", "1\n2\n"},
		{"repeat starting with block", "repeat begin PrintLn(1); end; PrintLn(2) until true;",
			"repeat begin PrintLn(1);end;PrintLn(2)until true", "1\n2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tree := parseAndRunProgram(t, engine, tc.source, tc.output)
			want := programShape(tree)
			for _, opts := range []printer.Options{printer.DetailedOptions(), printer.CompactOptions(), printer.MultilineOptions()} {
				t.Run(opts.Style.String(), func(t *testing.T) {
					p := printer.New(opts)
					printed := p.Print(tree)
					if opts.Style == printer.StyleCompact && printed != tc.compact {
						t.Errorf("compact output %q, want %q", printed, tc.compact)
					}
					reparsed := parseAndRunProgram(t, engine, printed, tc.output)
					if got := programShape(reparsed); !slices.Equal(got, want) {
						t.Errorf("changed AST for %q:\n got %v\nwant %v", printed, got, want)
					}
					if again := p.Print(reparsed); again != printed {
						t.Errorf("second print changed %q to %q", printed, again)
					}
				})
			}
		})
	}
}

func parseAndRunProgram(t *testing.T, engine *dwscript.Engine, source, output string) *ast.Program {
	t.Helper()
	tree, err := engine.Parse(source)
	if err != nil {
		t.Fatalf("parse %q: %v", source, err)
	}
	result, err := engine.Eval(source)
	if err != nil {
		t.Fatalf("run %q: %v", source, err)
	}
	if result.Output != output {
		t.Errorf("run %q: got %q, want %q", source, result.Output, output)
	}
	return tree
}

// Compare parsed nodes in traversal order, including explicit grouping,
// operand counts and decoded values. Positions and literal spelling can change.
type programNode struct {
	value any
	kind  string
}

func programShape(tree *ast.Program) []programNode {
	var nodes []programNode
	ast.Inspect(tree, func(node ast.Node) bool {
		nodes = append(nodes, programNode{kind: fmt.Sprintf("%T", node), value: nodeValue(node)})
		return true
	})
	return nodes
}

func nodeValue(node ast.Node) any {
	switch n := node.(type) {
	case *ast.Program:
		return len(n.Statements)
	case *ast.BlockStatement:
		return struct {
			Statements int
			Explicit   bool
		}{len(n.Statements), n.EndPos.IsValid()}
	case *ast.EmptyStatement:
		return n.Token.Type
	case *ast.RepeatStatement:
		return n.HasTrailingSemicolon
	case *ast.ForStatement:
		return struct {
			Direction    ast.ForDirection
			Inline, Step bool
		}{n.Direction, n.InlineVar, n.Step != nil}
	case *ast.ForInStatement:
		return [2]bool{n.InlineVar, n.Step != nil}
	case *ast.FunctionDecl:
		return exportMetadataOf(n)
	case *ast.AssignmentStatement:
		return n.Operator
	case *ast.CallExpression:
		return len(n.Arguments)
	case *ast.ArrayLiteralExpression:
		return len(n.Elements)
	case *ast.SetLiteral:
		return len(n.Elements)
	case *ast.BinaryExpression:
		return n.Operator
	case *ast.UnaryExpression:
		return n.Operator
	default:
		return literalValue(node)
	}
}

func literalValue(node ast.Node) any {
	switch n := node.(type) {
	case *ast.Identifier:
		return struct {
			Name  string
			Token token.TokenType
		}{n.Value, n.Token.Type}
	case *ast.TypeAnnotation:
		return n.Name
	case *ast.IntegerLiteral:
		return n.Value
	case *ast.FloatLiteral:
		return n.Value
	case *ast.BooleanLiteral:
		return n.Value
	case *ast.StringLiteral:
		return n.Value
	case *ast.CharLiteral:
		return n.Value
	default:
		return nil
	}
}
