//go:build !js

package dwscript

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/units"
)

func sourceGrants(roots ...string) Option {
	return WithCapabilities(Capabilities{SourceRoots: roots})
}

func TestSourceGrantsSnapshot(t *testing.T) {
	checkCapabilitySnapshot(t, []string{t.TempDir()}, []string{t.TempDir()})
}

func TestSourceGrantsConfiguration(t *testing.T) {
	dir := t.TempDir()
	file := hostSource(t, dir, "source.pas", "")
	root := sourceGrants(dir)
	outside := WithUnitSearchPaths(t.TempDir())
	rejectPolicy(t, "empty path", sourceGrants(""))
	rejectPolicy(t, "missing path", sourceGrants(filepath.Join(dir, "absent")))
	rejectPolicy(t, "regular file", sourceGrants(file))
	rejectPolicy(t, "duplicate root", sourceGrants(dir, dir+"/."))
	rejectPolicy(t, "outside first", outside, root)
	rejectPolicy(t, "outside last", root, outside)
	rejectPolicy(t, "empty unit path", root, WithUnitSearchPaths(""))
	rejectPolicy(t, "no grant", WithUnitSearchPaths(dir), WithCapabilities(Capabilities{}))
	for _, opts := range [][]Option{{WithUnitSearchPaths(dir), root}, {root, WithUnitSearchPaths(dir)}} {
		if _, err := New(opts...); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCapabilityCompiledUnits(t *testing.T) {
	dir := t.TempDir()
	hostSource(t, dir, "Lib.pas", "unit Lib; interface implementation initialization Print('compiled'); end.")
	hostSource(t, dir, "Extra.pas", "unit Extra; interface implementation end.")
	for _, restricted := range []bool{false, true} {
		opts := []Option{WithUnitSearchPaths(dir)}
		if restricted {
			opts = append(opts, sourceGrants(dir))
		}
		compiler := newHostEngine(t, opts...)
		runner := newHostEngine(t, WithOutput(nil), WithCapabilities(Capabilities{}))
		for _, template := range []bool{false, true} {
			t.Run(fmt.Sprintf("restricted=%t/template=%t", restricted, template), func(t *testing.T) {
				var p *Program
				var err error
				if template {
					p, err = compiler.CompileTemplate("<?pas uses Lib; ?>", TemplateOptions{IncludeDir: dir})
				} else {
					p, err = compiler.Compile("uses Lib;")
				}
				if err != nil {
					t.Fatal(err)
				}
				checkHostRun(t, runner, p, "compiled")
				for _, registry := range []*units.UnitRegistry{p.unitRegistry, p.unitRegistry.CloneForExecution()} {
					if _, err := registry.LoadUnit("lib", nil); err != nil {
						t.Errorf("compiled dependency unavailable: %v", err)
					}
					if u, err := registry.LoadUnit("Extra", []string{dir}); err == nil || u != nil {
						t.Error("discovered a new dependency after compilation")
					}
				}
			})
		}
	}
}

func TestCapabilityUnitPhaseServices(t *testing.T) {
	dir := t.TempDir()
	path := hostSource(t, dir, "Lib.pas", `unit Lib; interface implementation
		initialization Print({$I %TIMESTAMP%});
		finalization Print(LoadTextFromFile('data')); end.`)
	h := testClock()
	c := Capabilities{SourceRoots: []string{dir}, Clock: true, ReadFiles: true}
	compiler := newHostEngine(t, WithPlatform(h), WithCapabilities(c))
	p, err := compiler.Compile("uses Lib; Print('body');")
	if err != nil {
		t.Fatal(err)
	}
	page, err := compiler.CompileTemplate("<?pas uses Lib; ?>body", TemplateOptions{IncludeDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		program *Program
		name    string
		mode    CompileMode
	}{
		{p, "AST", CompileModeAST}, {page, "template", CompileModeAST}, {p, "VM", CompileModeBytecode},
	} {
		t.Run(tc.name, func(t *testing.T) {
			live := testClock()
			live.fs.files["data"] = []byte("live")
			e := func(grant bool) *Engine {
				return newHostEngine(t, WithPlatform(live), WithCompileMode(tc.mode), WithOutput(nil),
					WithCapabilities(Capabilities{ReadFiles: grant}))
			}
			checkDeniedFinalizer(t, e(false), tc.program, live)
			checkHostRun(t, e(true), tc.program, "42bodylive")
			if len(live.fs.reads) != 1 || live.reads != 0 || h.reads != 2 || len(h.fs.reads) != 0 {
				t.Errorf("live clock/files=%d/%v, compiler=%d/%v", live.reads, live.fs.reads, h.reads, h.fs.reads)
			}
		})
	}
}

func checkDeniedFinalizer(t *testing.T, e *Engine, p *Program, live *clockPlatform) {
	t.Helper()
	r, err := e.Run(p)
	if err == nil || !strings.Contains(err.Error(), "file read access denied") ||
		!strings.Contains(err.Error(), "finalization") || r == nil || r.Success || r.Output != "42body" ||
		len(live.fs.reads) != 0 {
		t.Fatalf("denied finalizer: %+v, %v, reads=%v", r, err, live.fs.reads)
	}
}

func TestCapabilityHostUnitPreflight(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct{ name, decl, body, end, main, want string }{
		{"ordinary", "", "HostFn()", "", "Print(Lib.Answer());", "init42end"},
		{"alias", "function Wrapped:Integer; external 'HostFn';", "Wrapped()", "", "Print(Lib.Answer());", "init42end"},
		{"finalization", "", "1", "Print(HostFn());", "Print(Lib.Answer());", "init142end"},
		{"main", "", "1", "", "Print(HostFn());", "init42end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit := "unit Lib; interface function Answer: Integer; implementation " + tc.decl +
				" function Answer: Integer; begin Result:=" + tc.body + " end; initialization Print('init'); BeforeRun(); finalization " + tc.end + " Print('end'); end."
			hostSource(t, dir, "Lib.pas", unit)
			var initCalls, calls int
			create := func(names ...string) *Engine {
				return typedHostEngine(t, map[string]any{
					"BeforeRun": func() { initCalls++ },
					"HostFn":    func() int64 { calls++; return 42 },
				}, WithCapabilities(Capabilities{SourceRoots: []string{dir}, HostCalls: names}))
			}
			denied := create("BeforeRun", "Wrapped")
			p, err := denied.Compile("uses Lib; " + tc.main)
			if err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			denied.SetOutput(&out)
			r, err := denied.Run(p)
			requireHostError(t, err, "HostFn", "access denied")
			if r != nil || out.Len() != 0 || initCalls != 0 || calls != 0 {
				t.Fatalf("checked denial: %+v %v, output=%q init=%d calls=%d", r, err, out.String(), initCalls, calls)
			}
			checkHostRun(t, create("BeforeRun", "HOSTFN"), p, tc.want)
			if initCalls != 1 || calls != 1 {
				t.Errorf("init=%d calls=%d, want one each", initCalls, calls)
			}
		})
	}
}

func TestCapabilityHostUnitExport(t *testing.T) {
	dir := t.TempDir()
	for _, declaration := range []string{
		"interface function Answer: Integer; external 'GoValue'; implementation",
		"interface function Answer: Integer; implementation function Answer: Integer; external 'GoValue';",
	} {
		hostSource(t, dir, "Bridge.pas", "unit Bridge; "+declaration+" initialization BeforeRun(); end.")
		for _, source := range []string{"uses Bridge; Print(Bridge.Answer());", "uses Bridge; Print(Answer());"} {
			t.Run(declaration+source, func(t *testing.T) {
				calls := 0
				create := func(names ...string) *Engine {
					return typedHostEngine(t, map[string]any{
						"BeforeRun": func() { calls++ },
						"GoValue":   func() int64 { calls++; return 42 },
					}, WithCapabilities(Capabilities{SourceRoots: []string{dir}, HostCalls: names}))
				}
				e := create("BeforeRun", "GoValue")
				p, err := e.Compile(source)
				if err != nil {
					t.Fatal(err)
				}
				checkHostRun(t, e, p, "42")
				if calls != 2 {
					t.Errorf("granted calls=%d, want two", calls)
				}
				calls = 0
				r, err := create("BeforeRun", "Answer").Run(p)
				requireHostError(t, err, "GoValue", "access denied")
				if calls != 0 || r != nil {
					t.Errorf("denied: %+v, %v, calls=%d", r, err, calls)
				}
			})
		}
	}
}

// B can select the public signature of A.Answer before A's implementation
// has been analyzed. The selected binding must still participate in preflight.
func TestCapabilityDeferredHostUnit(t *testing.T) {
	dir := t.TempDir()
	hostSource(t, dir, "A.pas", `unit A; interface function Answer: Integer;
		implementation uses B;
		function Answer: Integer; external 'GoValue';
		initialization BeforeRun(); end.`)
	for _, expr := range []string{"A.Answer()", "Answer()"} {
		t.Run(expr, func(t *testing.T) {
			hostSource(t, dir, "B.pas", "unit B; interface uses A; implementation initialization Print("+expr+"); end.")
			for _, source := range []string{"uses A;", "uses B;"} {
				t.Run(source, func(t *testing.T) {
					checkDeferredHostUnit(t, dir, source)
				})
			}
		})
	}

	hostSource(t, dir, "B.pas", "unit B; interface uses A; implementation initialization Print(7); end.")
	e := typedHostEngine(t, map[string]any{"BeforeRun": func() {}},
		WithCapabilities(Capabilities{SourceRoots: []string{dir}, HostCalls: []string{"BeforeRun"}}))
	runSource(t, e, "", "uses B;", "7")
}

func checkDeferredHostUnit(t *testing.T, dir, source string) {
	t.Helper()
	calls := 0
	before := func() { calls++ }
	value := func() int64 { calls++; return 42 }
	compiler := typedHostEngine(t, map[string]any{"BeforeRun": before}, sourceGrants(dir))
	p, err := compiler.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		fn   any
		want string
	}{
		{value, "access denied"}, {nil, "not registered"},
		{func() string { calls++; return "wrong" }, "incompatible signature"},
	} {
		names := []string{"BeforeRun"}
		if tc.want != "access denied" {
			names = append(names, "GoValue")
		}
		denied := typedHostEngine(t, map[string]any{"BeforeRun": before}, hostCalls(names...))
		if tc.fn != nil {
			if err := denied.RegisterFunction("GoValue", tc.fn); err != nil {
				t.Fatal(err)
			}
		}
		calls = 0
		r, err := denied.Run(p)
		requireHostError(t, err, "GoValue", tc.want)
		if r != nil || calls != 0 {
			t.Errorf("%s: %+v %v, calls=%d", tc.want, r, err, calls)
		}
	}
	calls = 0
	allowed := typedHostEngine(t, map[string]any{"BeforeRun": before, "GoValue": value}, hostCalls("BeforeRun", "GoValue"))
	checkHostRun(t, allowed, p, "42")
	if calls != 2 {
		t.Errorf("granted calls=%d, want 2", calls)
	}
}

func TestDependencyClockGrants(t *testing.T) {
	root := t.TempDir()
	const macro = "Print({$I %TIMESTAMP%});"
	hostSource(t, root, "stamp.inc", macro)
	hostSource(t, root, "Stamp.pas", "unit Stamp; interface implementation initialization {$I 'stamp.inc'} end.")
	h := testClock()
	denied := newHostEngine(t, WithPlatform(h), WithOutput(nil), sourceGrants(root))
	allowed := newHostEngine(t, WithPlatform(h), WithOutput(nil), WithCapabilities(Capabilities{SourceRoots: []string{root}, Clock: true}))
	for _, s := range []string{"uses Stamp;", "{$I 'stamp.inc'}"} {
		h.reads = 0
		requireSourceError(t, denied, "main.dws", s, "clock access denied")
		if h.reads != 0 {
			t.Error("denied dependency read the clock")
		}
		runSource(t, allowed, "main.dws", s, "42")
		if h.reads != 1 {
			t.Errorf("%q used the clock %d times", s, h.reads)
		}
	}
	for _, s := range []string{"<?pas " + macro + " ?>", "<?pas uses Stamp; ?>", "<%pas2js " + macro + " %>"} {
		h.reads = 0
		opts := TemplateOptions{IncludeDir: root}
		if p, err := denied.CompileTemplate(s, opts); p != nil || err == nil || !strings.Contains(err.Error(), "clock access denied") || h.reads != 0 {
			t.Errorf("denied template %q: %v, %v, %d reads", s, p, err, h.reads)
		}
		p, err := allowed.CompileTemplate(s, opts)
		if err != nil || h.reads != 1 {
			t.Errorf("granted template %q: %v, reads %d", s, err, h.reads)
			continue
		}
		if strings.HasPrefix(s, "<?pas") {
			checkHostRun(t, denied, p, "42")
		}
	}
}

func requireSourceError(t *testing.T, e *Engine, name, source, part string) {
	t.Helper()
	p, err := e.CompileNamed(name, source)
	var ce *CompileError
	if p != nil || !errors.As(err, &ce) || !strings.Contains(err.Error(), part) {
		t.Fatalf("CompileNamed(%q,%q) = %v, %v, want compilation failure containing %q", name, source, p, err, part)
	}
}

func runSource(t *testing.T, e *Engine, name, source, want string) {
	t.Helper()
	p, err := e.CompileNamed(name, source)
	if err != nil {
		t.Fatal(err)
	}
	checkHostRun(t, e, p, want)
}

func TestSourceGrants(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "lib")
	main := filepath.Join(root, "Main.dws")
	other := filepath.Join(dir, "outside.dws")
	hostSource(t, dir, "part.inc", "Print('outside');")
	hostSource(t, root, "part.inc", "Print('in');")
	hostSource(t, root, "nested/child.inc", "{$I '../part.inc'}")
	hostSource(t, root, "nested/escape.inc", "{$I '../../part.inc'}")
	hostSource(t, root, "Lib.pas", "unit Lib; interface implementation initialization {$I 'nested/child.inc'} end.")
	hostSource(t, root, "UnsafeUnit.pas", "unit UnsafeUnit; interface implementation initialization {$I 'nested/escape.inc'} end.")
	hostSource(t, dir, "ImplicitPath.pas", "unit ImplicitPath; interface implementation initialization Print('outside'); end.")
	t.Setenv("DWSCRIPT_PATH", dir)
	t.Chdir(dir)
	option := sourceGrants("lib")
	hostModes(t, func(t *testing.T, mode Option) {
		t.Chdir(dir)
		h := &memPlatform{fs: newMemFS()}
		e := newHostEngine(t, mode, WithOutput(nil), WithPlatform(h), option)
		empty := newHostEngine(t, mode, WithOutput(nil), sourceGrants())
		const inc = "{$I 'part.inc'}"
		requireSourceError(t, empty, main, inc, "denied")
		requireSourceError(t, empty, "", "uses ImplicitPath;", "ImplicitPath")
		requireSourceError(t, empty, "", inc, "denied")
		requireSourceError(t, e, other, inc, "denied")
		requireSourceError(t, e, other, "uses ImplicitPath;", "ImplicitPath")
		requireSourceError(t, e, "", "uses ImplicitPath;", "ImplicitPath")
		requireSourceError(t, e, main, "{$I '../part.inc'}", "denied")
		requireSourceError(t, e, main, fmt.Sprintf("{$I '%s'}", filepath.Join(dir, "part.inc")), "denied")
		requireSourceError(t, e, main, "{$I 'nested/escape.inc'}", "denied")
		requireSourceError(t, e, main, "uses UnsafeUnit;", "denied")
		t.Chdir(t.TempDir())
		runSource(t, empty, "", "uses System; Print(5);", "5")
		runSource(t, empty, other, "{$ifdef NEVER}{$I 'part.inc'}{$endif} Print(7);", "7")
		runSource(t, e, main, "{$I 'nested/child.inc'}", "in")
		runSource(t, e, "Main.dws", "uses Lib; "+inc+" Print({$I %MAINFILE%});", "ininMain.dws")
		runSource(t, e, "", "uses Lib;", "in")
		if len(h.fs.reads)+len(h.fs.wrote) != 0 {
			t.Fatalf("compiler touched platform: %+v", h.fs)
		}
	})
}

