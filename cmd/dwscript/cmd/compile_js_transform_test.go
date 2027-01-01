package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
)

func TestCompileJS_TransformFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.dws")
	out := filepath.Join(dir, "previous.js")
	if err := os.WriteFile(out, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	// Each trusted block passes its own syntax and control-flow checks.
	// Combining the declarations in one scope must fail during the actual
	// whole-program transform, before the CLI replaces the previous file.
	r := fixtureconfig.AnalyzeJavaScript(path, "asm const x = 1; end; asm const x = 2; end;")
	m, err := lower.JavaScript(r)
	if err != nil {
		t.Fatal(err)
	}
	format := compileFormat{extension: ".js", emit: func(*ir.Module) ([]byte, error) {
		return js.EmitHarness(m, js.Options{Obfuscate: true})
	}}
	size, err := format.compile(t.Context(), "PrintLn(42);", path, out)
	if size != 0 || err == nil || !strings.Contains(err.Error(), "generated JavaScript") {
		t.Fatalf("transform returned %d bytes, %v", size, err)
	}
	if data, err := os.ReadFile(out); err != nil || string(data) != "keep" {
		t.Errorf("existing output changed: %q, %v", data, err)
	}
}
