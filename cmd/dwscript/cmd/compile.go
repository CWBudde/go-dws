package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/backend/wasm"
	"github.com/cwbudde/go-dws/internal/bytecode"
	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/spf13/cobra"
)

var (
	compileTarget  string
	outputFile     string
	skipTypeCheck  bool
	disassemble    bool
	compileVerbose bool
)

var compileCmd = &cobra.Command{
	Use:   "compile [file]",
	Short: "Compile a DWScript file to experimental bytecode, SSA IR, JavaScript, WebAssembly or a native executable",
	Long: `Compile a DWScript program without running it.

The default bytecode target writes a .dwc file. The bytecode compiler and
VM are experimental, incomplete and unmaintained. They support only a
subset of DWScript and no execution speedup is verified.

The ir target writes a verified SSA graph as readable text (.ir) for
inspection. The js target writes standalone JavaScript (.js) for Node.js.
The wasm target embeds a WebAssembly module and its JavaScript host in
a single script (.wasm.js) for Node.js 22 or later. The llvm target builds
a native executable (.native) on Linux/amd64 using Go and Clang. These
four targets require type checking and support a subset of DWScript.

Examples:
  # Compile a script to bytecode
  dwscript compile script.dws

  # Compile with custom output file
  dwscript compile --target bytecode script.dws -o output.dwc

  # Inspect the verified SSA graph
  dwscript compile --target ir script.dws

  # Compile a script to JavaScript for Node.js
  dwscript compile --target js script.dws

  # Compile to WebAssembly and run the generated host script
  dwscript compile --target wasm script.dws
  node script.wasm.js

  # Compile and run a native executable on Linux/amd64
  dwscript compile --target llvm script.dws
  ./script.native

  # Compile and show disassembled bytecode
  dwscript compile script.dws --disassemble

  # Compile bytecode without type checking
  dwscript compile script.dws --skip-type-check`,
	Args: cobra.ExactArgs(1),
	RunE: compileScript,
}

func init() {
	rootCmd.AddCommand(compileCmd)

	compileCmd.Flags().StringVar(&compileTarget, "target", "bytecode", "output format (bytecode, ir, js, wasm or llvm)")
	compileCmd.Flags().StringVarP(&outputFile, "output", "o", "", "output file (default: replace input extension with .dwc, .ir, .js, .wasm.js or .native)")
	compileCmd.Flags().BoolVar(&skipTypeCheck, "skip-type-check", false, "skip semantic type checking (bytecode only)")
	compileCmd.Flags().BoolVar(&disassemble, "disassemble", false, "show disassembled bytecode after compilation (bytecode only)")
	compileCmd.Flags().BoolVarP(&compileVerbose, "verbose", "v", false, "verbose output")
}

type compileFormat struct {
	link      func(context.Context, *ir.Module, string) (int64, error)
	emit      func(*frontend.Result, frontend.Options) ([]byte, error)
	label     string
	extension string
}

func selectCompileFormat() (compileFormat, error) {
	var format compileFormat
	switch compileTarget {
	case "bytecode":
		return compileFormat{emit: emitBytecode, label: "Bytecode", extension: ".dwc"}, nil
	case "ir":
		format = compileFormat{emit: fromIR(dumpIR), label: "IR", extension: ".ir"}
	case "js":
		format = compileFormat{emit: fromIR(js.Emit), label: "JavaScript", extension: ".js"}
	case "wasm":
		format = compileFormat{emit: fromIR(wasm.Emit), label: "WebAssembly", extension: ".wasm.js"}
	case "llvm":
		format = compileFormat{link: linkNative, label: "Native executable", extension: ".native"}
	default:
		return compileFormat{}, fmt.Errorf("unknown compile target %q (expected bytecode, ir, js, wasm or llvm)", compileTarget)
	}
	if skipTypeCheck {
		return compileFormat{}, fmt.Errorf("--skip-type-check requires --target bytecode")
	}
	if disassemble {
		return compileFormat{}, fmt.Errorf("--disassemble requires --target bytecode")
	}
	return format, nil
}

func compileScript(cmd *cobra.Command, args []string) error {
	ctx := context.Background()
	if cmd != nil {
		cmd.SilenceUsage = true
		if cmd.Context() != nil {
			ctx = cmd.Context()
		}
	}
	format, err := selectCompileFormat()
	if err != nil {
		return err
	}

	filename := args[0]
	input, err := encoding.DecodeFile(filename)
	if err != nil {
		return fmt.Errorf("failed to load script %s: %w", filename, err)
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "Compiling %s...\n", filename)
	}
	outFile := outputFile
	if outFile == "" {
		outFile = strings.TrimSuffix(filename, filepath.Ext(filename)) + format.extension
	}
	size, err := format.compile(ctx, input, filename, outFile)
	if err != nil {
		return err
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "%s written to %s (%d bytes)\n", format.label, outFile, size)
	} else {
		fmt.Printf("Compiled %s -> %s\n", filename, outFile)
	}
	return nil
}

