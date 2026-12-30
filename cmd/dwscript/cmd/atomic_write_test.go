package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestWriteBytecodeCancelled(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.dwc")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for _, existing := range []bool{false, true} {
		if existing {
			if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		if err := writeBytecode(ctx, path, []byte("replacement")); !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if !existing {
			if len(files) != 0 {
				t.Fatalf("left temporary output %v", files)
			}
			continue
		}
		if data, err := os.ReadFile(path); len(files) != 1 || err != nil || string(data) != "original" {
			t.Fatalf("left %v, %q, %v", files, data, err)
		}
	}
}
