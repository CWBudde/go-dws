package printer_test

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/printer"
)

// A printer that drops brackets or moves a constructor past the next
// declaration can still emit valid syntax. Check the owners after reparsing.
func TestMemberAttributeFormatting(t *testing.T) {
	const source = `type [Mark(1)] T = class
  published
    [Mark(2)][Mark(3)] F: Integer;
    [Mark(4)] property Item: Integer read F;
    [Mark()] class procedure P; static;
end;`
	for _, opts := range []printer.Options{printer.DetailedOptions(), printer.UpstreamOptions()} {
		t.Run(opts.Style.String(), func(t *testing.T) {
			got, err := printer.FormatSource(source, opts)
			if err != nil {
				t.Fatal(err)
			}
			again, err := printer.FormatSource(got, opts)
			if err != nil || got != again {
				t.Fatalf("unstable formatting %v\n%s\n%s", err, got, again)
			}
			tree := frontend.Parse(got)
			if tree.HasFatalDiagnostics() {
				t.Fatal(tree.DiagnosticStrings())
			}
			var targets []string
			var names []string
			ast.Inspect(tree.Program, func(n ast.Node) bool {
				switch a := n.(type) {
				case *ast.Identifier:
					for _, attr := range a.Attributes {
						mark := a.Value
						for _, arg := range attr.(*ast.NewExpression).Arguments {
							mark += arg.TokenLiteral()
						}
						targets = append(targets, mark)
					}
				case *ast.NewExpression:
					names = append(names, a.ClassName.Value)
				}
				return true
			})
			slices.Sort(targets)
			if !slices.Equal(targets, []string{"F2", "F3", "Item4", "P", "T1"}) || !slices.Equal(names, []string{"Mark", "Mark", "Mark", "Mark", "Mark"}) {
				t.Fatalf("targets %q, constructors %q\n%s", targets, names, got)
			}
		})
	}
}

func TestAttributeGroupFormatting(t *testing.T) {
	for _, source := range []string{
		"type [Mark] T=class(TObject);",
		"type T=class published [Mark] property Value: Integer; end;",
		"type T=class published [Mark] class property Value: Integer; end;",
		"type T=class private FValue:Integer; published [Mark] property Value:Integer; end;",
		"type [Mark] T=class; type T=class end;",
		"type T=class [Mark(1)] F, G: Integer; [Mark(1)] H: Integer; end;",
		"type [Mark(1)] T=class [Mark] class var A, B: Integer; end;",
	} {
		for _, o := range []printer.Options{printer.DetailedOptions(), printer.UpstreamOptions()} {
			got, err := printer.FormatSource(source, o)
			if err != nil {
				t.Errorf("%s %q: %v", o.Style, source, err)
				continue
			}
			again, err := printer.FormatSource(got, o)
			if err != nil || got != again {
				t.Errorf("%s: unstable %q: %q, %v", o.Style, got, again, err)
			}
		}
	}
}
