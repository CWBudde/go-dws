package cmd

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/printer"
	"github.com/spf13/cobra"
)

var (
	// Format command flags
	fmtWrite     bool   // -w: write result to (source) file instead of stdout
	fmtList      bool   // -l: list files whose formatting differs from gofmt's
	fmtDiff      bool   // -d: display diffs instead of rewriting files
	fmtStyle     string // --style: formatting style (detailed, compact, multiline)
	fmtSimplify  bool   // -s: simplify code (future enhancement)
	fmtRecursive bool   // -r: process directories recursively

	// fmtDiffFound records whether -d found at least one file that differs,
	// so that the command can exit non-zero like gofmt-driven CI checks expect.
	fmtDiffFound bool
)

var fmtCmd = &cobra.Command{
	Use:   "fmt [files or directories...]",
	Short: "Format DWScript source files",
	Long: `Format DWScript source files using the AST-driven formatter.

The formatter reads DWScript source code, parses it into an AST,
and then pretty-prints it back to source code with consistent formatting.

Comments, directives and inactive branches stay between their original tokens.
Includes are kept as written and their files are not loaded. Expression macros
and comments that cannot be safely placed cause an error.

Plain previews can contain unsupported rewrites. Inspect the diff with -d
first. Write mode (-w) refuses results that fail to parse or change the
program's tokens. Rejected files stay unchanged.

Usage:
  dwscript fmt file.dws              # Format to stdout
  dwscript fmt -w file.dws           # Overwrite file with formatted version
  dwscript fmt -l *.dws              # List files that need formatting
  dwscript fmt -d file.dws           # Show diff of changes
  dwscript fmt -r src/               # Format all .dws files in directory

By default, fmt formats the files named on the command line and writes
the result to standard output. If no path is provided, it reads from
standard input. With stdin, -l prints <stdin> only when formatting differs
and exits zero on success. With -d, differences produce a unified diff and
exit status 1. Unchanged input produces no output in either mode.
Recursive formatting continues after errors and exits nonzero if any file failed.

Flags:
  -w         write result to (source) file instead of stdout
  -l         list files whose formatting differs
  -d         display diffs instead of rewriting files (exits non-zero if any
             file differs, so CI checks can rely on the exit status)
  -r         process directories recursively
  --style    formatting style: detailed (default), compact, or multiline
  --indent   number of spaces per indentation level (1 to 16, default: 2)
  --tabs     use tabs instead of spaces for indentation

Examples:
  # Format a single file to stdout
  dwscript fmt hello.dws

  # Format and overwrite files
  dwscript fmt -w file1.dws file2.dws

  # Format from stdin
  cat script.dws | dwscript fmt

  # List all files that need formatting
  dwscript fmt -l -r src/

  # Show what would change
  dwscript fmt -d script.dws

  # Use compact style
  dwscript fmt --style compact script.dws

  # Use tabs for indentation
  dwscript fmt --tabs -w script.dws`,
	RunE: runFmt,
}

func init() {
	rootCmd.AddCommand(fmtCmd)

	fmtCmd.Flags().BoolVarP(&fmtWrite, "write", "w", false, "write result to (source) file instead of stdout")
	fmtCmd.Flags().BoolVarP(&fmtList, "list", "l", false, "list files whose formatting differs")
	fmtCmd.Flags().BoolVarP(&fmtDiff, "diff", "d", false, "display diffs instead of rewriting files")
	fmtCmd.Flags().BoolVarP(&fmtRecursive, "recursive", "r", false, "process directories recursively")
	fmtCmd.Flags().StringVar(&fmtStyle, "style", "detailed", "formatting style: detailed, compact, or multiline")
	addIndentFlags(fmtCmd)
	fmtCmd.Flags().BoolVarP(&fmtSimplify, "simplify", "s", false, "simplify code (future enhancement)")
}

func addIndentFlags(cmd *cobra.Command) {
	cmd.Flags().Int("indent", 2, "spaces per indentation level (1 to 16)")
	cmd.Flags().Bool("tabs", false, "use tabs instead of spaces for indentation")
}

func formatOptions(cmd *cobra.Command, style printer.Style) (printer.Options, error) {
	opts := printer.DefaultOptions()
	opts.Style = style
	if style == printer.StyleUpstream {
		opts = printer.UpstreamOptions()
	}
	flags := cmd.Flags()
	if flags.Changed("indent") {
		width, err := flags.GetInt("indent")
		if err != nil || width < 1 || width > 16 {
			return opts, errors.New("--indent must be between 1 and 16")
		}
		opts.IndentWidth, opts.UseSpaces = width, true
	}
	if flags.Changed("tabs") {
		tabs, err := flags.GetBool("tabs")
		if err != nil {
			return opts, err
		}
		opts.UseSpaces = !tabs
	}
	return opts, nil
}