func TestSourceGrantSearch(t *testing.T) {
	root := t.TempDir()
	other := t.TempDir()
	hostSource(t, root, "Main.dws", "this file must never be opened")
	hostSource(t, root, "Main.pas", "unit Main; interface implementation initialization Print(1); end.")
	hostSource(t, root, "B.pas", "unit B; interface uses A; implementation end.")
	hostSource(t, root, "A.pas", "unit A; interface uses B; implementation end.")
	hostSource(t, root, "cycle.inc", "{$I './cycle.inc'}")
	hostSource(t, other, "MAIN.pas", "unit Main; interface implementation initialization Print(2); end.")
	e := newHostEngine(t, WithOutput(nil), sourceGrants(root, other))
	runSource(t, e, "Main.dws", "uses Main;", "1")
	for _, path := range []string{"/Main.dws", "/./Main.dws", "//Main.dws", "/sub/../Main.dws"} {
		t.Run(path, func(t *testing.T) {
			name := root + filepath.FromSlash(path)
			runSource(t, e, name, "uses Main; Print({$I %MAINFILE%});", "1"+name)
		})
	}
	runSource(t, newHostEngine(t, WithOutput(nil), sourceGrants(root, other), WithUnitSearchPaths(other)), "Main.dws", "uses Main;", "2")
	requireSourceError(t, e, "Main.dws", "uses A;", "Circular")
	requireSourceError(t, e, "Main.dws", "{$I 'cycle.inc'}", "cyclic")
}

