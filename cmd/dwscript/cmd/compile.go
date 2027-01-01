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

The default bytecode target writes an experimental DWC 2.0 file.
Recompile older .dwc files from their sources. All targets require type
checking and support a subset of DWScript.

The ir target writes a verified SSA graph as readable text (.ir) for
inspection. The js target writes standalone JavaScript (.js) for Node.js.
The wasm target embeds a WebAssembly module and its JavaScript host in
a single script (.wasm.js) for Node.js 22 or later. The llvm target builds
a native executable (.native) on Linux/amd64 using Go and Clang.

Examples:
  # Compile a script to bytecode
  dwscript compile script.dws

  # Compile with custom output file
  dwscript compile --target bytecode script.dws -o output.dwc

  # Inspect the verified SSA graph
  dwscript compile --target ir script.dws

  # Compile a script to JavaScript for Node.js
  dwscript compile --target js script.dws

  # Select independent JavaScript transformations
  dwscript compile --target js --js-optimize --js-inline-magics --js-smart-link --js-obfuscate script.dws

  # Compile to WebAssembly and run the generated host script
  dwscript compile --target wasm script.dws
  node script.wasm.js

  # Compile and run a native executable on Linux/amd64
  dwscript compile --target llvm script.dws
  ./script.native

  # Compile and show disassembled bytecode
  dwscript compile script.dws --disassemble`,
	Args: cobra.ExactArgs(1),
	RunE: compileScript,
}

func init() {
	rootCmd.AddCommand(compileCmd)

	compileCmd.Flags().StringVar(&compileTarget, "target", "bytecode", "output format (bytecode, ir, js, wasm or llvm)")
	compileCmd.Flags().StringVarP(&outputFile, "output", "o", "", "output file (default: replace input extension with .dwc, .ir, .js, .wasm.js or .native)")
	compileCmd.Flags().Bool("js-optimize", false, "fold constants and simplify syntax (js only)")
	compileCmd.Flags().Bool("js-inline-magics", false, "inline supported builtins (js only)")
	compileCmd.Flags().Bool("js-smart-link", false, "omit unreachable declarations (js only)")
	compileCmd.Flags().Bool("js-obfuscate", false, "shorten private identifiers (js only)")
	compileCmd.Flags().BoolVar(&skipTypeCheck, "skip-type-check", false, "obsolete (all compile targets require type checking)")
	compileCmd.Flags().BoolVar(&disassemble, "disassemble", false, "show disassembled bytecode after compilation (bytecode only)")
	compileCmd.Flags().BoolVarP(&compileVerbose, "verbose", "v", false, "verbose output")
}

type compileFormat struct {
	link      func(context.Context, *ir.Module, string) (int64, error)
	emit      func(*ir.Module) ([]byte, error)
	label     string
	extension string
}

// Read flags per invocation. Even an explicit false is a target-specific
// option, so validate it before opening the source or output.
func compileJSOptions(cmd *cobra.Command) (js.Options, error) {
	var opts js.Options
	if cmd == nil {
		return opts, nil
	}
	flags := cmd.Flags()
	for _, opt := range []struct {
		dst  *bool
		name string
	}{
		{&opts.Optimize, "js-optimize"},
		{&opts.InlineMagics, "js-inline-magics"},
		{&opts.SmartLink, "js-smart-link"},
		{&opts.Obfuscate, "js-obfuscate"},
	} {
		if !flags.Changed(opt.name) {
			continue
		}
		if compileTarget != "js" {
			return js.Options{}, fmt.Errorf("--%s requires --target js", opt.name)
		}
		value, err := flags.GetBool(opt.name)
		if err != nil {
			return js.Options{}, err
		}
		*opt.dst = value
	}
	return opts, nil
}

func selectCompileFormat(cmd *cobra.Command) (compileFormat, error) {
	opts, err := compileJSOptions(cmd)
	if err != nil {
		return compileFormat{}, err
	}
	var format compileFormat
	switch compileTarget {
	case "bytecode":
		format = compileFormat{emit: emitBytecode, label: "Bytecode", extension: ".dwc"}
	case "ir":
		format = compileFormat{emit: dumpIR, label: "IR", extension: ".ir"}
	case "js":
		emit := func(m *ir.Module) ([]byte, error) { return js.EmitWithOptions(m, opts) }
		format = compileFormat{emit: emit, label: "JavaScript", extension: ".js"}
	case "wasm":
		format = compileFormat{emit: wasm.Emit, label: "WebAssembly", extension: ".wasm.js"}
	case "llvm":
		format = compileFormat{link: linkNative, label: "Native executable", extension: ".native"}
	default:
		return compileFormat{}, fmt.Errorf("unknown compile target %q (expected bytecode, ir, js, wasm or llvm)", compileTarget)
	}
	if skipTypeCheck {
		return compileFormat{}, fmt.Errorf("all compile targets require type checking, remove --skip-type-check")
	}
	if disassemble && compileTarget != "bytecode" {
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
	format, err := selectCompileFormat(cmd)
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
	}
	parsed := frontend.ParseWithOptions(input, opts)
	if parsed.HasSemanticBlockingDiagnosticsInPhase(frontend.PhaseParsing) {
		return 0, reportCompileFailure(parsed, input, filename)
	}

	result := frontend.AnalyzeParsed(parsed, input, opts)
	// A fatal directive may leave a valid prefix and still allow analysis.
	if result.HasFatalDiagnostics() || (result.SemanticAttempted && !result.SemanticSuccessful) {
		return 0, reportCompileFailure(result, input, filename)
	}
	module, err := lowerCompileIR(result, filename)
	if err != nil {
		return 0, err
	}
	if format.link != nil {
		if err := checkCompileOutput(filename, outFile, true); err != nil {
			return 0, fmt.Errorf("failed to write output file %s: %w", outFile, err)
		}
		size, err := format.link(ctx, module, outFile)
		if err != nil {
			return 0, fmt.Errorf("%s: %w", filename, err)
		}
		return size, nil
	}
	data, err := format.emit(module)
	if err != nil {
		return 0, fmt.Errorf("%s: %w", filename, err)
	}
	if err = checkCompileOutput(filename, outFile, false); err == nil {
		if format.extension == ".dwc" {
			err = writeBytecode(ctx, outFile, data)
		} else {
			err = os.WriteFile(outFile, data, 0644)
		}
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

func dumpIR(module *ir.Module) ([]byte, error) {
	return []byte(ir.Dump(module)), nil
}

func emitBytecode(module *ir.Module) ([]byte, error) {
	program, err := bytecode.Compile(module)
	if err != nil {
		return nil, err
	}
	data, err := program.MarshalBinary()
	if err != nil {
		return nil, err
	}
	if disassemble {
		if err := program.Disassemble(os.Stderr); err != nil {
			return nil, err
		}
	}
	return data, nil
}