func runFmt(cmd *cobra.Command, args []string) error {
	fmtDiffFound = false

	// Validate flags
	if fmtWrite && fmtList {
		return fmt.Errorf("cannot use -w and -l together")
	}
	if fmtWrite && fmtDiff {
		return fmt.Errorf("cannot use -w and -d together")
	}

	// Parse style option
	var style printer.Style
	switch strings.ToLower(fmtStyle) {
	case "detailed":
		style = printer.StyleDetailed
	case "compact":
		style = printer.StyleCompact
	case "multiline":
		style = printer.StyleMultiline
	default:
		return fmt.Errorf("unknown style: %s (use detailed, compact, or multiline)", fmtStyle)
	}

	opts, err := formatOptions(cmd, style)
	if err != nil {
		return err
	}

	cmd.SilenceUsage = true
	if len(args) == 0 {
		if err := formatStdin(opts); err != nil {
			return err
		}
	}

	hasErrors := false
	for _, path := range args {
		if err := processPath(path, opts); err != nil {
			fmt.Fprintf(os.Stderr, "Error processing %s: %v\n", path, err)
			hasErrors = true
		}
	}

	if hasErrors {
		return fmt.Errorf("formatting failed for one or more files")
	}

	// Exit non-zero when -d reported differences, so CI checks can rely on the
	// exit status. The diff itself is the diagnostic, so nothing more is printed.
	if fmtDiffFound {
		return ErrSilent
	}

	return nil
}

// processPath processes a file or directory
func processPath(path string, opts printer.Options) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}

	if info.IsDir() {
		if fmtRecursive {
			return processDirectory(path, opts)
		}
		return fmt.Errorf("%s is a directory (use -r to process recursively)", path)
	}

	return formatFile(path, opts)
}

// Keep visiting siblings after a read, parse or validation failure.
func processDirectory(dir string, opts printer.Options) error {
	var failures []error
	walkErr := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			failures = append(failures, err)
			return nil
		}
		if info.IsDir() || !strings.HasSuffix(path, ".dws") {
			return nil
		}
		if err := formatFile(path, opts); err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", path, err))
		}
		return nil
	})
	return errors.Join(append(failures, walkErr)...)
}

func formatStdin(opts printer.Options) error {
	src, err := io.ReadAll(os.Stdin)
	if err != nil {
		return fmt.Errorf("error reading stdin: %w", err)
	}
	return previewFormat("<stdin>", string(src), opts)
}

// formatFile formats a single file
func formatFile(filename string, opts printer.Options) error {
	if fmtWrite {
		changed, err := FormatFile(filename, opts)
		if changed && verbose {
			fmt.Printf("Formatted %s\n", filename)
		}
		return err
	}

	// Read the file
	src, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("error reading file: %w", err)
	}

	return previewFormat(filename, string(src), opts)
}

func previewFormat(filename, original string, opts printer.Options) error {
	formatted, err := formatSource(original, opts)
	if err != nil {
		return err
	}

	switch {
	case fmtList:
		if original != formatted {
			_, err = fmt.Println(filename)
		}

	case fmtDiff:
		// Diff mode: show differences as a unified diff
		differs, err := WriteUnifiedDiff(os.Stdout, filename, original, formatted)
		if err != nil {
			return fmt.Errorf("error writing diff: %w", err)
		}
		if differs {
			fmtDiffFound = true
		}

	default:
		_, err = fmt.Print(formatted)
	}

	return err
}

func formatSource(source string, opts printer.Options) (string, error) {
	return formatSourceChecked(source, opts, false)
}

// formatSourceChecked validates all writes and any preview that restores source
// text omitted from the AST. Plain previews retain the existing printer behavior.
func formatSourceChecked(source string, opts printer.Options, write bool) (string, error) {
	raw, err := rawFormatTokens(source)
	if err != nil {
		return "", err
	}
	program, err := parseFormatSource(source)
	if err != nil {
		return "", err
	}
	formatted := printer.New(opts).Print(program)
	hasTrivia := false
	if opts.Format == printer.FormatDWScript {
		hasTrivia = slices.ContainsFunc(raw, func(tok lexer.Token) bool { return tok.Type == lexer.COMMENT })
		formatted, err = restoreSourceText(source, formatted, raw, hasTrivia)
		if err != nil {
			return "", err
		}
	}
	if write || hasTrivia {
		if _, err := checkFormatTokens(raw, formatted); err != nil {
			return "", err
		}
		if _, err := parseFormatSource(formatted); err != nil {
			return "", fmt.Errorf("invalid formatter output: %w", err)
		}
	}
	return formatted, nil
}

