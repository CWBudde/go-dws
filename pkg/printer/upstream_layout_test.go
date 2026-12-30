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

func TestUpstreamLambdaWidth(t *testing.T) {
	// The assignment and trailing END are on the same line as the call.
	arg := "'" + strings.Repeat("x", 58) + "'"
	checkUpstreamCases(t, []formatCase{
		{"at", "f:=lambda F(" + arg + ") end;", "f := lambda F(" + arg + ") end;\n"},
		{"above", "ff:=lambda F(" + arg + ") end;", "ff := lambda\n\tF(" + arg + ")\nend;\n"},
	})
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

func TestUpstreamConditionalWidth(t *testing.T) {
	// The semicolon is column 80 or 81. A flat trailing call and its
	// enclosing condition must make the same decision on the first pass.
	arg := strings.Repeat("a", 55)
	checkUpstreamCases(t, []formatCase{
		{"at", "x:=if b then c else F(" + arg[1:] + ");", "x := if b then c else F(" + arg[1:] + ");\n"},
		{"over", "x:=if b then c else F(" + arg + ");", "x := if b then\n\t\tc\n\telse F(" + arg + ");\n"},
		{"no semicolon", "x:=if b then c else F(" + arg + ")", "x := if b then c else F(" + arg + ")\n"},
		{"separate semicolon", "x:=if b then c else F(x)\n;", "x := if b then c else F(x)\n;\n"},
		{"comment before terminator", "x:=if b then c else F(x) // keep\n;", "x := if b then c else F(x) // keep\n;\n"},
	})
}

func TestUpstreamLongRows(t *testing.T) {
	a, b := strings.Repeat("A", 36), strings.Repeat("B", 36)
	checkUpstreamCases(t, []formatCase{
		{"imports", "uses " + a + "," + b + ",C;", "uses\n\t" + a + ", " + b + ",\n\tC;\n"},
		{"explicit rows", "uses " + a + ",\n" + b + ",C;", "uses\n\t" + a + ",\n\t" + b + ", C;\n"},
		{"binary chain", "x:=" + a + " or " + b + " or C;", "x := " + a + " or " + b + " or C;\n"},
	})
}

func TestUpstreamMixedEndings(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"joined LF before comment", "if b then\nbegin // test\r\nq;end;", "if b then begin // test\r\n\tq;\r\nend;\r\n"},
		{"joined CRLF before comment", "if b then\r\nbegin // test\nq;end;", "if b then begin // test\n\tq;\nend;\n"},
		{"leading whitespace", "\nabc:=1; //z\r\nq;", "abc := 1; //z\r\nq;\r\n"},
		{"preserved literal", "\ns:=\"a\r\nb\";t:=1;", "s := \"a\r\nb\";\r\nt := 1;\r\n"},
		{"multiline comment", "if b then\nbegin (*a\r\nb*)q;end;", "if b then begin (*a\r\nb*)\r\n\tq;\r\nend;\r\n"},
		{"directives", "if b then\nbegin {$IFDEF A}\r\nx;{$ENDIF}q;end;", "if b then begin {$IFDEF A}\r\nx;{$ENDIF}q;\r\nend;\r\n"},
		{"generated first break", "begin\nx; //x\r\ny;end;", "begin\n\tx; //x\r\n\ty;\nend;\n"},
	})
}
