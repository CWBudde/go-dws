package filter

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/interp"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, s := range files {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFilteredIncludes(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"B": "B", "C": "({C} )();", "D": "\tD\n",
		"lib/header": "\ufeff<b><?pas {$filter 'content'} ?></b>", "lib/content": "<?pas=x?>",
		"lib/inc": "{$define imported}Print(x+1);",
		"loc":     "head\n<?pas Print({$I %FILE%},':',{$I %LINE%}); ?>",
		"once":    "{$include_once 'once'} Print('ok');",
	})
	for _, tc := range []struct{ name, in, want string }{
		{"one", "a<?pas\r\n{$F \"B\"}\r\n?>c", "aBc"},
		{"many", "a<?pas\n{$F \"B\"}\n{$F \"C\"}\n{$F \"D\"}\n?>f<?pas= \"g\" ?>", "aB({C} )();\tD\nfg"},
		{"relative nested", "<?pas var x:=41; {$F 'lib/header'} {$I 'lib/inc'} {$ifdef imported}Print('!');{$endif}?>", "<b>41</b>42!"},
		{"inactive", "<?pas {$ifdef never}{$F 'no'}{$endif} Print('{$F bad}'); ?>", "{$F bad}"},
		{"locations", "<?pas {$F 'loc'} ?>", "head\nloc:2"},
		{"once", "<?pas {$include_once 'once'}{$include_once 'once'} ?>", "ok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := Compile(tc.in, Options{Frontend: frontend.Options{IncludeDir: root}})
			if err != nil {
				t.Fatal(err)
			}
			if r.HasFatalDiagnostics() {
				t.Fatal(r.DiagnosticStrings())
			}
			var output strings.Builder
			engine := interp.New(&output)
			engine.SetSemanticInfo(r.SemanticInfo)
			if v := engine.Eval(r.Program); v != nil && runtime.KindOf(v) == runtime.KindError {
				t.Fatal(v.String())
			}
			if output.String() != tc.want {
				t.Errorf("got %q, want %q", output.String(), tc.want)
			}
		})
	}
}

func TestFilteredIncludeErrors(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "site")
	writeFiles(t, parent, map[string]string{"out": "outside", "site/one": "<?pas {$F 'two'} ?>", "site/two": "<?pas {$F 'one'} ?>", "site/bad": "hi\nπ<?pas=Missing?>", "site/start": "A<?pas {$F 'bad'} ?>", "site/raw": "UnknownName;"})
	for _, tc := range []struct {
		name, in, file, problem string
		depth, line, col        int
	}{
		{"cycle", "<?pas {$F 'one'} ?>", "two", "cycl", 0, 1, 7},
		{"depth", "<?pas {$F 'one'} ?>", "one", "depth", 1, 1, 7},
		{"missing", "body\n<?pas {$F 'no'} ?>", "index.dws", "no", 0, 2, 7},
		{"traversal", "<?pas {$F '../out'} ?>", "index.dws", "outside", 0, 1, 7},
		{"absolute", "<?pas {$I '" + filepath.Join(parent, "out") + "'} ?>", "index.dws", "outside", 0, 1, 7},
		{"inner", "<?pas {$F 'start'} ?>", "bad", "Missing", 0, 2, 8},
		{"raw", "<?pas {$I 'raw'} ?>", "raw", "UnknownName", 0, 1, 1},
		{"after", "<?pas {$F 'one0'} ?>\n<?pas=BadName?>", "index.dws", "BadName", 0, 2, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			writeFiles(t, root, map[string]string{"one0": "long\n\r\ntext"})
			opts := Options{Frontend: frontend.OptionsForFile(filepath.Join(root, "index.dws")), MaxDepth: tc.depth}
			r, err := Compile(tc.in, opts)
			if err != nil {
				t.Fatal(err)
			}
			if !r.HasFatalDiagnostics() {
				t.Fatal("missing diagnostic")
			}
			d := r.Diagnostics[0]
			if !strings.Contains(d.Render(), tc.problem) || d.SourceFile() != filepath.Join(root, tc.file) || d.Line != tc.line || d.Column != tc.col {
				t.Errorf("got %q %d:%d %s", d.SourceFile(), d.Line, d.Column, d.Render())
			}
		})
	}
}