// restoreSourceText puts back the source elements that the AST printer omits.
func restoreSourceText(source, formatted string, raw []lexer.Token, hasTrivia bool) (string, error) {
	active := raw
	if hasTrivia {
		active = activeFormatTokens(source)
	}
	// The printer emits required terminators. Preserve a final optional
	// separator from the input as well, including before trailing trivia.
	endsWithSemicolon := len(active) > 0 && active[len(active)-1].Type == lexer.SEMICOLON
	if endsWithSemicolon && formatted != "" && !strings.HasSuffix(formatted, ";") {
		formatted += ";"
	}
	if hasTrivia {
		printed, err := checkFormatTokens(active, formatted)
		if err != nil {
			return "", err
		}
		// Lexer byte offsets exclude the BOM.
		formatted = restoreTrivia(strings.TrimPrefix(source, "\uFEFF"), formatted, active, printed)
	}
	if strings.HasPrefix(source, "\uFEFF") {
		formatted = "\uFEFF" + formatted
	}
	return formatted, nil
}

// Match the parser's active tokens without resolving any include files.
func activeFormatTokens(source string) []lexer.Token {
	l := lexer.New(source)
	var active []lexer.Token
	for tok := l.NextToken(); tok.Type != lexer.EOF; tok = l.NextToken() {
		active = append(active, tok)
	}
	return active
}

// restoreTrivia pairs the active tokens with their verified printed equivalents.
// Keep the original gap whenever it contains more than whitespace, including
// surrounding newlines so line comments cannot swallow the following token.
func restoreTrivia(source, formatted string, active, printed []lexer.Token) string {
	var out strings.Builder
	srcEnd, printEnd := 0, 0
	for i, tok := range active {
		next := printed[i]
		gap := source[srcEnd:tok.Pos.Offset]
		if strings.TrimSpace(gap) == "" {
			gap = formatted[printEnd:next.Pos.Offset]
		}
		out.WriteString(gap)
		srcEnd, printEnd = tok.End().Offset, next.End().Offset
		out.WriteString(formatted[next.Pos.Offset:printEnd])
	}
	if tail := source[srcEnd:]; strings.TrimSpace(tail) != "" {
		out.WriteString(tail)
	} else {
		out.WriteString(formatted[printEnd:])
	}
	return out.String()
}

// parseFormatSource skips comments because the parser does not accept COMMENT tokens.
func parseFormatSource(source string) (*ast.Program, error) {
	p := parser.New(lexer.New(source))
	program := p.ParseProgram()

	// Check for parse errors. Fatal lexer diagnostics (a malformed string constant,
	// {$FATAL}) stop tokenization early, so formatting would silently drop the rest of
	// the source; they count as errors too.
	var lexErrs []lexer.LexerError
	for _, diag := range p.LexerDirectiveDiagnostics() {
		if diag.Severity == lexer.SeverityError {
			lexErrs = append(lexErrs, diag)
		}
	}
	if len(p.Errors()) > 0 || len(lexErrs) > 0 {
		var errMsg strings.Builder
		errMsg.WriteString("Parse errors:\n")
		for _, err := range lexErrs {
			fmt.Fprintf(&errMsg, "  %s at %d:%d\n", err.Message, err.Pos.Line, err.Pos.Column)
		}
		for _, err := range p.Errors() {
			fmt.Fprintf(&errMsg, "  %s\n", err)
		}
		return nil, fmt.Errorf("%s", errMsg.String())
	}

	return program, nil
}

// isFormattedCorrectly checks if a file is already correctly formatted
func isFormattedCorrectly(source string, opts printer.Options) (bool, error) {
	formatted, err := formatSource(source, opts)
	if err != nil {
		return false, err
	}
	return source == formatted, nil
}

// FormatBytes produces a preview. Use FormatFile for checked in-place writes.
func FormatBytes(src []byte, opts printer.Options) ([]byte, error) {
	formatted, err := formatSource(string(src), opts)
	if err != nil {
		return nil, err
	}
	return []byte(formatted), nil
}

// FormatFile formats a file in place and reports whether it changed.
// It refuses to overwrite sources that cannot be safely round-tripped.
func FormatFile(filename string, opts printer.Options) (bool, error) {
	src, err := os.ReadFile(filename)
	if err != nil {
		return false, err
	}

	original := string(src)
	formatted, err := formatSourceChecked(original, opts, true)
	if err != nil {
		return false, fmt.Errorf("refusing to overwrite file (edit manually or try -d where supported): %w", err)
	}
	if original == formatted {
		return false, nil
	}
	if err := replaceFile(filename, []byte(formatted)); err != nil {
		return false, err
	}
	return true, nil
}
