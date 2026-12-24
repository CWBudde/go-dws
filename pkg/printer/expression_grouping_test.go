package printer_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

type groupingCase struct {
	name               string
	synthetic          ast.Expression
	expression, output string
}

func TestExpressionGrouping(t *testing.T) {
	// A parsed tree retains explicit grouping. Synthesized operands lack
	// those GroupedExpression nodes, so the printer must restore them.
	num, binary, unary := ast.NewTestIntegerLiteral, ast.NewTestBinaryExpression, ast.NewTestUnaryExpression
	conditional := &ast.IfExpression{
		Condition:   ast.NewTestBooleanLiteral(true),
		Consequence: num(1),
		Alternative: num(2),
	}
	checkGroupings(t, "", []groupingCase{
		{"explicit groups", nil, "((8 - (4 - 1)))", "5"},
		{"prefix membership", nil, "not (1 in [0])", "True"},
		{"infix membership", nil, "1 not in [0,2]", "True"},
		{"infix type comparison", nil, "true not is false", "True"},
		{"membership and equality", nil, "1 not in [0] = true", "True"},
		{"parsed comparisons", nil, "(1 < 2) = (3 > 2)", "True"},
		{"conditional on left", binary(conditional, "+", num(3)), "(if true then 1 else 2) + 3", "4"},
		{"conditional ends sum", binary(binary(num(1), "+", conditional), "+", num(3)), "(1 + if true then 1 else 2) + 3", "5"},
		{"conditional on right", nil, "3 + if true then 1 else 2", "4"},
		{"left subtraction", binary(binary(num(8), "-", num(4)), "-", num(1)), "8 - 4 - 1", "3"},
		{"right subtraction", binary(num(8), "-", binary(num(4), "-", num(1))), "8 - (4 - 1)", "5"},
		{"right division", binary(num(48), "/", binary(num(6), "/", num(2))), "48 / (6 / 2)", "16"},
		{"lower precedence", binary(binary(num(2), "+", num(3)), "*", num(4)), "(2 + 3) * 4", "20"},
		{"higher precedence", binary(num(2), "+", binary(num(3), "*", num(4))), "2 + 3 * 4", "14"},
		{"nested equality", binary(ast.NewTestBooleanLiteral(true), "=", binary(num(1), "=", num(1))), "true = (1 = 1)", "True"},
		{"ordered comparison", binary(ast.NewTestBooleanLiteral(true), "=", binary(num(1), "<", num(2))), "true = 1 < 2", "True"},
		{"unary minus", unary("-", binary(num(5), "-", num(2))), "-(5 - 2)", "-3"},
		{"unary not", unary("not", binary(num(1), "=", num(2))), "not (1 = 2)", "True"},
		{"index receiver", &ast.IndexExpression{Left: binary(ast.NewTestStringLiteral("ab"), "+", ast.NewTestStringLiteral("cd")), Index: num(3)}, "(\"ab\" + \"cd\")[3]", "c"},
		{"member receiver", &ast.MemberAccessExpression{Object: binary(num(1), "+", num(2)), Member: ast.NewTestIdentifier("ToString")}, "(1 + 2).ToString", "3"},
		{"synthetic membership", unary("not", binary(num(1), "in", &ast.SetLiteral{Elements: []ast.Expression{num(0)}})), "not (1 in [0])", "True"},
	})
}

func TestIsComparisonGrouping(t *testing.T) {
	const setup = "type TRec = record value: Integer; end; var obj: TRec; obj.value := 1; var x := 1; "
	checkGroupings(t, setup, []groupingCase{
		{"qualified value", nil, "true is obj.value > 0", "True"},
		{"negated qualified value", nil, "true not is obj.value > 0", "False"},
		{"literal value", nil, "true is 1 > 0", "True"},
		{"identifier comparison", &ast.IsExpression{
			Left:  ast.NewTestBooleanLiteral(true),
			Right: ast.NewTestBinaryExpression(ast.NewTestIdentifier("x"), ">", ast.NewTestIntegerLiteral(0)),
		}, "true is (x > 0)", "True"},
		{"less than value", nil, "true is x < 2", "True"},
	})
}