func TestFilterRoots(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "site")
	writeFiles(t, parent, map[string]string{"out.pas": "unit Other; interface implementation end.", "site/plain": "ok"})
	if err := os.Symlink("../out.pas", filepath.Join(root, "Other.pas")); err != nil {
		t.Skip(err)
	}
	for _, body := range []string{"{$F 'Other.pas'}", "{$I 'Other.pas'}", "uses Other;"} {
		r, err := Compile("<?pas "+body+" ?>", Options{Frontend: frontend.OptionsForFile(filepath.Join(root, "main.dws"))})
		if err != nil || !r.HasFatalDiagnostics() {
			t.Fatalf("%s escaped root: %v, %v", body, r, err)
		}
	}
	t.Chdir(root)
	for _, body := range []string{"{$F 'plain'}", "{$I 'plain'}", "uses Other;"} {
		r, err := Compile("<?pas "+body+" ?>", Options{})
		if err != nil || !r.HasFatalDiagnostics() {
			t.Fatalf("%s read from cwd: %v, %v", body, r, err)
		}
	}
}

func TestFilterScriptDependencies(t *testing.T) {
	root := "../../testdata/fixtures"
	opts := Options{Frontend: frontend.Options{Filename: "unit-test.dws", IncludeDir: filepath.Join(root, "SimpleScripts"), UnitSearchPaths: []string{filepath.Join(root, "JSFilterScripts")}}}
	for _, tc := range []struct{ source, unit, problem string }{
		{"uses Hello; HelloFunc('world');", "Hello", ""},
		{"uses ExternalNative; var o:TNative;", "ExternalNative", ""},
		{"{$I 'include.inc'}", "", ""},
		{"uses MissingUnit;", "", "MissingUnit"},
		{"{$I 'Hello.pas'}", "", "Hello.pas"},
	} {
		d, err := Scan(opts.Frontend.Filename, "<%pas2js "+tc.source+" %>", DefaultPatterns())
		if err != nil {
			t.Fatal(err)
		}
		r := newScriptFiles(opts).analyze(d.Script())
		if tc.problem != "" {
			if !r.HasFatalDiagnostics() || !strings.Contains(strings.Join(r.DiagnosticStrings(), "\n"), tc.problem) {
				t.Errorf("%s: %v", tc.source, r.DiagnosticStrings())
			}
			continue
		}
		if !r.SemanticSuccessful || r.HasFatalDiagnostics() {
			t.Errorf("%s: %v", tc.source, r.DiagnosticStrings())
			continue
		}
		if tc.unit != "" {
			u, ok := r.UnitRegistry.GetUnit(tc.unit)
			if !ok || filepath.Base(u.FilePath) != tc.unit+".pas" {
				t.Errorf("unit %s: %v", tc.unit, u)
			}
		} else if len(r.Program.Statements) == 0 {
			t.Error("empty include")
		}
	}
}

func TestNestedPageIncludes(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"lib/body.html": `<script><%pas2js {$I 'vars.inc'} Print(a); %></script>`,
		"lib/vars.inc":  `{$I '../value.inc'}`,
		"vars.inc":      "WrongDirectory;",
		"value.inc":     "var a:=123;",
	})
	for _, depth := range []int{2, 3} {
		opts := Options{Frontend: frontend.OptionsForFile(filepath.Join(root, "main.dws")), MaxDepth: depth}
		r, err := Compile("<?pas {$F 'lib/body.html'} ?>", opts)
		if err != nil {
			t.Fatal(err)
		}
		if depth == 3 {
			if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
				t.Errorf("sibling include: %s", r.DiagnosticStrings())
			}
		} else if !r.HasFatalDiagnostics() || !strings.Contains(r.Diagnostics[0].Message, "depth") || r.Diagnostics[0].SourceFile() != filepath.Join(root, "lib/vars.inc") {
			t.Errorf("missing depth diagnostic in partial: %s", r.DiagnosticStrings())
		}
	}
}

func TestTemplateUnitDiagnostics(t *testing.T) {
	dir := t.TempDir()
	opts := Options{Frontend: frontend.OptionsForFile(filepath.Join(dir, "main.html"))}
	writeFiles(t, dir, map[string]string{"Test.pas": `unit Test; interface {$I 'code.inc'} implementation end.`})
	for _, tc := range []struct {
		source, wire string
		col          int
	}{
		{"uses HelloWorld;", "[line: 1, column: 6, file: code.inc]", 6},
		{"var :Integer;", "[line: 1, column: 5, file: code.inc]", 5},
	} {
		writeFiles(t, dir, map[string]string{"code.inc": tc.source})
		for _, src := range []string{"<?pas uses Test; ?>", "<%pas2js uses Test; %>"} {
			r, err := Compile(src, opts)
			if err != nil || !r.HasFatalDiagnostics() {
				t.Fatalf("%s: expected compile failure, got %v, %v", src, r, err)
			}
			d := r.Diagnostics[0]
			if d.SourceFile() != filepath.Join(dir, "code.inc") || d.Line != 1 || d.Column != tc.col || !strings.HasSuffix(d.Render(), tc.wire) {
				t.Errorf("%s %q: %s %d:%d %s", src, tc.source, d.SourceFile(), d.Line, d.Column, d.Render())
			}
		}
	}
}

