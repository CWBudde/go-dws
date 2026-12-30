package lexer

import (
	"slices"
	"testing"
)

func TestJavaScriptToken(t *testing.T) {
	const block = "AsM\r\n" + `if (@n > 1) { // } end
   @Self.Value = "中\"@a end";
   /* @y end */ @n = {a:'@b end', b:"{$I 'none'}"};
} EnD`
	l := New(block+"; ok", WithFilterScript(true))
	asm := l.NextToken()
	if asm.Type != ASM || asm.Literal != block {
		t.Fatalf("got %v %q", asm.Type, asm.Literal)
	}
	next := l.NextToken()
	if next.Type != SEMICOLON || next.Pos.Line != 5 || next.Pos.Column != 6 || next.Pos.Offset != len(block) || next.Pos != asm.End() {
		t.Fatalf("lost position after asm: %#v / %#v", asm.End(), next.Pos)
	}
	if got := l.NextToken(); got.Literal != "ok" || got.Pos.Column != 8 {
		t.Fatalf("following token: %#v", got)
	}
	var refs []string
	end, closed := ScanJavaScript(block, func(i, j int) { refs = append(refs, block[i:j]) })
	if !closed || end != len(block)-3 || !slices.Equal(refs, []string{"@n", "@Self.Value", "@n"}) {
		t.Fatalf("end=%d closed=%t references=%v", end, closed, refs)
	}
	if ordinary := New(block).NextToken(); ordinary.Literal != "AsM" {
		t.Errorf("filter grammar leaked into lexer: %q", ordinary.Literal)
	}
}

func TestJavaScriptBoundaries(t *testing.T) {
	for _, body := range []string{
		"var q=\"@x end\\\" end\"; ",
		"var q='\\\\'; ",
		"var q=\x60end @x\x60; ",
		"document.end(); /* end */ ",
		"const r = /[}\\/]end@x/; ",
		"const data = {end: 2}; ",
	} {
		n, ok := ScanJavaScript(body+"end;", func(i, j int) { t.Errorf("unexpected reference %q in %q", body[i:j], body) })
		if !ok || n != len(body) {
			t.Errorf("closed at %d, want %d in %q", n, len(body), body)
		}
	}
	for _, s := range []string{"'end", "// end", "/* end", "\"end\\", "endless", "@x.end"} {
		if _, ok := ScanJavaScript(s, nil); ok {
			t.Errorf("%q ended JavaScript", s)
		}
	}
}

func TestJavaScriptInterpolation(t *testing.T) {
	const body = "const text = `@skip end \\${@@a} ${ @n } ${({end: `${@Self.Value}`}).end }" +
		"${ /[}@]/.test('} @no') ? @x /* } */ : end }`; @result=text; "
	var refs []string
	n, ok := ScanJavaScript(body+"end;", func(i, j int) { refs = append(refs, body[i:j]) })
	if !ok || n != len(body) || !slices.Equal(refs, []string{"@n", "@Self.Value", "@x", "@result"}) {
		t.Errorf("end=%d closed=%t references=%v", n, ok, refs)
	}
	for _, s := range []string{"`${@a end;", "`${@a} end;", "`${ `${ end;"} {
		if _, ok := ScanJavaScript(s, nil); ok {
			t.Errorf("premature end inside %q", s)
		}
	}
}