func checkCompileOutput(filename, outFile string, native bool) error {
	// Either the inferred name or -o can refer to the input through a link.
	out, err := os.Stat(outFile)
	if err == nil {
		source, err := os.Stat(filename)
		if err != nil {
			return err
		}
		if os.SameFile(source, out) {
			return fmt.Errorf("refusing to overwrite source file %s", filename)
		}
		if native && !out.Mode().IsRegular() {
			return fmt.Errorf("%s is not a regular file", outFile)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	return nil
}

func (format compileFormat) compile(ctx context.Context, input, filename, outFile string) (int64, error) {
	opts := frontend.Options{
		Filename:        filename,
		IncludeDir:      filepath.Dir(filename),
		UnitSearchPaths: resolveUnitSearchPaths(filename),
		SkipTypeCheck:   skipTypeCheck,
	}
	parsed := frontend.ParseWithOptions(input, opts)
	if parsed.HasSemanticBlockingDiagnosticsInPhase(frontend.PhaseParsing) {
		return 0, reportCompileFailure(parsed, input, filename)
	}

	result := frontend.AnalyzeParsed(parsed, input, opts)
	// A fatal directive may leave a valid prefix and still allow analysis.
	// Reject it even when type checking was skipped.
	if result.HasFatalDiagnostics() || (result.SemanticAttempted && !result.SemanticSuccessful) {
		return 0, reportCompileFailure(result, input, filename)
	}
	if format.link != nil {
		module, err := lowerCompileIR(result, filename)
		if err != nil {
			return 0, err
		}
		if err := checkCompileOutput(filename, outFile, true); err != nil {
			return 0, fmt.Errorf("failed to write output file %s: %w", outFile, err)
		}
		size, err := format.link(ctx, module, outFile)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", filename, err)
		}
		return size, nil
	}
	data, err := format.emit(result, opts)
	if err != nil {
		return 0, err
	}
	if err = checkCompileOutput(filename, outFile, false); err == nil {
		err = os.WriteFile(outFile, data, 0644)
	}
	if err != nil {
		return 0, fmt.Errorf("failed to write output file %s: %w", outFile, err)
	}
	return int64(len(data)), nil
}

func lowerCompileIR(result *frontend.Result, filename string) (*ir.Module, error) {
	module, err := lower.Lower(result)
	if err != nil {
		var gap *lower.UnsupportedError
		if errors.As(err, &gap) && gap.File != "" {
			return nil, err
		}
		return nil, fmt.Errorf("%s:%w", filename, err)
	}
	return module, nil
}

func fromIR(emit func(*ir.Module) ([]byte, error)) func(*frontend.Result, frontend.Options) ([]byte, error) {
	return func(result *frontend.Result, opts frontend.Options) ([]byte, error) {
		module, err := lowerCompileIR(result, opts.Filename)
		if err != nil {
			return nil, err
		}
		data, err := emit(module)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", opts.Filename, err)
		}
		return data, nil
	}
}

func dumpIR(module *ir.Module) ([]byte, error) {
	return []byte(ir.Dump(module)), nil
}

func emitBytecode(result *frontend.Result, opts frontend.Options) ([]byte, error) {
	program, _, err := buildBytecodeProgram(result, opts)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare bytecode program: %w", err)
	}

	compiler := bytecode.NewCompiler(opts.Filename)
	compiler.SetSemanticInfo(result.SemanticInfo)
	chunk, err := compiler.Compile(program)
	if err != nil {
		return nil, fmt.Errorf("bytecode compilation failed: %w", err)
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "Bytecode compilation successful\n")
		fmt.Fprintf(os.Stderr, "  Instructions: %d\n", len(chunk.Code))
		fmt.Fprintf(os.Stderr, "  Constants: %d\n", len(chunk.Constants))
		fmt.Fprintf(os.Stderr, "  Locals: %d\n", chunk.LocalCount)
	}

	if disassemble {
		fmt.Fprintf(os.Stderr, "\n== Disassembled Bytecode (%s) ==\n", chunk.Name)
		bytecode.NewDisassembler(chunk, os.Stderr).Disassemble()
		fmt.Fprintln(os.Stderr)
	}

	data, err := bytecode.NewSerializer().SerializeChunk(chunk)
	if err != nil {
		return nil, fmt.Errorf("failed to serialize bytecode: %w", err)
	}
	return data, nil
}
