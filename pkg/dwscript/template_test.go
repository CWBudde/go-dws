package dwscript_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func templateEngine(t *testing.T, opts ...dwscript.Option) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(append(opts, dwscript.WithOutput(nil))...)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestCompileTemplate(t *testing.T) {
	e := templateEngine(t)
	if err := e.RegisterFunction("HostLabel", func(i int64) string { return strings.Repeat("x", int(i)) }); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"literal", "\ufeff<?xml version='1.0'?>\r\nα\n", "<?xml version='1.0'?>\r\nα\n"},
		{"empty", "", ""},
		{"program", `<?pas var n:=1; for var i:=1 to 3 do begin ?><a><?pas=HostLabel(n)?></a><?pas Inc(n);end; ?>`, "<a>x</a><a>xx</a><a>xxx</a>"},
		{"raw and escaped", `<p><?pas='<&'?>|<?pas=StrToHtml('<&')?><?pas SendLn('!') ?></p>`, "<p><&|&lt;&amp;!\r\n</p>"},
		{"runtime location", "title\n<?pas=CurrentSourceCodeLocation.Line?>", "title\n2"},
		{"browser code is inert", `<script>throw new Error("never run")</script>`, `<script>throw new Error("never run")</script>`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := e.CompileTemplate(tc.source, dwscript.TemplateOptions{})
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				r, err := e.Run(p)
				if err != nil || r == nil || !r.Success || r.Output != tc.want {
					t.Fatalf("run %d: %+v, %v", i, r, err)
				}
			}
		})
	}
	r, err := e.Eval("PrintLn('ordinary');")
	if err != nil || r.Output != "ordinary\n" {
		t.Fatalf("ordinary script: %+v, %v", r, err)
	}
	if _, err = e.Compile("<b>plain text</b>"); err == nil {
		t.Error("implicit template processing")
	}
}

func TestTemplateIncludes(t *testing.T) {
	dir := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("partial.html", `<?pas {$I 'body.inc'} ?><?pas=n?>`)
	write("body.inc", `{$ifdef ok}n+=2;{$endif}`)
	e := templateEngine(t)
	source := `<?pas var n:=1; {$F 'partial.html'} ?>`
	if _, err := e.CompileTemplate(source, dwscript.TemplateOptions{}); err == nil {
		t.Fatal("unrooted include accepted")
	}
	opts := dwscript.TemplateOptions{Filename: filepath.Join(dir, "main.html"), Defines: []string{"ok"}, MaxIncludeDepth: 1}
	if _, err := e.CompileTemplate(source, opts); err == nil || !strings.Contains(err.Error(), "depth") {
		t.Fatalf("depth error: %v", err)
	}
	opts.MaxIncludeDepth = 2
	p, err := e.CompileTemplate(source, opts)
	if err != nil {
		t.Fatal(err)
	}
	write("body.inc", "garbage")
	r, err := e.Run(p)
	if err != nil || r.Output != "3" {
		t.Fatalf("cached include: %+v, %v", r, err)
	}
}

func TestTemplateDiagnostics(t *testing.T) {
	e := templateEngine(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.html"), []byte("header\r\nα<?pas=Missing?>"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source, file string
		line, col          int
	}{
		{"server", "α<?pas=Missing?>", "main.html", 1, 8},
		{"browser", "<script>\n<%pas2js Print(Missing); %></script>", "main.html", 2, 16},
		{"included", `<?pas {$F 'broken.html'} ?>`, "broken.html", 2, 8},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var diagnostics []dwscript.TemplateDiagnostic
			opts := dwscript.TemplateOptions{Filename: filepath.Join(dir, "main.html"), OnDiagnostic: func(d dwscript.TemplateDiagnostic) { diagnostics = append(diagnostics, d) }}
			p, err := e.CompileTemplate(tc.source, opts)
			var ce *dwscript.CompileError
			if p != nil || !errors.As(err, &ce) || len(ce.Errors) == 0 || len(diagnostics) == 0 {
				t.Fatalf("want compile diagnostics, got %v, %v", err, diagnostics)
			}
			d := diagnostics[0]
			if filepath.Base(d.Filename) != tc.file || d.Line != tc.line || d.Column != tc.col || !strings.Contains(d.Rendered, "Missing") || ce.Errors[0].Line != tc.line || ce.Errors[0].Column != tc.col {
				t.Fatalf("got %+v and %v", d, ce)
			}
		})
	}
}

