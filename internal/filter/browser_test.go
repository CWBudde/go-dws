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

func TestPageBoundaryInControl(t *testing.T) {
	const src = "<script>\n<%pas2js for var i:=1 to 3 do begin Print(i); %> raw(); <%pas2js Print(i); end; %></script>"
	for _, release := range []bool{false, true} {
		_, err := Compile(src, Options{Frontend: frontend.Options{Filename: "site.html"}, Release: release})
		if err == nil || !strings.Contains(err.Error(), "site.html:2:47") || !strings.Contains(err.Error(), "boundary") {
			t.Errorf("release=%t: missing boundary error: %v", release, err)
		}
	}
}

func TestAsyncFunctionRequiresAwait(t *testing.T) {
	const prefix = "<script><%pas2js async function F:Integer;begin Result:=2; end;\n"
	for _, tc := range []struct{ name, body string }{
		{"call", "Print(F()+1);"},
		{"implicit", "var n:Integer := F;"},
		{"nested", "async procedure Work;begin var v:=await (F()+1);end;"},
		{"callback", "var p:function:Integer := @F; Print(p()+1);"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, release := range []bool{false, true} {
				r, err := Compile(prefix+tc.body+" %></script>", Options{Frontend: frontend.Options{Filename: "site.html"}, Release: release})
				if err == nil || !strings.Contains(err.Error(), "site.html:2:") || !strings.Contains(err.Error(), "await") {
					if r != nil {
						t.Log(r.DiagnosticStrings())
					}
					t.Errorf("release=%t: missing async result diagnostic: %v", release, err)
				}
			}
		})
	}
}
