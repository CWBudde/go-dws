package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// replaceFile atomically replaces an existing file, so that an interrupted or
// failed write leaves the original intact. It follows symbolic links and keeps
// the mode and owner. Other hard links keep the old content.
func replaceFile(filename string, data []byte) error {
	return replaceExisting(context.Background(), filename, data)
}

// writeBytecode publishes only a complete artifact. A new file keeps the
// private permissions of CreateTemp. Resolve existing links before staging.
func writeBytecode(ctx context.Context, filename string, data []byte) error {
	if _, err := os.Lstat(filename); os.IsNotExist(err) {
		return stageFile(ctx, filename, data, nil)
	} else if err != nil {
		return err
	}
	return replaceExisting(ctx, filename, data)
}

func replaceExisting(ctx context.Context, filename string, data []byte) error {
	target, err := filepath.EvalSymlinks(filename)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", target)
	}

	// Renaming needs no write access to the file itself. Open it without
	// truncating so that read-only files are still refused.
	original, err := os.OpenFile(target, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if err := original.Close(); err != nil {
		return err
	}

	return stageFile(ctx, target, data, info)
}

func stageFile(ctx context.Context, target string, data []byte, info os.FileInfo) (err error) {
	tmp, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".*.tmp")
	if err != nil {
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		if closeErr := tmp.Close(); closeErr != nil && !errors.Is(closeErr, os.ErrClosed) {
			err = errors.Join(err, closeErr)
		}
		err = errors.Join(err, os.Remove(tmp.Name()))
	}()

	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if info != nil {
		// Changing the owner can clear mode bits, so restore the mode afterwards.
		if err := copyOwner(tmp, info); err != nil {
			return fmt.Errorf("cannot preserve file ownership: %w", err)
		}
		if err := tmp.Chmod(info.Mode()); err != nil {
			return fmt.Errorf("cannot preserve file mode: %w", err)
		}
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), target)
}
