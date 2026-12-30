package printer_test

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/printer"
)

type formatCase struct {
	name, source, want string
}

func checkUpstream(t *testing.T, tt formatCase, opts printer.Options) {
	t.Helper()
	got, err := printer.FormatSource(tt.source, opts)
	if err != nil {
		t.Fatalf("format %q: %v", tt.source, err)
	}
	if got != tt.want {
		t.Errorf("want %q\ngot  %q", tt.want, got)
	}
	if again, err := printer.FormatSource(got, opts); err != nil || again != got {
		t.Errorf("second pass on %q gave %q, %v", got, again, err)
	}
}

func checkUpstreamCases(t *testing.T, cases []formatCase) {
	t.Helper()
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) { checkUpstream(t, tt, printer.UpstreamOptions()) })
	}
}

func TestUpstreamComments(t *testing.T) {
	checkUpstreamCases(t, []formatCase{
		{"SkipComments/trailing", "i:=1;// begin\ni:=2;\n// end", "i := 1; // begin\ni := 2;\n// end\n"},
		{"SkipComments/inline", "(* /* *)\ni:=1; // begin i:=1\ni*=2/*end*/1;\n", "(* /* *)\ni := 1; // begin i:=1\ni *= 2 /*end*/ 1;\n"},
		{"SkipComments/block", "a\n\n/* bla\nbla */", "a\n\n/* bla\nbla */\n"},
		{"Conditionals/lines", "{$ifdef A}\nb;\n{$endif}\n", "{$ifdef A}\nb;\n{$endif}\n"},
		{"Conditionals/inline", "{$ifdef A}b;{$endif}\n", "{$ifdef A} b; {$endif}\n"},
		{"header", "\uFEFF// Δ\r\nx:=1;//tail\r\n", "\uFEFF// Δ\r\nx := 1; //tail\r\n"},
		{"inline comment", "x:=1+{offset}2;", "x := 1 + {offset} 2;\n"},
		{"empty file", "", ""},
		{"comment only", "  {lead}   (*second*)", "{lead} (*second*)\n"},
		{"empty block", "begin\n{keep}\nend;", "begin\n\t{keep}\nend;\n"},
		{"before end", "begin x;// x\n // internal\nend;", "begin\n\tx; // x\n\t// internal\nend;\n"},
		{"nested disabled", "{$ifdef A}\n{$ifndef B}q:=  5;{$else}q:=6;{$endif}\n{$else}\nq:=2;\n{$endif}", "{$ifdef A}\n{$ifndef B}q:=  5;{$else}q:=6;{$endif}\n{$else}\nq := 2;\n{$endif}\n"},
		{"include with tail", "x:=1;\r\n{$I part.inc} // eof", "x := 1;\r\n{$I part.inc} // eof\n"},
		{"multiline", "s:=\"a\r\nb\";", "s := \"a\r\nb\";\r\n"},
		{"indented literal", "s:='''\n    a\n    b\n    ''';", "s := '''\n    a\n    b\n    ''';\n"},
		{"uses include", "{$I 'missing.inc'}\nx:=1;", "{$I 'missing.inc'}\nx := 1;\n"},
		{"inactive", "{$ifdef A}\nx:=  10; (* kept *)\n{$else}\nx:=5;\n{$endif}", "{$ifdef A}\nx:=  10; (* kept *)\n{$else}\nx := 5;\n{$endif}\n"},
		{"comments between operands", "x:=1 // first\n  + 2;", "x := 1 // first\n\t+ 2;\n"},
		{"directive before binary value", "var x:=\n{$define F}\r\n  a\n+ z;", "var x :=\n{$define F}\r\n  a\n\t+ z;\n"},
		{"inactive before binary value", "x:=\n{$ifdef A}x and{$endif}\nb\nand c;", "x :=\n{$ifdef A} x and {$endif}\nb\n\tand c;\n"},
		{"functions", "begin/* blabla */PrintLn('foo');// bar\nend; (* we're done here *)", "begin /* blabla */\n\tPrintLn('foo'); // bar\nend; (* we're done here *)\n"},
		{"unit", "// Some // header\n\nunit  Foobar ;\n\n//---\ninterface\n//---\n\nimplementation\nend.", "// Some // header\n\nunit Foobar;\n\n//---\ninterface\n//---\n\nimplementation\nend.\n"},
	})
}
