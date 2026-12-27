//go:build llvm

package main

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/fixture"
	"github.com/cwbudde/go-dws/internal/testutil/backendcheck"
	"github.com/cwbudde/go-dws/internal/testutil/llvmexec"
)

func TestBackendOperationsLLVM(t *testing.T) {
	target, err := llvmexec.Target(t.Context(), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	backendcheck.CheckOperations(t, target, nil)
}

// Inspect the scratch directory whenever a category's report is emitted.
// A single archive must survive across categories. Each executable and
// its LLVM source must already have been removed.
type archiveProbe struct {
	root, archive string
	out           strings.Builder
}

func (p *archiveProbe) Write(data []byte) (int, error) {
	var current string
	err := filepath.WalkDir(p.root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch d.Name() {
		case "runtime.a":
			if current != "" {
				return fmt.Errorf("extra runtime archive %q", path)
			}
			current = path
		case "program", "program.ll":
			return fmt.Errorf("fixture artifact survived category: %s", path)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	if current == "" || p.archive != "" && current != p.archive {
		return 0, fmt.Errorf("expected a shared runtime archive, saw %q after %q", current, p.archive)
	}
	p.archive = current
	return p.out.Write(data)
}

func TestLLVMCorpusCheck(t *testing.T) {
	t.Chdir(t.TempDir())
	work := t.TempDir()
	t.Setenv("TMPDIR", work)
	write := func(dir, file, text string) {
		t.Helper()
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range strings.Fields(folders) {
		dir := filepath.Join("testdata", "fixtures", name)
		source := "array_element_var.pas"
		if name == "BuildScripts" {
			source = "array_element_var.dws"
		}
		write(dir, source, "PrintLn(42);")
		write(dir, "array_element_var.txt", "42\n")
		write(dir, "array_element_var.jstxt", "wrong")
		var floor bytes.Buffer
		r := fixture.Report{Target: "llvm", Category: name, Passed: []string{source}}
		if err := r.WriteFloor(&floor); err != nil {
			t.Fatal(err)
		}
		write(filepath.Join("testdata", "backend", "llvm"), name+".json", floor.String())
	}

	// One extra failure must trip the per-folder threshold without
	// invalidating the run or suppressing scores for later folders.
	write(filepath.Join("testdata", "fixtures", "Algorithms"), "extra.pas", "PrintLn(bad);")
	var diag bytes.Buffer
	report := archiveProbe{root: work}
	args := []string{"--target", "llvm", "--corpus", "--check", "--list-fails"}
	if code := run(t.Context(), args, &report, &diag); code != 1 || !strings.Contains(diag.String(), "90%") {
		t.Fatalf("exit %d: %s\n%s", code, report.out.String(), diag.String())
	}
	if !strings.Contains(report.out.String(), "Algorithms/extra.pas [frontend]") ||
		strings.Count(report.out.String(), "Passing executions 1   Matching compiler diagnostics 0") != 16 ||
		!strings.Contains(report.out.String(), "llvm/FunctionsVariant") {
		t.Fatalf("unexpected corpus scores: %s", report.out.String())
	}
	checkLLVMFloor(t)
	if entries, err := os.ReadDir(work); err != nil || len(entries) != 0 {
		t.Fatalf("left %v, %v", entries, err)
	}
}

func checkLLVMFloor(t *testing.T) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("testdata", "backend", "llvm", "SimpleScripts.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out, diag bytes.Buffer
	args := []string{"--target", "llvm", "--category", "SimpleScripts", "--print-floor"}
	if code := run(t.Context(), args, &out, &diag); code != 0 || diag.Len() != 0 || !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("exit %d: floor %s, diagnostics %s, want %s", code, out.String(), diag.String(), want)
	}
}
