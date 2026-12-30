package printer_test

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

// The named groups through IfThenExpr come from UAutoFormatTests.
func TestUpstreamControl(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"SimpleBeginEndBlocks/one", "Begin i:=2;END;", "begin\n\ti := 2;\nend;\n"},
		{"SimpleBeginEndBlocks/nested", "beGin var i := 1;Begin i:=2;END; end;", "begin\n\tvar i := 1;\n\tbegin\n\t\ti := 2;\n\tend;\nend;\n"},
		{"SimpleBeginEndBlocks/names", "beginning:=1;begin ending:=2;end;\n", "beginning := 1;\nbegin\n\tending := 2;\nend;\n"},
		{"SimpleRepeat", "rePeat i+=1; until i>=10;", "repeat\n\ti += 1;\nuntil i >= 10;\n"},
		{"SimpleWhile/one", "While i>0 do i-=1;Done()", "while i > 0 do\n\ti -= 1;\nDone()\n"},
		{"SimpleWhile/block", "While i>0 do begin i-=1;end;Done()", "while i > 0 do begin\n\ti -= 1;\nend;\nDone()\n"},
		{"SimpleIfThenElse/one", "if b then doit() else dont();done()", "if b then\n\tdoit()\nelse dont();\ndone()\n"},
		{"SimpleIfThenElse/nested", "if b then begin if not b then begin end else begin end end", "if b then begin\n\tif not b then begin\n\tend else begin\n\tend\nend\n"},
		{"SimpleIfThenElse/loop", "for a in b do if c then d;", "for a in b do\n\tif c then\n\t\td;\n"},
		{"CaseOf/range", "case a of -1..+1:b end\n", "case a of\n\t-1..+1 : b\nend\n"},
		{"CaseOf/else", "case a of 1,2:b;3:c;else d()end;", "case a of\n\t1, 2 : b;\n\t3 : c;\nelse\n\td()\nend;\n"},
		{"ForLoop", "for i:=1 to 9 do PrintLn(i);\n", "for i := 1 to 9 do\n\tPrintLn(i);\n"},
		{"NormalizeBeginEnd", "if 1 then\nbegin\nfoo\nend", "if 1 then begin\n\tfoo\nend\n"},
		{"FuncCalls", "if a then b(0)\nelse c(1)", "if a then\n\tb(0)\nelse c(1)\n"},
		{"IfThenExpr/blocks", "if true then\nbegin\nPrintLn(1)\nend\nelse\nbegin\nPrintLn(2)\nend;", "if True then begin\n\tPrintLn(1)\nend else begin\n\tPrintLn(2)\nend;\n"},
		{"empty loop", "while a do;", "while a do;\n"},
		{"nested loop", "for i:=4 downto 1 do repeat a; until b;", "for i := 4 downto 1 do\n\trepeat\n\t\ta;\n\tuntil b;\n"},
		{"two else branches", "if a then if b then begin c end else d else e;", "if a then\n\tif b then begin\n\t\tc\n\tend else d\nelse e;\n"},
		{"nested case", "case a of 1:if b then c else d; else x:=5;y:=6;end;", "case a of\n\t1 : if b then\n\t\tc\n\telse d;\nelse\n\tx := 5;\n\ty := 6;\nend;\n"},
		{"except", "try foo;except bar;end;", "try\n\tfoo;\nexcept\n\tbar;\nend;\n"},
		{"typed handler", "try foo;except on E:Exception do if f then a else b;else c end;", "try\n\tfoo;\nexcept\n\ton E : Exception do\n\t\tif f then\n\t\t\ta\n\t\telse b;\nelse\n\tc\nend;\n"},
		{"finally", "try try foo except bar end finally baz end;", "try\n\ttry\n\t\tfoo\n\texcept\n\t\tbar\n\tend\nfinally\n\tbaz\nend;\n"},
	})
}

func TestUpstreamBranchOwnership(t *testing.T) {
	engine, err := dwscript.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		src       string
		outerElse bool
	}{
		{"if a then if b then c else d;", false},
		{"if a then begin if b then c end else d;", true},
	} {
		got, err := printer.FormatSource(tt.src, printer.UpstreamOptions())
		if err != nil {
			t.Fatal(err)
		}
		for _, src := range []string{tt.src, got} {
			program, err := engine.Parse(src)
			if err != nil {
				t.Fatal(err)
			}
			outer := program.Statements[0].(*ast.IfStatement)
			then := outer.Consequence
			block, grouped := then.(*ast.BlockStatement)
			if grouped {
				then = block.Statements[0]
			}
			inner := then.(*ast.IfStatement)
			if grouped != tt.outerElse || (outer.Alternative != nil) != tt.outerElse || (inner.Alternative != nil) == tt.outerElse {
				t.Errorf("unexpected grouping or else owner in %q", src)
			}
		}
	}
}
