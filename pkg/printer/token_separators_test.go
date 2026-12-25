package printer_test

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestCompactTokenSeparators(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, compact, output string }{
		{"if statement", "var i := 1; if i = 1 then PrintLn(i);",
			"var i:=1;if i = 1 then PrintLn(i)", "1\n"},
		{"unicode and blocks", "const _2é = 1; if _2é = 1 then begin PrintLn(_2é); end else begin end;",
			"const _2é=1;if _2é = 1 then begin PrintLn(_2é);end else begin end", "1\n"},
		{"unicode identifier", "const π = true; if π then PrintLn(π);",
			"const π=true;if π then PrintLn(π)", "True\n"},
		{"numeric bounds", "var i: Integer; for i := $A to 11 do PrintLn(i);",
			"var i:Integer;for i:=$A to 11 do PrintLn(i)", "10\n11\n"},
		{"string and character", "case #65 of 'A': PrintLn('a'#0'b'); end;",
			`case #65 of "A":PrintLn("a"#0"b");end`, "a\x00b\n"},
		{"compound operators and ranges", "var x := 1; x += 2; PrintLn(x in [1..3]);",
			"var x:=1;x+=2;PrintLn(x in [1..3])", "True\n"},
		{"anonymous record members", "var r := record F := 'a'; property P: String read F; function G: String; begin Result := F; end; end; PrintLn(r.P + r.G);",
			`var r:=record F:="a";property P:String read F;function G: String;begin Result:=F;end;end;PrintLn(r.P + r.G)`, "aa\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkTokenSeparators(t, engine, printer.CompactPrinter(), tc.source, tc.compact, tc.output)
		})
	}
}

func TestUnaryTokenSeparators(t *testing.T) {
	engine, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, style := range []printer.Style{printer.StyleDetailed, printer.StyleCompact, printer.StyleMultiline} {
		t.Run(style.String(), func(t *testing.T) {
			p := printer.New(printer.Options{Style: style})
			want := "PrintLn(- -1);\nPrintLn(+ +1)"
			if style == printer.StyleCompact {
				want = "PrintLn(- -1);PrintLn(+ +1)"
			}
			checkTokenSeparators(t, engine, p, "PrintLn(- -1); PrintLn(+ +1);", want, "1\n1\n")
		})
	}
}

func checkTokenSeparators(t *testing.T, engine *dwscript.Engine, p *printer.Printer, source, want, output string) {
	t.Helper()
	program, err := engine.Parse(source)
	if err != nil {
		t.Fatal(err)
	}
	got := p.Print(program)
	if got != want {
		t.Errorf("printed %q, want %q", got, want)
	}
	reparsed, err := engine.Parse(got)
	if err != nil {
		t.Fatalf("reparse %q: %v", got, err)
	}
	if again := p.Print(reparsed); again != got {
		t.Errorf("second print changed %q to %q", got, again)
	}
	result, err := engine.Eval(got)
	if err != nil {
		t.Fatalf("run %q: %v", got, err)
	}
	if result.Output != output {
		t.Errorf("run %q: got %q, want %q", got, result.Output, output)
	}
}
