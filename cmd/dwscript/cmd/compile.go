package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend/js"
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
	Short: "Compile a DWScript file to experimental bytecode, SSA IR or JavaScript",
	Long: `Compile a DWScript program without running it.

The default bytecode target writes a .dwc file. The bytecode compiler and
VM are experimental, incomplete and unmaintained. They support only a
subset of DWScript and no execution speedup is verified.

The ir target writes a verified SSA graph as readable text (.ir) for
inspection. The js target writes standalone JavaScript (.js) for Node.js.
Both require type checking and support a subset of DWScript.

Examples:
  # Compile a script to bytecode
  dwscript compile script.dws

  # Compile with custom output file
  dwscript compile --target bytecode script.dws -o output.dwc

  # Inspect the verified SSA graph
  dwscript compile --target ir script.dws

  # Compile a script to JavaScript for Node.js
  dwscript compile --target js script.dws

  # Compile and show disassembled bytecode
  dwscript compile script.dws --disassemble

  # Compile bytecode without type checking
  dwscript compile script.dws --skip-type-check`,
	Args: cobra.ExactArgs(1),
	RunE: compileScript,
}

func init() {
	rootCmd.AddCommand(compileCmd)

	compileCmd.Flags().StringVar(&compileTarget, "target", "bytecode", "output format (bytecode, ir or js)")
	compileCmd.Flags().StringVarP(&outputFile, "output", "o", "", "output file (default: replace input extension with .dwc, .ir or .js)")
	compileCmd.Flags().BoolVar(&skipTypeCheck, "skip-type-check", false, "skip semantic type checking (bytecode only)")
	compileCmd.Flags().BoolVar(&disassemble, "disassemble", false, "show disassembled bytecode after compilation (bytecode only)")
	compileCmd.Flags().BoolVarP(&compileVerbose, "verbose", "v", false, "verbose output")
}

type compileFormat struct {
	emit      func(*frontend.Result, frontend.Options) ([]byte, error)
	label     string
	extension string
}

func selectCompileFormat() (compileFormat, error) {
	switch compileTarget {
	case "bytecode":
		return compileFormat{emit: emitBytecode, label: "Bytecode", extension: ".dwc"}, nil
	case "ir", "js":
		if skipTypeCheck {
			return compileFormat{}, fmt.Errorf("--skip-type-check requires --target bytecode")
		}
		if disassemble {
			return compileFormat{}, fmt.Errorf("--disassemble requires --target bytecode")
		}
		if compileTarget == "js" {
			return compileFormat{emit: emitJS, label: "JavaScript", extension: ".js"}, nil
		}
		return compileFormat{emit: emitIR, label: "IR", extension: ".ir"}, nil
	default:
		return compileFormat{}, fmt.Errorf("unknown compile target %q (expected bytecode, ir or js)", compileTarget)
	}
}

func compileScript(cmd *cobra.Command, args []string) error {
	if cmd != nil {
		cmd.SilenceUsage = true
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
	data, err := format.compile(input, filename)
	if err != nil {
		return err
	}

	outFile := outputFile
	if outFile == "" {
		outFile = strings.TrimSuffix(filename, filepath.Ext(filename)) + format.extension
	}
	if err := writeCompileOutput(filename, outFile, data); err != nil {
		return fmt.Errorf("failed to write output file %s: %w", outFile, err)
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "%s written to %s (%d bytes)\n", format.label, outFile, len(data))
	} else {
		fmt.Printf("Compiled %s -> %s\n", filename, outFile)
	}
	return nil
}

func writeCompileOutput(filename, outFile string, data []byte) error {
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
	} else if !os.IsNotExist(err) {
		return err
	}
	return os.WriteFile(outFile, data, 0644)
}

func (format compileFormat) compile(input, filename string) ([]byte, error) {
	opts := frontend.Options{
		Filename:        filename,
		IncludeDir:      filepath.Dir(filename),
		UnitSearchPaths: resolveUnitSearchPaths(filename),
		SkipTypeCheck:   skipTypeCheck,
	}
	parsed := frontend.ParseWithOptions(input, opts)
	if parsed.HasSemanticBlockingDiagnosticsInPhase(frontend.PhaseParsing) {
		return nil, reportCompileFailure(parsed, input, filename)
	}

	result := frontend.AnalyzeParsed(parsed, input, opts)
	// A fatal directive may leave a valid prefix and still allow analysis.
	// Reject it even when type checking was skipped.
	if result.HasFatalDiagnostics() || (result.SemanticAttempted && !result.SemanticSuccessful) {
		return nil, reportCompileFailure(result, input, filename)
	}
	return format.emit(result, opts)
}

func emitJS(result *frontend.Result, opts frontend.Options) ([]byte, error) {
	module, err := lower.Lower(result)
	if err != nil {
		return nil, fmt.Errorf("%s:%w", opts.Filename, err)
	}
	data, err := js.Emit(module)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", opts.Filename, err)
	}
	return data, nil
}

func emitIR(result *frontend.Result, opts frontend.Options) ([]byte, error) {
	module, err := lower.Lower(result)
	if err != nil {
		return nil, fmt.Errorf("%s:%w", opts.Filename, err)
	}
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
