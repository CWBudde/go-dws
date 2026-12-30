package filter

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
)

func TestScriptBindings(t *testing.T) {
	for _, s := range []string{"<%pas2js asm @missing = 42; end; %>", "<%pas2js asm @ = 1; end; %>", "<%pas2js asm var n = 0; %>", "<?pas asm document.write('1'); end; ?>"} {
		r, err := Compile(s, Options{})
		if err != nil {
			t.Errorf("%q: %v", s, err)
			continue
		}
		if !r.HasFatalDiagnostics() {
			t.Errorf("want compiler diagnostic for %q, got %v", s, r.DiagnosticStrings())
		}
	}
	if r := frontend.CompileWithOptions("asm document.write('1'); end;", frontend.Options{}); !r.HasFatalDiagnostics() {
		t.Error("ordinary script accepted browser asm")
	}
	r, err := Compile("π<%pas2js asm\r\n '世'; @Absent = 5; end; %>", Options{Frontend: frontend.Options{Filename: "site"}})
	if err != nil {
		t.Fatal(err)
	}
	if !r.HasFatalDiagnostics() || r.Diagnostics[0].SourceFile() != "site" || r.Diagnostics[0].Line != 2 || r.Diagnostics[0].Column != 8 || !strings.Contains(r.Diagnostics[0].Render(), "Absent") {
		t.Fatalf("unbound reference diagnostics: %v", r.DiagnosticStrings())
	}
}

func TestAfterInlineScript(t *testing.T) {
	r, err := Compile("<script>\n<%pas2js asm\n  const x = \"{$I 'none'}\";\n  end; Missing; %></script>", Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !r.HasFatalDiagnostics() || len(r.Diagnostics) != 1 || r.Diagnostics[0].Line != 4 || r.Diagnostics[0].Column != 8 || !strings.Contains(r.Diagnostics[0].Render(), "Missing") {
		t.Fatalf("diagnostic after inline script: %v", r.DiagnosticStrings())
	}
}
