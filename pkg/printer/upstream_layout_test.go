package printer_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestUpstreamLayout(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"statements", "var a:=1;a:=a+1;", "var a := 1;\na := a + 1;\n"},
		{"empty block", "begin end;", "begin\nend;\n"},
		{"case", "BeGiN MyVar:=true;END;", "begin\n\tMyVar := True;\nend;\n"},
		{"contextual identifier", "var Step:=False;MyObject.Step:=Step;", "var Step := False;\nMyObject.Step := Step;\n"},
		{"blank lines", "a;\n\n\nb", "a;\n\nb\n"},
		{"trailing whitespace", "  a; \t \n\n \t", "a;\n"},
		{"CRLF", "begin a;\r\n b;end;", "begin\r\n\ta;\r\n\tb;\r\nend;\r\n"},
		{"nested", "begin a:=2;begin b:=3; end;end;", "begin\n\ta := 2;\n\tbegin\n\t\tb := 3;\n\tend;\nend;\n"},
	})
	spaces := printer.UpstreamOptions()
	spaces.UseSpaces, spaces.IndentWidth = true, 2
	checkUpstream(t, formatCase{"spaces", "BeGiN MyVar:=true;END;", "begin\n  MyVar := True;\nend;\n"}, spaces)
}

func TestUpstreamWidth(t *testing.T) {
	// F('...'); costs six columns without its string contents.
	for _, tt := range []struct {
		name, content string
		wrap          bool
	}{
		{"below", strings.Repeat("x", 73), false},
		{"at", strings.Repeat("x", 74), false},
		{"above", strings.Repeat("x", 75), true},
		{"BMP at", strings.Repeat("π", 74), false},
		{"surrogate pairs at", strings.Repeat("🌍", 37), false},
		{"surrogate pairs above", strings.Repeat("🌍", 37) + "π", true},
		{"tabs at", strings.Repeat("\t", 24) + "ab", false},
		{"tabs above", strings.Repeat("\t", 25), true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			arg := "'" + tt.content + "'"
			source := "F(" + arg + ");"
			want := source + "\n"
			if tt.wrap {
				want = "F(\n\t" + arg + "\n);\n"
			}
			checkUpstream(t, formatCase{tt.name, source, want}, printer.UpstreamOptions())
		})
	}
	arg := strings.Repeat("x", 74)
	checkUpstreamCases(t, []formatCase{
		{"group at", "F(a," + arg[:73] + ");", "F(a, " + arg[:73] + ");\n"},
		{"group over", "F(a," + arg + ");", "F(\n\ta,\n\t" + arg + "\n);\n"},
		{"indented at", "begin F(" + arg[:73] + ");end;", "begin\n\tF(" + arg[:73] + ");\nend;\n"},
		{"indented over", "begin F(" + arg + ");end;", "begin\n\tF(\n\t\t" + arg + "\n\t);\nend;\n"},
	})
}

func TestUpstreamOtherFormats(t *testing.T) {
	p := parser.New(lexer.New("var i:=1; PrintLn(i);"))
	tree := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatal(p.Errors())
	}
	for _, opts := range []printer.Options{printer.TreeOptionsVerbose(), printer.JSONOptionsVerbose()} {
		want := printer.New(opts).Print(tree)
		opts.Style = printer.StyleUpstream
		if got := printer.New(opts).Print(tree); got != want {
			t.Errorf("%s changed from %q to %q", opts.Format, want, got)
		}
	}
	if got := printer.CompactPrinter().Print(tree); got != "var i:=1;PrintLn(i)" {
		t.Errorf("compact tokens: %q", got)
	}
	if got := printer.New(printer.UpstreamOptions()).Print(tree); got != "var i := 1;\nPrintLn(i)\n" {
		t.Errorf("AST source layout: %q", got)
	}
}