func TestSourceGrantCaseCollision(t *testing.T) {
	root := t.TempDir()
	hostSource(t, root, "Lib.pas", "unit Lib; interface implementation initialization Print('one'); end.")
	hostSource(t, root, "LIB.pas", "unit LIB; interface implementation initialization Print('two'); end.")
	if entries, err := os.ReadDir(root); err != nil {
		t.Fatal(err)
	} else if len(entries) != 2 {
		t.Skip("case-insensitive filesystem")
	}
	e := newHostEngine(t, WithOutput(nil), sourceGrants(root))
	runSource(t, e, "", "uses Lib;", "one")
	runSource(t, e, "", "uses LIB;", "two")
	requireSourceError(t, e, "", "uses lib;", "ambiguous")
}

func hostSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func TestSourceGrantLinks(t *testing.T) {
	dir := t.TempDir()
	root := filepath.Join(dir, "lib")
	main := filepath.Join(root, "main.dws")
	hostSource(t, root, "ok.inc", "Print(1);")
	hostSource(t, dir, "other.inc", "Print(2);")
	hostSource(t, dir, "Secret.pas", "unit Secret; interface implementation initialization Print(3); end.")
	hostSymlink(t, "ok.inc", filepath.Join(root, "local.inc"))
	hostSymlink(t, "../other.inc", filepath.Join(root, "outside.inc"))
	hostSymlink(t, "../Secret.pas", filepath.Join(root, "SECRET.pas"))
	hostSymlink(t, "..", filepath.Join(root, "up"))
	e := newHostEngine(t, WithOutput(nil), sourceGrants(root))
	runSource(t, e, main, "{$I 'local.inc'}", "1")
	for _, src := range []string{"{$I 'outside.inc'}", "{$I 'up/other.inc'}", "uses Secret;", "uses SECRET;"} {
		requireSourceError(t, e, main, src, "denied")
	}
	requireSourceError(t, e, filepath.Join(root, "up/main.dws"), "uses Secret;", "denied")
	if err := os.Rename(root, filepath.Join(dir, "old")); err != nil {
		t.Fatal(err)
	}
	hostSymlink(t, dir, root)
	requireSourceError(t, e, main, "{$I 'other.inc'}", "denied")
}

