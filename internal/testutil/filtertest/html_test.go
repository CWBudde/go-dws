package filtertest

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/filter"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Exercise the public embedding path for every driver. Keep compilation and
// execution separate so the diagnostic suite can never run a template.
func compileDriver(d driver, opts filter.Options) (run func() (string, error), messages []string, err error) {
	if opts.Optimize || opts.SmartLink || opts.Obfuscate {
		// Isolate individual passes in compiler controls only. The public
		// release preset enables all of them together.
		return compileControl(d, opts)
	}
	engine, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithUnitSearchPaths(root+"JSFilterScripts"))
	if err != nil {
		return nil, nil, err
	}
	p, err := engine.CompileTemplate(d.source, dwscript.TemplateOptions{
		Filename: d.name, IncludeDir: root + "SimpleScripts", Release: opts.Release,
		OnDiagnostic: func(diag dwscript.TemplateDiagnostic) { messages = append(messages, diag.Rendered) },
	})
	if err != nil {
		return nil, messages, err
	}
	return func() (string, error) {
		r, err := engine.Run(p)
		if err != nil {
			return "", err
		}
		return r.Output, nil
	}, messages, nil
}

func compileControl(d driver, opts filter.Options) (func() (string, error), []string, error) {
	opts.Frontend = frontend.Options{
		Filename: d.name, IncludeDir: root + "SimpleScripts", UnitSearchPaths: []string{root + "JSFilterScripts"},
	}
	r, err := filter.Compile(d.source, opts)
	if err != nil {
		return nil, nil, err
	}
	if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
		return nil, nil, fmt.Errorf("compile: %s", strings.Join(r.DiagnosticStrings(), "\n"))
	}
	return func() (string, error) {
		var b strings.Builder
		engine := interp.New(&b)
		engine.SetLineEnding(filter.LineEnding)
		engine.SetSemanticInfo(r.SemanticInfo)
		v := engine.Eval(r.Program)
		if v != nil && runtime.KindOf(v) == runtime.KindError {
			return "", errors.New(v.String())
		}
		return b.String(), nil
	}, r.DiagnosticStrings(), nil
}

func render(d driver) (string, error) {
	return renderWith(d, filter.Options{})
}

func renderWith(d driver, opts filter.Options) (string, error) {
	run, messages, err := compileDriver(d, opts)
	if err != nil {
		return "", err
	}
	if len(messages) > 0 {
		return "", fmt.Errorf("compile: %s", strings.Join(messages, "\n"))
	}
	return run()
}

func checkHTML(t *testing.T, d driver) {
	t.Helper()
	s, err := render(d)
	if err := d.compare("HTML", s, err); err != nil {
		t.Fatal(err)
	}
}

func TestHTMLFilterScripts(t *testing.T) {
	for _, d := range inventory(t, "HTMLFilterScripts", htmlNames) {
		t.Run(d.name, func(t *testing.T) { checkHTML(t, d) })
	}
}

func TestHTMLFilterControls(t *testing.T) {
	for _, d := range []driver{
		{"raw", `<?pas var x := '<b>&'; ?><?pas=x?>|<?pas=StrToHtml(x)?>`, "<b>&|&lt;b&gt;&amp;"},
		{"send", "<?pas Send('hello');", "hello"},
		{"sendln", "<?pas SendLn('hello'); ?>", "hello\r\n"},
		{"open", `<?pas var hello="world";?><?pas=hello`, "world"},
		{"single controlled region", "<?pas if false then ?>not 'this'\n\t<?pas Print('ok'); ?>", "ok"},
		{"loop", "<?pas for var i:=1 to 3 do begin ?>[<?pas=i?>]<?pas end; ?>", "[1][2][3]"},
		{"tight conditional", "<?pas if True then?>yes", "yes"},
		{"tight loop", "<?pas for var i:=1 to 3 do?>hello", "hellohellohello"},
		{"tight expression", "<?pas for var i:=1 to 3 do begin?><?pas=i?><?pas end;?>", "123"},
		{"tight statement", "<?pas if true then?><?pasPrint('ok');?>", "ok"},
		{"literal endings", "a\r<?pas PrintLn('b'#10'c')?>d\n", "a\rb\nc\r\nd\n"},
	} {
		t.Run(d.name, func(t *testing.T) { checkHTML(t, d) })
	}
	for _, text := range []string{"hello\nworld", "hello\tworld", "'", "'\r", "'''", "'\r'", "'$<>\x00🚲", "<?xml version='1'?>", "<script>let x = '?>';</script>"} {
		checkHTML(t, driver{"literal", text, text})
	}
}

func TestHTMLDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		source    string
		line, col int
	}{
		{"<p>\r\nß<?pas=Missing?>", 2, 8},
		{"<?pas=1?>ß<?pas Missing;?>", 1, 17},
		{"<p>\n<?pas=1+?>", 2, 9},
	} {
		r, err := filter.Compile(tc.source, filter.Options{Frontend: frontend.Options{Filename: "site/index.dws"}})
		if err != nil {
			t.Fatal(err)
		}
		if !r.HasFatalDiagnostics() {
			t.Fatalf("%q: missing error", tc.source)
		}
		d := r.Diagnostics[0]
		if d.SourceFile() != "site/index.dws" || d.Line != tc.line || d.Column != tc.col || !strings.Contains(d.Render(), fmt.Sprintf("[line: %d, column: %d]", tc.line, tc.col)) {
			t.Errorf("%q: %s %d:%d %s", tc.source, d.SourceFile(), d.Line, d.Column, d.Render())
		}
	}
	if r := frontend.Compile("Send('plain');", "", semantic.HintsLevelDisabled); !r.HasFatalDiagnostics() {
		t.Fatal("Send leaked to ordinary compiler")
	}
}
