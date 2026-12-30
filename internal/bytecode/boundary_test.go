package bytecode

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The emitter accepts verified SSA. The VM shares runtime values and host
// services, but has no source tree to interpret when running a DWC file.
func TestBytecodeProductionBoundary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("reading package files: %v", err)
	}
	const module = "github.com/cwbudde/go-dws/"
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range file.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			switch strings.TrimPrefix(path, module) {
			case "pkg/ast", "pkg/dwscript", "internal/interp", "internal/interp/contracts", "internal/interp/evaluator",
				"internal/frontend", "internal/lower", "internal/parser", "internal/semantic":
				t.Errorf("%s imports %s, keep execution independent of the source pipeline", name, path)
			}
		}
	}
}
