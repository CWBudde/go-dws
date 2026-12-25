package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/bytecode"
	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/spf13/cobra"
)

var (
	outputFile     string
	skipTypeCheck  bool
	disassemble    bool
	compileVerbose bool
)

var compileCmd = &cobra.Command{
	Use:   "compile [file]",
	Short: "Compile a DWScript file to bytecode (experimental)",
	Long: `Compile a DWScript program to bytecode and save it as a .dwc file.

The bytecode compiler and VM are experimental, incomplete, and unmaintained.
They support only a subset of DWScript; no execution speedup is verified.

Examples:
  # Compile a script to bytecode
  dwscript compile script.dws

  # Compile with custom output file
  dwscript compile script.dws -o output.dwc

  # Compile and show disassembled bytecode
  dwscript compile script.dws --disassemble

  # Compile without type checking (faster but less safe)
  dwscript compile script.dws --skip-type-check`,
	Args: cobra.ExactArgs(1),
	RunE: compileScript,
}

func init() {
	rootCmd.AddCommand(compileCmd)

	compileCmd.Flags().StringVarP(&outputFile, "output", "o", "", "output file (default: <input>.dwc)")
	compileCmd.Flags().BoolVar(&skipTypeCheck, "skip-type-check", false, "skip semantic type checking (faster but less safe)")
	compileCmd.Flags().BoolVar(&disassemble, "disassemble", false, "show disassembled bytecode after compilation")
	compileCmd.Flags().BoolVarP(&compileVerbose, "verbose", "v", false, "verbose output")
}

func compileScript(cmd *cobra.Command, args []string) error {
	filename := args[0]
	input, err := encoding.DecodeFile(filename)
	if err != nil {
		return fmt.Errorf("failed to load script %s: %w", filename, err)
	}
	if cmd != nil {
		cmd.SilenceUsage = true
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "Compiling %s...\n", filename)
	}
	chunk, err := compileBytecodeSource(input, filename)
	if err != nil {
		return err
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "Bytecode compilation successful\n")
		fmt.Fprintf(os.Stderr, "  Instructions: %d\n", len(chunk.Code))
		fmt.Fprintf(os.Stderr, "  Constants: %d\n", len(chunk.Constants))
		fmt.Fprintf(os.Stderr, "  Locals: %d\n", chunk.LocalCount)
	}

	// Disassemble if requested
	if disassemble {
		fmt.Fprintf(os.Stderr, "\n== Disassembled Bytecode (%s) ==\n", chunk.Name)
		bytecode.NewDisassembler(chunk, os.Stderr).Disassemble()
		fmt.Fprintln(os.Stderr)
	}

	// Serialize the bytecode
	serializer := bytecode.NewSerializer()
	data, err := serializer.SerializeChunk(chunk)
	if err != nil {
		return fmt.Errorf("failed to serialize bytecode: %w", err)
	}

	// Determine output filename
	outFile := outputFile
	if outFile == "" {
		// Default: replace extension with .dwc
		ext := filepath.Ext(filename)
		if ext != "" {
			outFile = strings.TrimSuffix(filename, ext) + ".dwc"
		} else {
			outFile = filename + ".dwc"
		}
	}

	// Write the bytecode file
	if err := os.WriteFile(outFile, data, 0644); err != nil {
		return fmt.Errorf("failed to write output file %s: %w", outFile, err)
	}

	if compileVerbose {
		fmt.Fprintf(os.Stderr, "Bytecode written to %s (%d bytes)\n", outFile, len(data))
	} else {
		fmt.Printf("Compiled %s -> %s\n", filename, outFile)
	}

	return nil
}

func compileBytecodeSource(input, filename string) (*bytecode.Chunk, error) {
	opts := frontend.Options{
		Filename:        filename,
		IncludeDir:      filepath.Dir(filename),
		UnitSearchPaths: resolveUnitSearchPaths(filename),
	}
	parsed := frontend.ParseWithOptions(input, opts)
	if parsed.HasSemanticBlockingDiagnosticsInPhase(frontend.PhaseParsing) {
		return nil, reportCompileFailure(parsed, input, filename)
	}

	usedUnits := extractUsedUnits(parsed.Program)
	hasUnits := len(usedUnits) > 0
	opts.SkipTypeCheck = skipTypeCheck || hasUnits
	result := frontend.AnalyzeParsed(parsed, input, opts)
	// A fatal directive may leave a valid prefix and still allow analysis.
	// Reject it even when type checking was skipped.
	if result.HasFatalDiagnostics() || (result.SemanticAttempted && !result.SemanticSuccessful) {
		return nil, reportCompileFailure(result, input, filename)
	}

	program := result.Program
	if hasUnits {
		var err error
		program, _, err = buildBytecodeProgram(program, usedUnits, opts.UnitSearchPaths, filename, opts.Defines)
		if err != nil {
			return nil, fmt.Errorf("failed to prepare bytecode program: %w", err)
		}
		if compileVerbose {
			fmt.Fprintln(os.Stderr, "Type checking disabled (program uses units)")
		}
	}

	compiler := bytecode.NewCompiler(filename)
	compiler.SetSemanticInfo(result.SemanticInfo)
	chunk, err := compiler.Compile(program)
	if err != nil {
		return nil, fmt.Errorf("bytecode compilation failed: %w", err)
	}
	return chunk, nil
}