func TestTemplateSourceGrants(t *testing.T) {
	root, other := t.TempDir(), t.TempDir()
	for _, d := range []string{root, other} {
		hostSource(t, d, "body.inc", "Print('granted-source');")
		hostSource(t, d, "nested/part.html", "page<?pas {$I '../body.inc'} ?>")
		hostSource(t, d, "Lib.pas", "unit Lib; interface implementation initialization {$I 'body.inc'} end.")
	}
	for _, checked := range []bool{false, true} {
		e := newHostEngine(t, WithOutput(nil), sourceGrants(root), WithTypeCheck(checked))
		for _, src := range []string{
			"<?pas {$I 'body.inc'} ?>", "<?pas {$F 'nested/part.html'} ?>",
			"<%pas2js {$I 'body.inc'} %>", "<?pas uses Lib; ?>", "<%pas2js uses Lib; %>",
		} {
			opt := TemplateOptions{IncludeDir: other}
			if p, err := e.CompileTemplate(src, opt); p != nil || err == nil {
				t.Errorf("ungranted template root %q: %v, %v", src, p, err)
			}
			opt.IncludeDir = root
			p, err := e.CompileTemplate(src, opt)
			if err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			r, err := e.Run(p)
			if err != nil || r == nil || !strings.Contains(r.Output, "granted-source") {
				t.Fatalf("%s: %+v, %v", src, r, err)
			}
		}
	}
}

