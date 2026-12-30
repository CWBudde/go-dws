package filtertest

import (
	"strings"
	"testing"
)

func TestJSFilterOutput(t *testing.T) {
	html, err := render(driver{name: "page", source: `<script>/*start*/<%pas2js PrintLn('</script>'); %>/*end*/</script>`})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "process.") || strings.Count(html, "</script>") != 1 || !strings.HasPrefix(html, "<script>/*start*/") || !strings.HasSuffix(html, "/*end*/</script>") {
		t.Fatal("wrong script boundaries or Node host in browser output")
	}
}

func TestDynamicCallChecksArguments(t *testing.T) {
	r, err := compile(driver{name: "call", source: `<%pas2js var obj: Variant; obj.run(unknownArgument); %>`})
	if err != nil {
		t.Fatal(err)
	}
	if !r.HasFatalDiagnostics() || !strings.Contains(strings.Join(r.DiagnosticStrings(), "\n"), "unknownArgument") {
		t.Fatalf("unchecked dynamic arguments: %v", r.DiagnosticStrings())
	}
}

func TestBrowserRoutineDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, source, message string }{
		{"body", "var f:=procedure begin MissingName; end;", "MissingName"},
		{"await at top level", "var x:=await 1;", "async"},
		{"nested await", "async procedure P;begin var f:=procedure begin var x:=await 2;end;end;", "async"},
		{"malformed async", "async var n:=1;", "Procedure or function expected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := compile(driver{name: tc.name, source: "<%pas2js " + tc.source + " %>"})
			if err != nil {
				t.Fatal(err)
			}
			if !r.HasFatalDiagnostics() || !strings.Contains(strings.Join(r.DiagnosticStrings(), "\n"), tc.message) {
				t.Fatalf("want %q, got %v", tc.message, r.DiagnosticStrings())
			}
		})
	}
}

// Upstream FailureScripts only compiles. In particular an empty expectation
// must be a successful compilation, never an empty browser observation.
func TestJSFilterScriptsFail(t *testing.T) {
	for _, d := range inventory(t, "JSFilterScriptsFail", failNames) {
		t.Run(d.name, func(t *testing.T) {
			r, err := compile(d)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if len(r.Diagnostics) > 0 {
				got = strings.Join(r.DiagnosticStrings(), "\n") + "\n"
			}
			if err := d.compare("compiler messages", got, nil); err != nil {
				t.Fatalf("%v\nall diagnostics: %s", err, got)
			}
			if (d.want == "" && !r.SemanticSuccessful) || (d.want != "") != r.HasFatalDiagnostics() {
				t.Fatalf("wrong success status: fatal=%t semantic=%t", r.HasFatalDiagnostics(), r.SemanticSuccessful)
			}
		})
	}
}
