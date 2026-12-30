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

func TestUpstreamCommentedAlternative(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"trailing", "if a then b else // because\nx:=4;", "if a then\n\tb\nelse // because\n\tx := 4;\n"},
		{"standalone", "if a then b else\n // alt\nx:=4;", "if a then\n\tb\nelse\n\t// alt\n\tx := 4;\n"},
		{"block comment", "if a then b else (* alt *)\nc;", "if a then\n\tb\nelse (* alt *)\n\tc;\n"},
		{"nested", "begin if a then b else // why\nif c then d else e;z;end;", "begin\n\tif a then\n\t\tb\n\telse // why\n\t\tif c then\n\t\t\td\n\t\telse e;\n\tz;\nend;\n"},
		{"inline", "if a then b else {why} c;", "if a then\n\tb\nelse {why} c;\n"},
		{"explicit block", "if a then b else // alt\nbegin x;end;", "if a then\n\tb\nelse // alt\nbegin\n\tx;\nend;\n"},
	})
}

// The parser accepts both a statement list ended by the lambda and a
// single BEGIN block. In LambdaPass/simple_proc.pas, both ENDs appear.
func TestUpstreamLambdaScopes(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"bare", "begin f:=lambda x end; x;end;", "begin\n\tf := lambda x end;\n\tx;\nend;\n"},
		{"nested block", "begin f:=lambda (a) begin foo(a);Bar() end end; x;end;",
			"begin\n\tf := lambda (a)\n\t\tbegin\n\t\t\tfoo(a);\n\t\t\tBar()\n\t\tend\n\tend;\n\tx;\nend;\n"},
		{"one begin", "begin f:=lambda begin x;y;end;z;end;", "begin\n\tf := lambda begin\n\t\tx;\n\t\ty;\n\tend;\n\tz;\nend;\n"},
		{"arrow", "begin p:=lambda (a) => a+1;done;end;", "begin\n\tp := lambda (a) => a + 1;\n\tdone;\nend;\n"},
		{"statement list in call", "F(lambda x;y;z end);", "F(\n\tlambda\n\t\tx;\n\t\ty;\n\t\tz\n\tend\n);\n"},
		{"block in call", "F(lambda begin x;y;z end);", "F(\n\tlambda begin\n\t\tx;\n\t\ty;\n\t\tz\n\tend\n);\n"},
		{"typed parameters", "F(lambda (i:integer; v:string) foo;bar end);", "F(\n\tlambda (i : integer; v : string)\n\t\tfoo;\n\t\tbar\n\tend\n);\n"},
		{"anonymous function", "F(function(i:integer):integer begin foo;Result:=i end);", "F(\n\tfunction (i : integer) : integer begin\n\t\tfoo;\n\t\tResult := i\n\tend\n);\n"},
		{"branch", "F(lambda if b then c else d end);", "F(\n\tlambda\n\t\tif b then\n\t\t\tc\n\t\telse d\n\tend\n);\n"},
		{"typed branch", "f:=lambda (i:integer) if b then v:=1 end;", "f := lambda (i : integer)\n\tif b then\n\t\tv := 1\nend;\n"},
		{"loop", "f:=lambda while x do y end;", "f := lambda\n\twhile x do\n\t\ty\nend;\n"},
		{"cleanup", "F(lambda try a finally z end end);", "F(\n\tlambda\n\t\ttry\n\t\t\ta\n\t\tfinally\n\t\t\tz\n\t\tend\n\tend\n);\n"},
		{"conditional value", "f:=if x then lambda c end else lambda if b then c else d end;",
			"f := if x then\n\t\tlambda c end\n\telse lambda\n\t\tif b then\n\t\t\tc\n\t\telse d\n\tend;\n"},
	})
}