func TestTemplateUnitSourceGrants(t *testing.T) {
	root, site := t.TempDir(), t.TempDir()
	hostSource(t, root, "UnitPart.pas", "unit UnitPart; interface implementation initialization {$I 'body.inc'} end.")
	hostSource(t, root, "body.inc", "Print('unit part');")
	hostSource(t, site, "body.inc", "Print('wrong directory');")
	hostSource(t, site, "outer.html", "<%pas2js {$I 'body.inc'} %>")
	e := newHostEngine(t, WithOutput(nil), sourceGrants(site, root), WithUnitSearchPaths(root))
	for _, opts := range []TemplateOptions{{}, {IncludeDir: site}} {
		p, err := e.CompileTemplate("<?pas uses UnitPart; ?>", opts)
		if err != nil {
			t.Fatal(err)
		}
		checkHostRun(t, e, p, "unit part")
	}
	hostSymlink(t, site, filepath.Join(root, "outside"))
	for _, tc := range []struct {
		src string
		opt TemplateOptions
	}{
		{"<?pas {$F 'outer.html'} ?>", TemplateOptions{IncludeDir: filepath.Join(root, "outside")}},
		{"<%pas2js {$I 'outside/body.inc'} %>", TemplateOptions{IncludeDir: root}},
		{"<?pas {$I 'outside/body.inc'} ?>", TemplateOptions{Filename: filepath.Join(root, "main.dws")}},
	} {
		if p, err := e.CompileTemplate(tc.src, tc.opt); p != nil || err == nil {
			t.Errorf("link escaped template root: %q, %v", tc.src, err)
		}
	}
}