func TestTemplateBrowserIsolation(t *testing.T) {
	e := templateEngine(t)
	if err := e.RegisterFunction("HostOnly", func() int64 { return 123 }); err != nil {
		t.Fatal(err)
	}
	if _, err := e.CompileTemplate(`<%pas2js Print(HostOnly()); %>`, dwscript.TemplateOptions{}); err == nil || !strings.Contains(err.Error(), "HostOnly") {
		t.Fatalf("host callback visible to page: %v", err)
	}
	const source = `<?pas=HostOnly()?>:<script><%pas2js procedure Hidden;begin Print('unused');end; Print('page'); %></script>`
	for _, release := range []bool{false, true} {
		p, err := e.CompileTemplate(source, dwscript.TemplateOptions{Release: release})
		if err != nil {
			t.Fatal(err)
		}
		r, err := e.Run(p)
		if err != nil || !strings.HasPrefix(r.Output, "123:<script>") || !strings.Contains(r.Output, "page") || strings.Contains(r.Output, "unused") == release {
			t.Fatalf("release=%t: wrong page, %v", release, err)
		}
	}
}

func TestTemplateOutputAndModes(t *testing.T) {
	ast := templateEngine(t)
	vm := templateEngine(t, dwscript.WithCompileMode(dwscript.CompileModeBytecode))
	p, err := ast.CompileTemplate(`before<?pas raise Exception.Create('stop'); ?>after`, dwscript.TemplateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := ast.Run(p)
	if err == nil || r == nil || r.Success || r.Output != "before" || !strings.Contains(err.Error(), "stop") {
		t.Fatalf("partial output: %+v, %v", r, err)
	}
	if r, err = vm.Run(p); err == nil || r != nil || !strings.Contains(err.Error(), "template") {
		t.Fatalf("template on VM: %+v, %v", r, err)
	}
	if _, err = vm.CompileTemplate("text", dwscript.TemplateOptions{}); err == nil {
		t.Fatal("VM silently compiled a template")
	}
}

func TestTemplateUncheckedServer(t *testing.T) {
	e := templateEngine(t, dwscript.WithTypeCheck(false))
	if _, err := e.CompileTemplate("<%pas2js Print(Unknown); %>", dwscript.TemplateOptions{}); err == nil || !strings.Contains(err.Error(), "Unknown") {
		t.Fatalf("page escaped type checking: %v", err)
	}
	p, err := e.CompileTemplate("<?pas=2+2?>", dwscript.TemplateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if r, err := e.Run(p); err != nil || r.Output != "4" {
		t.Fatalf("server expression: %+v, %v", r, err)
	}
}

func TestTemplateOptionErrors(t *testing.T) {
	e := templateEngine(t)
	for _, depth := range []int{-1, 1025} {
		if _, err := e.CompileTemplate("text", dwscript.TemplateOptions{MaxIncludeDepth: depth}); err == nil {
			t.Errorf("accepted depth %d", depth)
		}
	}
}

func TestTemplateIncludedRuntimeError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "error.html"), []byte("one\ntwo\n<?pas var num:=0; Print(3 div num); ?>"), 0600); err != nil {
		t.Fatal(err)
	}
	e := templateEngine(t)
	p, err := e.CompileTemplate("head<?pas {$F 'error.html'} ?>", dwscript.TemplateOptions{IncludeDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Run(p)
	if err == nil || !strings.Contains(err.Error(), "[line: 3, column: 27]") || r.Output != "headone\ntwo\n" {
		t.Fatalf("included runtime error: %+v, %v", r, err)
	}
}
