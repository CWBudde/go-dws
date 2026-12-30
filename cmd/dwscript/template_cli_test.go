package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestTemplateCLI(t *testing.T) {
	dir := t.TempDir()
	const source = `<?pas var n:=1; {$F 'body.html'} ?>|<?pas PrintLn('ok') ?>`
	path := writeCompileFile(t, dir, "index.html", source)
	writeCompileFile(t, dir, "body.html", `<?pas {$ifdef EXTRA}n+=2;{$endif} ?><b><?pas=n?></b>`)
	writeCompileFile(t, dir, "Helper.pas", `unit Helper; interface procedure Hi; implementation procedure Hi;begin PrintLn('hello');end;end.`)
	for _, tc := range []struct {
		name, want string
		args       []string
	}{
		{"literal", "<p>π</p>\n", []string{"--template", "-e", "<p>π</p>\n"}},
		{"empty", "", []string{"--template", "-e", ""}},
		{"unit", "hello\r\n", []string{"--template", "-I", dir, "-e", "<?pas uses Helper; Hi; ?>"}},
		{"envelope", "Errors >>>>\nWarning: hi [line: 1, column: 9]\nResult >>>>\nok", []string{"--template", "--hints", "normal", "--test-envelope", "-e", "<?pas {$WARNING 'hi'} ?>ok"}},
		{"include", "<b>3</b>|ok\r\n", []string{"--template", "--define", "EXTRA", path}},
		{"eval root", "<b>1</b>|ok\r\n", []string{"--template", "--include-dir", dir, "-e", source}},
		{"compile only", "", []string{"--template", "--compile-only", path}},
		{"ordinary", "ok\n", []string{"-e", `PrintLn('ok');`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := checkCompileCLI(t, 0, tc.want, append([]string{"run"}, tc.args...)...); got != "" {
				t.Errorf("stderr: %s", got)
			}
		})
	}
	for _, args := range [][]string{
		{path}, {"--template", "--bytecode", path}, {"--template", "program.dwc"},
		{"--template-release", "-e", "Print(1)"},
		{"--template", "--memory-test-host", "--test-envelope", path},
		{"--template", "--type-check=false", "-e", "<%pas2js Print(Unknown); %>"},
		{"--template", "--include-dir", dir, "-e", `<?pas {$F '../escape.html'} ?>`},
	} {
		if got := checkCompileCLI(t, 1, "", append([]string{"run"}, args...)...); got == "" {
			t.Errorf("missing failure diagnostic for %q", args)
		}
	}
}

func TestTemplateCLIDiagnostics(t *testing.T) {
	dir := t.TempDir()
	source := "<p>rendered text</p>\r\nβ<?pas=Missing?>"
	path := writeCompileFile(t, dir, "page.html", source)
	pretty := checkCompileCLI(t, 1, "", "run", "--template", path)
	if !strings.Contains(pretty, "β<?pas=Missing?>") || !strings.Contains(pretty, "2:8") || strings.Contains(pretty, "Print(") {
		t.Errorf("wrong source annotation: %s", pretty)
	}
	plain := checkCompileCLI(t, 1, "", "run", "--template", "--compile-only", path)
	if !strings.Contains(plain, "Missing") || !strings.Contains(plain, "[line: 2, column: 8]") {
		t.Errorf("wrong wire diagnostic: %s", plain)
	}
	main := writeCompileFile(t, dir, "main.html", `<?pas {$F 'page.html'} ?>`)
	stderr := checkCompileCLI(t, 1, "", "run", "--template", main)
	if !strings.Contains(stderr, "page.html") || strings.Contains(stderr, "main.html") {
		t.Errorf("wrong included file: %s", stderr)
	}
}

func TestTemplateCLIEqualsGo(t *testing.T) {
	root := t.TempDir()
	units := t.TempDir()
	writeCompileFile(t, units, "Helper.pas", `unit Helper; interface procedure Hi; implementation procedure Hi;begin Print('unit');end;end.`)
	src := `<?pas=1+2?><script>throw new Error('inert');<%pas2js uses Helper; Hi; procedure Unused; begin Print('omit');end; %></script>`
	path := writeCompileFile(t, root, "index.html", src)
	for _, release := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithUnitSearchPaths(units))
		if err != nil {
			t.Fatal(err)
		}
		p, err := e.CompileTemplate(src, dwscript.TemplateOptions{Filename: path, Release: release})
		if err != nil {
			t.Fatal(err)
		}
		r, err := e.Run(p)
		if err != nil {
			t.Fatal(err)
		}
		args := []string{"run", "--template", "-I", units, path}
		if release {
			args = append(args, "--template-release")
		}
		command := exec.CommandContext(t.Context(), testCLI(t), args...)
		command.Dir = filepath.Dir(path)
		got, err := command.CombinedOutput()
		if err != nil || string(got) != r.Output || !strings.HasPrefix(r.Output, "3<script>") || strings.Contains(r.Output, "omit") == release {
			t.Fatalf("release=%t: CLI (%.180q, %v) and API output differ or wrong profile", release, got, err)
		}
	}
}

func TestTemplateRuntimePositions(t *testing.T) {
	const prefix = "π\r\n"
	for _, tc := range []struct{ source, position string }{
		{"<?pas var num:=0; Print(3 div num); ?>", "[line: 2, column: 27]"},
		{"<?pas raise Exception.Create('stop'); ?>", "[line: 2, column: 37]"},
	} {
		got := checkCompileCLI(t, 1, prefix, "run", "--diagnostics=plain", "--template", "-e", prefix+tc.source)
		if !strings.Contains(got, tc.position) {
			t.Errorf("%s: %s", tc.source, got)
		}
	}
}
