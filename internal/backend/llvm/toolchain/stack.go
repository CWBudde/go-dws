package toolchain

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/llir/llvm/ir"
)

const maxFrameBytes = 256 << 10

// StackReserve is checked at the start of each generated procedure. Budget
// for the rest of that frame, an intervening native callback and dispatcher,
// the next procedure's entry, and the C archive's transition overhead.
const StackReserve = 5 * maxFrameBytes

// Check Clang's actual static frame sizes, including spills, before linking.
// Counting parameters or LLVM alloca instructions misses spill slots even in
// branches that will never execute. Generated code has no dynamic allocas.
func compileObject(ctx context.Context, dir, src string, m *ir.Module) (string, error) {
	path := filepath.Join(dir, "program.o")
	cmd := exec.CommandContext(ctx, "clang", "-c", "-fstack-usage", src, "-o", path)
	// Keep crash reports and intermediate files with the build, as in Link.
	cmd.Env = append(cmd.Environ(), "TMPDIR="+dir)
	if err := run(ctx, cmd, "compiling LLVM module"); err != nil {
		return "", err
	}
	n := 0
	for _, f := range m.Funcs {
		if len(f.Blocks) != 0 {
			n++
		}
	}
	if n != 0 {
		report, err := os.Open(filepath.Join(dir, "program.su"))
		if err != nil {
			return "", fmt.Errorf("opening Clang stack report: %w", err)
		}
		if err := errors.Join(checkFrames(report, n), report.Close()); err != nil {
			return "", err
		}
	}
	return path, nil
}

func checkFrames(report io.Reader, want int) error {
	sc := bufio.NewScanner(report)
	n := 0
	for sc.Scan() {
		fields := strings.Split(sc.Text(), "\t")
		if len(fields) != 3 || fields[2] != "static" {
			return fmt.Errorf("invalid or dynamic LLVM stack frame: %q", sc.Text())
		}
		size, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			return fmt.Errorf("invalid LLVM frame size: %w", err)
		}
		if size > maxFrameBytes {
			return fmt.Errorf("LLVM stack frame %s needs %d bytes, limit %d", fields[0], size, maxFrameBytes)
		}
		n++
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("reading Clang stack report: %w", err)
	}
	if n != want {
		return fmt.Errorf("compiler reported %d stack frames for %d functions", n, want)
	}
	return nil
}