// A conditional value operand ends each type operator, so an operator that
// follows would otherwise be read into its else branch.
func TestTypeOperatorConditionalGrouping(t *testing.T) {
	const setup = "type IFoo = interface end; type TFoo = class(TObject, IFoo) end; type TFooClass = class of TFoo; " +
		"var obj := new TFoo; var cls: TFooClass := TFoo; var intf: IFoo := obj; "
	name, boolean := ast.NewTestIdentifier, ast.NewTestBooleanLiteral
	conditional := func(value ast.Expression) ast.Expression {
		return &ast.IfExpression{Condition: boolean(true), Consequence: value, Alternative: value}
	}
	equals := func(left, right ast.Expression) ast.Expression {
		return ast.NewTestBinaryExpression(left, "=", right)
	}
	checkGroupings(t, setup, []groupingCase{
		{"is", equals(&ast.IsExpression{Left: boolean(true), Right: conditional(boolean(false))}, boolean(false)),
			"(true is if true then false else false) = false", "True"},
		{"as", equals(&ast.AsExpression{Left: name("obj"), Right: conditional(name("cls"))}, name("obj")),
			"(obj as if true then cls else cls) = obj", "True"},
		{"as receiver", &ast.MemberAccessExpression{
			Object: &ast.AsExpression{Left: name("obj"), Right: conditional(name("cls"))},
			Member: name("ClassName"),
		}, "(obj as if true then cls else cls).ClassName", "TFoo"},
		{"implements", equals(&ast.ImplementsExpression{Left: name("obj"), Right: conditional(name("intf"))}, boolean(true)),
			"(obj implements if true then intf else intf) = true", "True"},
		{"named targets", equals(&ast.ImplementsExpression{
			Left:       &ast.AsExpression{Left: name("obj"), TargetType: &ast.TypeAnnotation{Name: "TFooClass"}},
			TargetType: &ast.TypeAnnotation{Name: "IFoo"},
		}, boolean(true)), "obj as TFooClass implements IFoo = true", "True"},
	})
}

func checkGroupings(t *testing.T, setup string, cases []groupingCase) {
	t.Helper()
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	checkOutput := func(t *testing.T, source, want string) {
		t.Helper()
		result, err := engine.Eval(setup + source)
		if err != nil {
			t.Fatalf("run %q: %v", source, err)
		}
		if result.Output != want+"\n" {
			t.Errorf("run %q: got %q, want %q", source, result.Output, want+"\n")
		}
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := "PrintLn(" + tc.expression + ")"
			checkOutput(t, source, tc.output)
			var node ast.Node
			if tc.synthetic == nil {
				program, err := engine.Parse(source)
				if err != nil {
					t.Fatal(err)
				}
				node = program
			} else {
				node = ast.NewTestCallExpression(ast.NewTestIdentifier("PrintLn"), []ast.Expression{tc.synthetic})
			}
			for _, style := range []printer.Style{printer.StyleDetailed, printer.StyleCompact, printer.StyleMultiline} {
				t.Run(style.String(), func(t *testing.T) {
					p := printer.New(printer.Options{Style: style})
					got := p.Print(node)
					want := source
					if style != printer.StyleCompact {
						want = strings.ReplaceAll(source, ",", ", ")
					}
					if got != want {
						t.Errorf("printed %q, want %q", got, want)
					}
					checkOutput(t, got, tc.output)
					reparsed, err := engine.Parse(got)
					if err != nil {
						t.Fatal(err)
					}
					if again := p.Print(reparsed); again != got {
						t.Errorf("second print changed %q to %q", got, again)
					}
				})
			}
		})
	}
}
