package printer_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestPrint_UnitNamespace(t *testing.T) {
	const header = "unit namespace Lib.Old deprecated 'it''s old';"
	for _, source := range []string{header, "unit namespace Lib.Old; deprecated 'it''s old';"} {
		p := parser.New(lexer.New(source))
		tree := p.ParseProgram()
		if len(p.Errors()) != 0 {
			t.Fatal(p.Errors())
		}
		for _, got := range []string{tree.Statements[0].String(), printer.New(printer.DefaultOptions()).Print(tree)} {
			if !strings.HasPrefix(got, header) {
				t.Fatalf("lost namespace header in %q", got)
			}
		}
	}
}
