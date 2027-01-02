package printer

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/generics"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// FormatSource formats a full source file and checks the raw token sequence
// and syntax of the result. No includes are loaded and no script is executed.
// Use this instead of Print when optional punctuation or comments matter.
func FormatSource(source string, opts Options) (string, error) {
	return formatSourceChecked(source, opts, true)
}

// PreviewSource implements the CLI preview. Upstream previews always pass
// the same checks as writes. For other styles a plain AST preview without
// comments or directives may change tokens. Use FormatSource before writing.
func PreviewSource(source string, opts Options) (string, error) {
	return formatSourceChecked(source, opts, false)
}

// formatSourceChecked validates all writes and any preview that restores source
// text omitted from the AST. Plain previews retain the existing printer behavior.
func formatSourceChecked(source string, opts Options, write bool) (string, error) {
	if opts.IndentWidth < 0 || opts.IndentWidth > 16 {
		return "", errors.New("indent width must be between 1 and 16")
	}
	raw, err := rawFormatTokens(source)
	if err != nil {
		return "", err
	}
	program, err := parseFormatSource(source, opts.JSONQueries)
	if err != nil {
		return "", err
	}
	upstream := opts.Format == FormatDWScript && opts.Style == StyleUpstream
	hasTrivia := opts.Format == FormatDWScript && slices.ContainsFunc(raw, func(tok lexer.Token) bool {
		return tok.Type == lexer.COMMENT
	})
	formatted, err := layoutSource(source, program, raw, opts, hasTrivia)
	if err != nil {
		return "", err
	}
	if write || hasTrivia || upstream {
		if _, err := checkFormatTokens(raw, formatted); err != nil {
			return "", err
		}
		if _, err := parseFormatSource(formatted, opts.JSONQueries); err != nil {
			return "", fmt.Errorf("invalid formatter output: %w", err)
		}
	}
	return formatted, nil
}

func layoutSource(source string, program *ast.Program, raw []lexer.Token, opts Options, hasTrivia bool) (string, error) {
	if opts.Format != FormatDWScript {
		return New(opts).Print(program), nil
	}
	if opts.Style == StyleUpstream {
		active := raw
		if hasTrivia {
			active = activeFormatTokens(source)
		}
		return formatUpstream(source, program, raw, active, opts.withDefaults())
	}
	return restoreSourceText(source, New(opts).Print(program), raw, hasTrivia)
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
func parseFormatSource(source string, queries bool) (*ast.Program, error) {
	p := parser.NewParserBuilder(lexer.New(source)).WithJSONQueries(queries).Build()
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
	if len(lexErrs) > 0 || len(p.Errors()) > 0 && !resolvedPropertyGroups(source, p.Errors(), queries) {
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

// Empty [] is a provisional parser error. Only a declared indexed property
// can consume it. Keep the tree being printed untouched by specialization
// and semantic analysis, and never resolve includes or units while formatting.
func resolvedPropertyGroups(source string, stops []*parser.ParserError, queries bool) (ok bool) {
	for _, stop := range stops {
		if stop.DeferredIndex == nil || !stop.DeferredIndex.Empty {
			return false
		}
	}
	// As in the compiler, a failed analysis cannot establish a valid group.
	// Keep the original parse diagnostics if the probe fails.
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	l := lexer.New(source)
	p := parser.NewParserBuilder(l).WithJSONQueries(queries).Build()
	program := p.ParseProgram()
	if program == nil || len(p.Errors()) != len(stops) {
		return false
	}
	indices := make([]*ast.IndexExpression, len(stops))
	for i, stop := range p.Errors() {
		indices[i] = stop.DeferredIndex
	}
	if err := generics.Monomorphize(program); err != nil {
		return false
	}
	a := semantic.NewAnalyzer()
	a.SetJSONQueries(queries)
	a.SetSource(source, "")
	a.SetParseHadErrors(true)
	a.SetCompileStopped(true)
	a.SetDeferredIndexStops(indices)
	info := a.GetSemanticInfo()
	info.SetConditionalDefines(l.ConditionalDefines())
	if err := a.Analyze(program); err != nil && len(a.Errors()) == 0 {
		return false
	}
	for _, idx := range indices {
		if !info.IsResolvedIndexedProperty(idx) {
			return false
		}
	}
	return true
}
