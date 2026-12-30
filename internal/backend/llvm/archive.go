// Package llvm links DWScript programs with their native Go runtime.
package llvm

import (
	"context"
	"embed"
	"os"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend/compiled"
	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	identcore "github.com/cwbudde/go-dws/internal/identcore"
)

// Only the runtime sources shipped with this compiler are built. Never
// discover or build packages from the script's working directory.
//
//go:embed bridge/*.go module/*.txt
var sources embed.FS

// BuildRuntime compiles the embedded runtime into a reusable native archive.
// The caller owns dir, including the archive and all build sources.
func BuildRuntime(ctx context.Context, dir string) (*toolchain.Archive, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if dir == "" {
		return nil, os.ErrInvalid
	}
	root, err := os.MkdirTemp(dir, "dws-runtime-*")
	if err != nil {
		return nil, err
	}
	if err := extractModule(root); err != nil {
		return nil, err
	}
	base := filepath.Join(root, "internal", "backend")
	if err := extract(compiled.RuntimeSources, filepath.Join(base, "compiled"), "rt"); err != nil {
		return nil, err
	}
	if err := extract(sources, filepath.Join(base, "llvm"), "bridge"); err != nil {
		return nil, err
	}
	return toolchain.BuildRuntime(ctx, dir, filepath.Join(base, "llvm", "bridge"))
}

// The archive imports the same version of x/text as the compiler and
// the same identifier comparison as pkg/ident. Check both pins in tests.
func extractModule(root string) error {
	for _, file := range []string{"go.mod", "go.sum"} {
		data, err := sources.ReadFile("module/" + file + ".txt")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(root, file), data, 0600); err != nil {
			return err
		}
	}
	dir := filepath.Join(root, "pkg", "ident")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "equal.go"), []byte(identcore.Source), 0600)
}

func extract(sources embed.FS, base, pkg string) error {
	dst := filepath.Join(base, pkg)
	if err := os.MkdirAll(dst, 0700); err != nil {
		return err
	}
	entries, err := sources.ReadDir(pkg)
	if err != nil {
		return err
	}
	for _, file := range entries {
		if strings.HasSuffix(file.Name(), "_test.go") {
			continue
		}
		data, err := sources.ReadFile(pkg + "/" + file.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dst, file.Name()), data, 0600); err != nil {
			return err
		}
	}
	return nil
}