func TestSourceGrantUnitDirectory(t *testing.T) {
	root := t.TempDir()
	file := hostSource(t, root, "unit-file", "contents")
	link := filepath.Join(root, "link")
	hostSymlink(t, t.TempDir(), link)
	for _, path := range []string{file, link} {
		if e, err := New(sourceGrants(root), WithUnitSearchPaths(path)); e != nil || err == nil {
			t.Errorf("accepted unit directory %s: %v, %v", path, e, err)
		}
	}
}

func TestSourceAndRuntimeFilesAreIndependent(t *testing.T) {
	root := t.TempDir()
	body := hostSource(t, root, "body.inc", "Print('loaded');")
	name := filepath.Join(root, "main.dws")
	inc := "{$I 'body.inc'}"
	read := "Print('before');\n  Print(LoadTextFromFile('" + strings.ReplaceAll(body, "'", "''") + "'));"
	hostModes(t, func(t *testing.T, mode Option) {
		source := newHostEngine(t, mode, WithOutput(nil), sourceGrants(root))
		files := newHostEngine(t, mode, WithOutput(nil), WithCapabilities(Capabilities{ReadFiles: true}))
		runSource(t, source, name, inc, "loaded")
		requireSourceError(t, files, name, inc, "denied")
		checkHostOperation(t, source, read, false, "", "file read", 9)
		checkHostOperation(t, files, read, true, "beforePrint('loaded');", "file read", 9)
	})
}
