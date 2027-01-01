//go:build !js

package dwscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestCapabilityTemplateClockBranches(t *testing.T) {
	dir := t.TempDir()
	hostSource(t, dir, "yes.inc", "Print('yes');")
	hostSource(t, dir, "switch.inc", "const Stamp = {$I %TIMESTAMP%}; {$IF Stamp > 0} {$I 'yes.inc'} {$ENDIF}")
	opts := TemplateOptions{IncludeDir: dir}
	for _, tc := range []struct{ name, code, want string }{
		{"active", "const Stamp = {$I %TIMESTAMP%}; {$IF Stamp > 0} {$I 'yes.inc'} {$ENDIF}", "yes"},
		{"inactive", "const Stamp = {$I %TIMESTAMP%}; {$IF Stamp < 0} {$I 'missing.inc'} {$ENDIF} Print('active');", "active"},
		{"date", "const D = {$I %DATE%}; {$IF D <> '0001-01-01'} {$I 'yes.inc'} {$ENDIF}", "yes"},
		{"nested", "{$I 'switch.inc'}", "yes"},
	} {
		for _, explicit := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/explicit=%t", tc.name, explicit), func(t *testing.T) {
				h := testClock()
				options := []Option{WithPlatform(h), WithOutput(nil)}
				if explicit {
					options = append(options, WithCapabilities(Capabilities{SourceRoots: []string{dir}, Clock: true}))
				}
				e := newHostEngine(t, options...)
				runSource(t, e, dir+"/main.dws", tc.code, tc.want)
				h.reads = 0
				p, err := e.CompileTemplate("<?pas "+tc.code+" ?>", opts)
				if err != nil {
					t.Fatal(err)
				}
				checkHostRun(t, e, p, tc.want)
				want := 0
				if explicit {
					want = 1
				}
				if h.reads != want {
					t.Errorf("configured clock reads = %d, want %d", h.reads, want)
				}
			})
		}
	}
}

func TestCapabilityTemplateClockDenial(t *testing.T) {
	dir := t.TempDir()
	const code = "\nconst Stamp = {$I %TIMESTAMP%}; {$IF Stamp < 0} {$I 'missing.inc'} {$ENDIF}"
	h := testClock()
	e := newHostEngine(t, WithPlatform(h), sourceGrants(dir))
	hostSource(t, dir, "clock.inc", code)
	for _, src := range []string{"<?pas " + code + " ?>", "<?pas {$I 'clock.inc'} ?>", "<%pas2js " + code + " %>"} {
		var d []TemplateDiagnostic
		p, err := e.CompileTemplate(src, TemplateOptions{
			IncludeDir:   dir,
			OnDiagnostic: func(diag TemplateDiagnostic) { d = append(d, diag) },
		})
		if p != nil || err == nil || !strings.Contains(err.Error(), "clock access denied") ||
			len(d) != 1 || d[0].Line != 2 || d[0].Column != 17 || h.reads != 0 {
			t.Errorf("%s: %v, %v, diagnostics=%+v, reads=%d", src, p, err, d, h.reads)
		}
	}
}

func TestCapabilityTemplateUnitSearch(t *testing.T) {
	page, lib := t.TempDir(), t.TempDir()
	hostSource(t, lib, "Numbers.pas", "unit Numbers; interface implementation initialization Print(42); end.")
	const source = "<?pas uses Numbers; ?>"
	opts := TemplateOptions{IncludeDir: page}
	compiler := newHostEngine(t, WithOutput(nil), sourceGrants(page, lib))
	p, err := compiler.CompileTemplate(source, opts)
	if err != nil {
		t.Fatal(err)
	}
	checkHostRun(t, compiler, p, "42")
	narrow := newHostEngine(t, sourceGrants(page, lib), WithUnitSearchPaths(page))
	if p, err := narrow.CompileTemplate(source, opts); p != nil || err == nil || !strings.Contains(err.Error(), "Numbers") {
		t.Errorf("explicit paths: %v, %v", p, err)
	}
}
