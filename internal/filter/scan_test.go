package filter

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestScanBlocks(t *testing.T) {
	source := "\ufeff<?xml version=\"1.0\"?>\r\nä<?pas Print('?>''s'); {?>} (*?>*) /*?>*/ //?>\r\n ?><?pas=\"?>\"?><%pas2js PrintLn('%>');%>!"
	d, err := Scan("sample.dws", source, DefaultPatterns())
	if err != nil {
		t.Fatal(err)
	}
	want := []struct {
		text string
		k    Kind
	}{
		{"<?xml version=\"1.0\"?>\r\nä", Text},
		{" Print('?>''s'); {?>} (*?>*) /*?>*/ //?>\r\n ", Statement},
		{"\"?>\"", Expression},
		{" PrintLn('%>');", JavaScript}, {"!", Text},
	}
	if len(d.Blocks) != len(want) {
		t.Fatalf("got %+v", d.Blocks)
	}
	for i, b := range d.Blocks {
		if b.Kind != want[i].k || d.Body(b) != want[i].text {
			t.Errorf("wrong block %d: %v %q", i, b, d.Body(b))
		}
	}
	if pos := d.Position(d.Blocks[1].Start); pos.Line != 2 || pos.Column != 2 || pos.Offset != strings.Index(strings.TrimPrefix(source, "\ufeff"), "<?pas") {
		t.Errorf("position %+v", pos)
	}
	if pos := d.Position(d.Blocks[2].Start); pos.Line != 3 || pos.Column != 4 {
		t.Errorf("position %+v", pos)
	}
}

func TestScanPatterns(t *testing.T) {
	for _, p := range []Patterns{{"", "?>", "="}, {"<?pas", "", "="}, {"<?pas", "?>", ""}} {
		if _, err := Scan("", "", p); err == nil {
			t.Errorf("invalid patterns accepted: %+v", p)
		}
	}
	for _, tc := range []struct {
		source, want string
		p            Patterns
	}{
		{"<?pas==1?>2<?pas==3?>4", "Print(1);Print('2');Print(3);Print('4');", Patterns{"<?pas", "?>", "=="}},
		{"[[:1]]tail", "Print(1);Print('tail');", Patterns{"[[", "]]", ":"}},
		{"<?pas Send('hello');", " Send('hello');", DefaultPatterns()},
		{"<?pas var hello=\"world\";?><?pas=hello", " var hello=\"world\";Print(hello);", DefaultPatterns()},
		{"<?pas?><?pas?>", "", DefaultPatterns()},
	} {
		d, err := Scan("", tc.source, tc.p)
		if err != nil {
			t.Fatal(err)
		}
		s, err := d.HTML(nil)
		if err != nil || s.Text != tc.want {
			t.Errorf("process %q: got %q, %v, want %q", tc.source, s.Text, err, tc.want)
		}
	}
}

func TestScanEditorMode(t *testing.T) {
	long := strings.Repeat(" ", 1204)
	for _, tc := range []struct{ source, want string }{
		{"a<?pas N ?>b", "       N    "},
		{"a<?pas=N?>b", "      (N); "},
		{"<?pasN\r\n?>\r\n<?pasM?>", "     N\r\n  \r\n     M  "},
		{"<?pas=1?>" + long + "<?pas=2?>", "     (1);" + long + "     (2);"},
		{"<?pas=1?>" + long + "\r\n<?pas=2?>", "     (1);" + long + "\r\n     (2);"},
		{"\t💡<?pas=12?>", "\t      (12);"},
		{"<%pas2js 1; %><?pas=N?>", strings.Repeat(" ", 19) + "(N);"},
	} {
		d, err := Scan("", tc.source, DefaultPatterns())
		if err != nil {
			t.Fatal(err)
		}
		if got := d.Editor(); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestScanDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		input     string
		js        bool
		line, col int
	}{
		{"💡<?pas=1?>¿<?pas=Missing?>", false, 1, 18},
		{"<p>\r\n<?pas=1?>\r\nπ<?pas Missing;?>", false, 3, 8},
		{"💡<?pas Print('!');?>\r\n¶<%pas2js Missing; %>", true, 2, 11},
		{"<%pas2js var n:=1; %>π<%pas2js Missing; %>", true, 1, 32},
	} {
		d, err := Scan("original.dws", tc.input, DefaultPatterns())
		if err != nil {
			t.Fatal(err)
		}
		var code Source
		if tc.js {
			code = d.Script()
		} else {
			code, err = d.HTML(nil)
			if err != nil {
				t.Fatal(err)
			}
		}
		r := frontend.Compile(code.Text, "", semantic.HintsLevelDisabled)
		if !r.HasFatalDiagnostics() || !strings.Contains(r.Diagnostics[0].Message, "Missing") {
			t.Fatalf("%q: %v", code.Text, r.Diagnostics)
		}
		diag := r.Diagnostics[0]
		file, pos := code.Location(diag.Line, diag.Column)
		if file != "original.dws" || pos.Line != tc.line || pos.Column != tc.col || pos.Offset != strings.Index(tc.input, "Missing") {
			t.Errorf("%q: %s %d:%d at %d, want %d:%d", tc.input, file, pos.Line, pos.Column, pos.Offset, tc.line, tc.col)
		}
	}
}

func TestScanScriptPlacement(t *testing.T) {
	d, err := Scan("", "a<%pas2js x %>b<%pas2js y", DefaultPatterns())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.HTML([]string{"X"}); err == nil {
		t.Fatal("missing script output accepted")
	}
	if _, err := d.HTML([]string{"X", "Y", "Z"}); err == nil {
		t.Fatal("extra script output accepted")
	}
	s, err := d.HTML([]string{"X", "Y"})
	if err != nil || strings.Contains(s.Text, "pas2js") || !strings.Contains(s.Text, "X") || !strings.Contains(s.Text, "Y") {
		t.Errorf("got %q, %v", s.Text, err)
	}
}