func TestIncludedBrowserProgram(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"render": "<script><%pas2js {$I 'decl'}%>Print('before');<%pas2js Print(n) %></script>",
		"decl":   "var n:=1;",
		"bad-js": "<script>\nπ<%pas2js Missing; %></script>",
	})
	opts := Options{Frontend: frontend.Options{Filename: "site", IncludeDir: root}}
	r, err := Compile("<?pas {$F 'render'} ?>", opts)
	if err != nil {
		t.Fatal(err)
	}
	if r.HasFatalDiagnostics() {
		t.Fatal(r.DiagnosticStrings())
	}
	var output strings.Builder
	engine := interp.New(&output)
	engine.SetSemanticInfo(r.SemanticInfo)
	engine.Eval(r.Program)
	if s := output.String(); strings.Count(s, ".next();") < 2 || !strings.Contains(s, "Print('before');") {
		t.Fatal("missing included script")
	}

	r, err = Compile("<?pas {$F 'bad-js'} ?>", opts)
	if err != nil {
		t.Fatal(err)
	}
	if !r.HasFatalDiagnostics() || filepath.Base(r.Diagnostics[0].SourceFile()) != "bad-js" || r.Diagnostics[0].Line != 2 || r.Diagnostics[0].Column != 11 {
		t.Fatalf("expected mapped child script error: %v", r.Diagnostics)
	}
}

func TestFilterLanguageIsolation(t *testing.T) {
	for _, s := range []string{
		"type TItem = class(JObject) end;",
		"type TExt = class external end; var o:=new TExt;",
		"type T = class external property Name:String read external 'n'; end;",
		"async procedure Work;begin var v:=await 1;end;",
		"var v:Variant; v.methodName();",
		"var v:Variant; v['methodName'](1);",
	} {
		ordinary := frontend.CompileWithOptions(s, frontend.Options{})
		if !ordinary.HasFatalDiagnostics() {
			t.Errorf("ordinary compiler accepted %s", s)
		}
		r, err := Compile("<?pas "+s+" ?>", Options{})
		if err != nil || !r.HasFatalDiagnostics() {
			t.Errorf("server accepted %s", s)
		}
		r = newScriptFiles(Options{}).analyze(rawSource("", s))
		if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
			t.Errorf("browser rejected %s: %v", s, r.DiagnosticStrings())
		}
	}
	for _, s := range []string{"type T = class external end; type t=class external end;", "type T=class external end; T.Create();"} {
		r := newScriptFiles(Options{}).analyze(rawSource("", s))
		if !r.HasFatalDiagnostics() {
			t.Errorf("browser accepted %s", s)
		}
	}
}

// Anonymous procedures are ordinary DWScript terms. Their parameters and
// call sites must work in the server and browser sections of the same filter.
func TestFilterAnonymousProcedure(t *testing.T) {
	for _, src := range []string{
		"var f:=procedure begin Print('hello');end; f();",
		"var f:=procedure(x:Integer=7) begin Print(x);end; f();",
	} {
		ordinary := frontend.CompileWithOptions(src, frontend.Options{})
		server, err := Compile("<?pas "+src+" ?>", Options{})
		if err != nil {
			t.Fatal(err)
		}
		browser := newScriptFiles(Options{}).analyze(rawSource("", src))
		for name, result := range map[string]*frontend.Result{"ordinary": ordinary, "server": server, "browser": browser} {
			if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
				t.Errorf("%s rejected %s: %v", name, src, result.DiagnosticStrings())
			}
		}
	}
}

func TestBrowserReleaseUnitLifetime(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{"Life.pas": `unit Life; interface implementation
		initialization Print('unit-initializer');
		finalization Print('unit-finalizer');
		end.`})
	for _, release := range []bool{false, true} {
		r, err := Compile(`<script><%pas2js uses Life; Print('main-body'); %></script>`, Options{
			Frontend: frontend.Options{UnitSearchPaths: []string{root}}, Release: release,
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.HasFatalDiagnostics() {
			t.Fatal(r.DiagnosticStrings())
		}
		var out strings.Builder
		engine := interp.New(&out)
		engine.SetSemanticInfo(r.SemanticInfo)
		if v := engine.Eval(r.Program); v != nil && runtime.KindOf(v) == runtime.KindError {
			t.Fatal(v.String())
		}
		code := out.String()
		if !strings.Contains(code, "unit-initializer") || !strings.Contains(code, "main-body") || strings.Contains(code, "unit-finalizer") == release {
			t.Errorf("release=%t: incorrect unit lifecycle", release)
		}
	}
}
