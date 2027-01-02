// Package frontend is the shared compile pipeline (lexer, parser, generics,
// semantic analysis) and the single source of DWScript-formatted diagnostics.
// pkg/dwscript, cmd/dwscript and the fixture harness all compile through it.
package frontend

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"sort"
	"strconv"
	"strings"

	dwserrors "github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/generics"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Phase identifies the compilation phase that produced a diagnostic.
type Phase string

const (
	PhaseParsing  Phase = "parsing"
	PhaseSemantic Phase = "semantic"
)

// Severity is the normalized severity level for front-end diagnostics.
type Severity int

const (
	SeverityError Severity = iota
	SeverityWarning
	SeverityInfo
	SeverityHint
)

// Diagnostic is a normalized compile-front-end diagnostic emitted by parsing or semantic analysis.
type Diagnostic struct {
	Message  string
	Rendered string
	Code     string
	Phase    Phase
	Line     int
	Column   int
	Length   int
	Severity Severity
	Fatal    bool
	// sourceFile identifies diagnostics collected from one source. Its pointer
	// is compile-local identity; empty or equal display names do not merge files.
	sourceFile *string
	// BlocksSemantic marks parser diagnostics that should stop semantic analysis
	// because the recovered AST/result is not trustworthy enough to continue.
	BlocksSemantic bool
	// Stop marks a compiler stop (DWScript's AddCompilerStop): upstream abandons
	// the compilation there, so later compilation diagnostics are omitted.
	Stop bool
	// sourceHints preserves a lexer directive setting until compile options are applied.
	sourceHints token.HintLevel
	// lexerDirective marks a diagnostic raised by a compiler directive. The
	// go-dws lexer runs ahead of the parser, so these arrive before every
	// semantic diagnostic; sortDiagnostics needs the origin to restore the order
	// upstream's lazily pulled tokenizer would have produced.
	lexerDirective bool
	// atEOF distinguishes the balance check after a root block from
	// errors encountered while reading a directive at the same position.
	atEOF bool
	// afterChildren retains semantic emission order for enclosing expressions.
	afterChildren bool
	// provisional marks a parser stop that semantic analysis decides and
	// reports itself (parser.ParserError.Provisional).
	provisional bool
	// boundaryFollowup marks a parser check at a deferred boundary or a
	// directive restored when checked compilation can pass that boundary.
	boundaryFollowup bool
	// deferredIndex marks a parser stop that stands unless analysis resolves
	// the bracket group as declared property arguments.
	deferredIndex *ast.IndexExpression
	// cursorLine and cursorColumn locate the scanner position a diagnostic was raised
	// at, when it is past the displayed position (semantic.SemanticError.Cursor).
	cursorLine, cursorColumn int
}

// SourceFile returns the diagnostic's source path when known.
func (d Diagnostic) SourceFile() string {
	if d.sourceFile == nil {
		return ""
	}
	return *d.sourceFile
}

// At returns the final diagnostic at its original source location after a
// source transformation. Change only the trailing wire location, never text
// supplied by a script in the diagnostic itself.
func (d Diagnostic) At(filename string, pos token.Position) Diagnostic {
	if !pos.IsValid() {
		return d
	}
	old := fmt.Sprintf("[line: %d, column: %d", d.Line, d.Column)
	wire := d.Render()
	if i := strings.LastIndex(wire, old); i >= 0 {
		tail := wire[i+len(old):]
		if tail == "]" || strings.HasPrefix(tail, ", file: ") && strings.HasSuffix(tail, "]") {
			if d.SourceFile() != "" && d.SourceFile() != filename {
				tail = ", file: " + filepath.Base(filename) + "]"
			}
			d.Rendered = fmt.Sprintf("%s[line: %d, column: %d%s", wire[:i], pos.Line, pos.Column, tail)
		}
	}
	d.Line, d.Column, d.sourceFile = pos.Line, pos.Column, &filename
	return d
}

// Render returns the centralized rendered form of the diagnostic.
func (d Diagnostic) Render() string {
	if d.Rendered != "" {
		return d.Rendered
	}
	if d.Phase == PhaseParsing && d.Line > 0 && d.Column > 0 {
		return dwserrors.FormatDWScriptError(d.Message, d.Line, d.Column)
	}
	if d.Line > 0 && d.Column > 0 {
		return fmt.Sprintf("%s at %d:%d", d.Message, d.Line, d.Column)
	}
	return d.Message
}

// String returns the rendered form of the diagnostic.
func (d Diagnostic) String() string {
	return d.Render()
}

// Result is the shared front-end compile result for parser and semantic diagnostics.
type Result struct {
	// SourceContexts indexes syntax by lexical owner when requested.
	SourceContexts map[ast.Node]ast.Node
	// UnitRegistry retains the specialized unit ASTs for execution.
	UnitRegistry              *units.UnitRegistry
	unitOrder                 []*units.Unit
	Program                   *ast.Program
	Analyzer                  *semantic.Analyzer
	SemanticInfo              *ast.SemanticInfo
	Diagnostics               []Diagnostic
	SemanticAttempted         bool
	SemanticSuccessful        bool
	conditionalDefines        []string
	deferredLexerDiagnostics  []Diagnostic
	deferredParserDiagnostics []Diagnostic
	unitAnalyzers             map[*units.Unit]*semantic.Analyzer
	unitRecovery              map[*units.Unit][]Diagnostic
}

// HasFatalDiagnostics reports whether compilation produced fatal front-end diagnostics.
func (r *Result) HasFatalDiagnostics() bool {
	for _, diag := range r.Diagnostics {
		if diag.Fatal {
			return true
		}
	}
	return false
}

// HasFatalDiagnosticsInPhase reports whether compilation produced fatal diagnostics in a specific phase.
func (r *Result) HasFatalDiagnosticsInPhase(phase Phase) bool {
	for _, diag := range r.Diagnostics {
		if diag.Phase == phase && diag.Fatal {
			return true
		}
	}
	return false
}

// HasSemanticBlockingDiagnostics reports whether compilation produced diagnostics
// that should prevent entering semantic analysis.
func (r *Result) HasSemanticBlockingDiagnostics() bool {
	for _, diag := range r.Diagnostics {
		if diag.BlocksSemantic {
			return true
		}
	}
	return false
}

// HasSemanticBlockingDiagnosticsInPhase reports whether a phase produced diagnostics
// that should prevent entering semantic analysis.
func (r *Result) HasSemanticBlockingDiagnosticsInPhase(phase Phase) bool {
	for _, diag := range r.Diagnostics {
		if diag.Phase == phase && diag.BlocksSemantic {
			return true
		}
	}
	return false
}

// HasParserStop reports whether the parser reported a compiler stop. Upstream
// abandons the whole compilation there, so nothing the analyzer would report
// afterwards — including the end-of-program checks — is reported.
func (r *Result) HasParserStop() bool {
	for _, diag := range r.Diagnostics {
		if diag.Phase == PhaseParsing && diag.Stop && !diag.provisional && diag.deferredIndex == nil {
			return true
		}
	}
	return false
}

// HasDiagnosticsInPhase reports whether any diagnostics were produced in a phase.
func (r *Result) HasDiagnosticsInPhase(phase Phase) bool {
	for _, diag := range r.Diagnostics {
		if diag.Phase == phase {
			return true
		}
	}
	return false
}

// DiagnosticStrings returns the rendered diagnostics in emission order.
func (r *Result) DiagnosticStrings() []string {
	out := make([]string, 0, len(r.Diagnostics))
	for _, diag := range r.Diagnostics {
		out = append(out, diag.Render())
	}
	return out
}

// HintStrings returns the rendered non-error diagnostics (hints and warnings) in
// emission order. This is the message list DWScript's test harness prints inside
// the "Errors >>>>" envelope for a program that compiled.
func (r *Result) HintStrings() []string {
	var out []string
	for _, diag := range r.Diagnostics {
		if diag.Severity != SeverityError {
			out = append(out, diag.Render())
		}
	}
	return out
}

// Options configures the shared compile pipeline.
type Options struct {
	// HostUnits supplies in-memory units and implicit imports.
	HostUnits units.HostSources
	// SourceRoots confines filesystem-backed sources and metadata. Nil
	// preserves the ordinary host search and include defaults.
	SourceRoots *sourcefs.Roots
	// MacroClock supplies active time macros in the main source and units.
	MacroClock lexer.MacroClock
	// HostFunctions holds registered Go signatures keyed by normalized name.
	HostFunctions map[string]*types.FunctionType
	// HostCalls optionally collects checked lookups by callee node from
	// all units and the main program. A nil signature denotes a lookup miss.
	HostCalls map[*ast.Identifier]*types.FunctionType
	// IncludeResolver overrides IncludeDir and unit-relative lookup for
	// hosts that supply a single include callback for every source.
	IncludeResolver lexer.IncludeResolver
	// UnitReader optionally decodes and transforms resolved unit files.
	UnitReader func(string) ([]byte, error)
	// Filename is recorded in diagnostics and passed to the analyzer; it may be "" or "<eval>".
	Filename string
	// MainFileName overrides Filename for %MAINFILE% without changing
	// diagnostics, unit lookup or include resolution.
	MainFileName string
	// IncludeDir roots {$INCLUDE} resolution when IncludeResolver is nil.
	// An empty directory disables includes in the main source so that a
	// display name such as "<eval>" never enables CWD-relative includes.
	IncludeDir string
	// Defines are conditional symbols available before {$IFDEF} processing.
	Defines []string
	// UnitSearchPaths configures uses resolution. Empty uses the source directory,
	// or the current directory when Filename is a display name.
	UnitSearchPaths []string
	// UnitExtensions lists file suffixes to try in order. Empty tries .dws then .pas.
	UnitExtensions []string
	// HintsLevel is applied to the analyzer (semantic.HintsLevelDisabled turns hints off).
	HintsLevel semantic.HintsLevel
	// DWScriptCompatibility applies upstream restrictions on closures,
	// statement lambdas, lazy callbacks and combined property assignments.
	DWScriptCompatibility bool
	// JSONQueries enables contextual from expressions over JSONVariant data.
	JSONQueries bool
	// AllowClosures enables coAllowClosures without relaxing the other
	// DWScript compatibility checks.
	AllowClosures bool
	// CollectSourceContexts indexes declarations and uses in the driver
	// and each imported unit, as requested by coContextMap.
	CollectSourceContexts bool
	// VariablesAsVarOnly restricts var parameters to named variable slots
	// when emulating compilers that cannot forward fields and elements.
	VariablesAsVarOnly bool
	// FilterScript enables checked JavaScript syntax for pas2js regions
	// and trusted UJSCodeGenTests inputs, including their imported units.
	FilterScript bool
	// AnonymousMain compiles the main source without a logical unit filename,
	// as in DWScript's CompilationFailure harness. Filename still identifies
	// the physical source for imports and diagnostics.
	AnonymousMain bool
	// DisableSymbolDictionaryDiagnostics disables unused-symbol and unwritten
	// reference-parameter hints, matching upstream without coSymbolDictionary.
	// False preserves the historical diagnostics of this frontend.
	DisableSymbolDictionaryDiagnostics bool
	// SkipTypeCheck stops after parsing and generic monomorphization; Result.Analyzer
	// stays nil. The zero value (false) runs the full pipeline.
	SkipTypeCheck bool
}

// Parse parses source and collects parser diagnostics without running semantic analysis.
func Parse(source string) *Result {
	return ParseWithFilename(source, "")
}

// OptionsForFile sets the main source identity and its default include root.
// Empty and display names keep the main file's include resolver disabled.
func OptionsForFile(filename string) Options {
	return Options{Filename: filename, IncludeDir: includeDirFor(filename)}
}

// ParseWithFilename parses source like Parse, additionally configuring the lexer to
// resolve {$INCLUDE} directives relative to the directory of filename. An empty
// filename disables include resolution.
func ParseWithFilename(source, filename string) *Result {
	return ParseWithOptions(source, OptionsForFile(filename))
}

// ParseWithOptions parses source without semantic analysis.
func ParseWithOptions(source string, opts Options) *Result {
	resolver := opts.IncludeResolver
	if resolver == nil && (opts.IncludeDir != "" || opts.SourceRoots != nil) {
		resolver = lexer.SourceIncludeResolver(opts.IncludeDir, opts.SourceRoots)
	}
	mainFile := opts.MainFileName
	if opts.AnonymousMain {
		mainFile = ""
	} else if mainFile == "" {
		mainFile = opts.Filename
	}
	l := lexer.New(source, lexer.WithIncludeResolver(resolver), lexer.WithDefines(opts.Defines...),
		lexer.WithMainFileName(mainFile), lexer.WithFilterScript(opts.FilterScript), lexer.WithMacroClock(opts.MacroClock))
	p := parser.NewParserBuilder(l).WithStrictMode(opts.DWScriptCompatibility).
		WithFilterScript(opts.FilterScript).WithJSONQueries(opts.JSONQueries).Build()
	program := p.ParseProgram()

	// Include-resolution failures (e.g. an unresolvable {$INCLUDE}) are otherwise
	// invisible to the parser-error path, which would let a script with a missing
	// include compile and run with its include content silently dropped. Compiler
	// directives that emit messages ({$HINT}, {$WARNING}, {$ERROR}, {$FATAL}) and
	// malformed conditional directives are surfaced through the same path. Other
	// lexer errors remain advisory and are not surfaced here.
	diags := lexerDiagnostics(p.LexerIncludeErrors(), true)
	reached, deferred := splitLexerDiagnostics(p.LexerDirectiveDiagnostics(), p.Errors())
	diags = append(diags, lexerDiagnostics(reached, false)...)
	diags = append(diags, parserDiagnostics(p.Errors())...)
	diags = append(diags, parserWarnings(p.Warnings())...)
	setDiagnosticSource(diags, opts.Filename)
	deferredLexer := lexerDiagnostics(deferred, false)
	for i := range deferredLexer {
		deferredLexer[i].boundaryFollowup = true
	}
	diags, later := splitAtProvisionalStop(filterDiagnostics(diags))

	return &Result{
		Program:                   program,
		conditionalDefines:        l.ConditionalDefines(),
		Diagnostics:               diags,
		deferredParserDiagnostics: later,
		deferredLexerDiagnostics:  deferredLexer,
	}
}

// The parser continues past an ambiguous property boundary for checked
// compilation. Parse-only callers see its immediate punctuation checks, but
// no second stop or diagnostics from later statements.
func splitAtProvisionalStop(diags []Diagnostic) (reached, deferred []Diagnostic) {
	for i, d := range diags {
		if !d.provisional {
			continue
		}
		i++
		for i < len(diags) && !diags[i].Stop && diags[i].position() == d.position() {
			i++
		}
		return diags[:i:i], diags[i:]
	}
	return diags, nil
}

// AnalyzeParsed runs the post-parse half of the pipeline on a ParseWithOptions result:
// generic monomorphization and, unless opts.SkipTypeCheck is set, semantic analysis.
// It returns the same *Result, updated in place.
func AnalyzeParsed(result *Result, source string, opts Options) *Result {
	result.Diagnostics = filterSourceHints(result.Diagnostics, opts.HintsLevel)
	if opts.SkipTypeCheck {
		if result.Program != nil && !result.HasSemanticBlockingDiagnosticsInPhase(PhaseParsing) {
			if safeMonomorphize(result, opts) {
				resolveUncheckedEmptyGroups(result, source, opts)
			}
		}
		return result
	}
	result.Diagnostics = append(result.Diagnostics, result.deferredParserDiagnostics...)
	result.deferredParserDiagnostics = nil
	result.Diagnostics = append(result.Diagnostics, filterSourceHints(result.deferredLexerDiagnostics, opts.HintsLevel)...)
	result.deferredLexerDiagnostics = nil
	return compileParsedResult(result, source, opts)
}

// CompileWithOptions is ParseWithOptions followed by AnalyzeParsed.
func CompileWithOptions(source string, opts Options) *Result {
	return AnalyzeParsed(ParseWithOptions(source, opts), source, opts)
}

// Compile parses source and, if parsing succeeds, runs semantic analysis.
// This is the shared compile-front-end boundary for diagnostics collection.
// {$INCLUDE} directives resolve relative to the directory of filename; an empty
// filename disables include resolution.
func Compile(source, filename string, hintsLevel semantic.HintsLevel) *Result {
	opts := OptionsForFile(filename)
	opts.HintsLevel = hintsLevel
	return CompileWithOptions(source, opts)
}

// includeDirFor derives the {$INCLUDE} root from a source filename. It is empty for ""
// and for display names such as "<eval>" or "<stdin>", which are not paths and must not
// enable CWD-relative include resolution.
func includeDirFor(filename string) string {
	if filename == "" || strings.HasPrefix(filename, "<") {
		return ""
	}
	return filepath.Dir(filename)
}

func newSourceAnalyzer(result *Result, source string, opts Options) *semantic.Analyzer {
	analyzer := semantic.NewAnalyzer()
	analyzer.SetHostFunctions(opts.HostFunctions, opts.HostCalls)
	analyzer.SetDWScriptCompatibility(opts.DWScriptCompatibility)
	analyzer.SetAllowClosures(opts.AllowClosures)
	analyzer.GetSemanticInfo().SetConditionalDefines(result.conditionalDefines)
	analyzer.SetHintsLevel(opts.HintsLevel)
	analyzer.SetSymbolDictionaryDiagnostics(!opts.DisableSymbolDictionaryDiagnostics)
	analyzer.SetVariablesAsVarOnly(opts.VariablesAsVarOnly)
	analyzer.SetFilterScript(opts.FilterScript)
	analyzer.SetJSONQueries(opts.JSONQueries)
	location := opts.Filename
	if opts.AnonymousMain {
		location = ""
	}
	analyzer.SetSource(source, location)
	analyzer.SetParseHadErrors(result.HasDiagnosticsInPhase(PhaseParsing))
	analyzer.SetCompileStopped(result.HasParserStop())
	analyzer.SetDeferredIndexStops(result.deferredIndexStops())
	return analyzer
}

// [] is provisional syntax: only a declared property can consume the empty
// argument list. Resolve that ambiguity without publishing type information,
// rejecting unrelated type errors or changing parser-only diagnostics.
func resolveUncheckedEmptyGroups(result *Result, source string, opts Options) {
	for _, index := range result.deferredIndexStops() {
		if !index.Empty {
			continue
		}
		probe := *result
		probe.Diagnostics = slices.Clone(result.Diagnostics)
		opts.HostCalls = nil
		analyzer := newSourceAnalyzer(&probe, source, opts)
		if err := safeAnalyzeWithUnits(analyzer, &probe, opts); err != nil && len(analyzer.Errors()) == 0 {
			// A failed probe without script diagnostics cannot establish ownership.
			return
		}
		info := analyzer.GetSemanticInfo()
		kept := result.Diagnostics[:0]
		for _, diag := range result.Diagnostics {
			if idx := diag.deferredIndex; idx != nil && idx.Empty && info.IsResolvedIndexedProperty(idx) {
				continue
			}
			kept = append(kept, diag)
		}
		if len(kept) != len(result.Diagnostics) {
			kept = append(kept, filterSourceHints(result.deferredLexerDiagnostics, opts.HintsLevel)...)
			result.deferredLexerDiagnostics = nil
			sortDiagnostics(kept)
			result.Diagnostics = dropDiagnosticsAfterStop(kept)
		}
		return
	}
}

func compileParsedResult(result *Result, source string, opts Options) *Result {
	if result.Program == nil || result.HasSemanticBlockingDiagnosticsInPhase(PhaseParsing) {
		return result
	}

	// Monomorphize generic types into concrete specializations before semantic
	// analysis, so the analyzer and evaluator only ever see ordinary types.
	if !safeMonomorphize(result, opts) {
		return result
	}

	analyzer := newSourceAnalyzer(result, source, opts)
	result.Analyzer = analyzer
	result.SemanticAttempted = true

	// Diagnostics of imported units are appended to result during unit analysis.
	// They belong to other sources, so the main file's stop position must not be
	// applied to them; keep them apart and merge them back unfiltered.
	mainDiagnostics := append([]Diagnostic(nil), result.Diagnostics...)

	err := safeAnalyzeWithUnits(analyzer, result, opts)
	result.SemanticInfo = analyzer.GetSemanticInfo()
	if opts.CollectSourceContexts && err == nil {
		result.collectSourceContexts()
	}
	unitDiagnostics := result.Diagnostics[len(mainDiagnostics):]
	mainDiagnostics = dropResolvedIndexStops(dropProvisional(mainDiagnostics), result.SemanticInfo)
	mainDiagnostics = dropDiagnosticsAfterStop(append(mainDiagnostics, semanticDiagnostics(analyzer)...))
	setDiagnosticSource(mainDiagnostics, opts.Filename)
	restoreStatementWarningOrder(mainDiagnostics)
	sortDiagnostics(mainDiagnostics)
	restoreDeclarationDiagnosticOrder(mainDiagnostics)
	merged := make([]Diagnostic, 0, len(mainDiagnostics)+len(unitDiagnostics))
	merged = append(merged, mainDiagnostics...)
	merged = append(merged, unitDiagnostics...)
	result.Diagnostics = merged
	sortDiagnostics(result.Diagnostics)
	result.Diagnostics = filterDiagnostics(result.Diagnostics)
	sortDiagnostics(result.Diagnostics)
	result.Diagnostics = result.mergeUnitDiagnostics(result.Diagnostics, opts.HintsLevel)
	result.SemanticSuccessful = err == nil && !result.HasFatalDiagnosticsInPhase(PhaseSemantic) && len(result.unitRecovery) == 0

	return result
}

// dropResolvedIndexStops removes the provisional index stops whose bracket
// group analysis resolved as declared property arguments. An unresolved one
// stays and is the parser stop it was provisionally recorded as.
func dropResolvedIndexStops(diags []Diagnostic, info *ast.SemanticInfo) []Diagnostic {
	kept := diags[:0]
	for _, diag := range diags {
		if diag.deferredIndex != nil && info != nil &&
			(info.PropertyRead(diag.deferredIndex) != nil || info.IsResolvedIndexedProperty(diag.deferredIndex)) {
			continue
		}
		kept = append(kept, diag)
	}
	return kept
}

// dropProvisional removes the parser stops that the analyzer, having run,
// decided and reported itself.
func dropProvisional(diags []Diagnostic) []Diagnostic {
	kept := diags[:0]
	var boundary lexer.Position
	for _, diag := range diags {
		if diag.provisional {
			boundary = diag.position()
			continue
		}
		if boundary.IsValid() && diag.Phase == PhaseParsing && diag.position() == boundary {
			diag.boundaryFollowup = true
		}
		kept = append(kept, diag)
	}
	return kept
}

// dropDiagnosticsAfterStop is the single compiler-stop cut. Upstream compiles in
// one pass and a stop unwinds the compiler, so nothing past the scanner position
// of the first stop is ever read. The earliest stop of either phase therefore
// cuts every diagnostic of every phase positioned after it. That includes
// semantic diagnostics the analyzer emitted before it reached the stop (a
// helper's redundant-specifier hint checked before its inline method bodies)
// and the parser's unfinished class body after an unknown name
// (param_partial3). A stop cuts at its cutPosition, so the children an
// after-children stop has already read survive (array_of_proc2).
//
// At a tie the semantic stop wins and the parser diagnostics at its position are
// cut too. The analyzer only reaches the token of a parser stop through a
// carrier the parser left for it to decide, such as an interrupted typed
// constant initializer, which upstream reads as a record constant
// (`"(" expected`) where the parser saw a missing expression.
//
// Positions are only comparable within one source, so diags must hold the
// diagnostics of a single file. Diagnostics that are not positional but deferred
// to the end of the compilation are dropped by SetCompileStopped instead, which
// keeps the analyzer from emitting them at all.
func dropDiagnosticsAfterStop(diags []Diagnostic) []Diagnostic {
	var stop *Diagnostic
	for i := range diags {
		diag := &diags[i]
		if !diag.Stop {
			continue
		}
		if stop == nil || positionBefore(diag.cutPosition(), stop.cutPosition()) ||
			(diag.cutPosition() == stop.cutPosition() && diag.Phase == PhaseSemantic) {
			stop = diag
		}
	}
	if stop == nil {
		return diags
	}
	cut, stopPhase := stop.cutPosition(), stop.Phase
	kept := diags[:0]
	for _, diag := range diags {
		pos := diag.cutPosition()
		if diag.atEOF || positionBefore(cut, pos) ||
			(pos == cut && stopPhase == PhaseSemantic && diag.Phase == PhaseParsing) {
			continue
		}
		kept = append(kept, diag)
	}
	return kept
}

// position returns where the diagnostic is displayed.
func (d Diagnostic) position() lexer.Position {
	return lexer.Position{Line: d.Line, Column: d.Column}
}

// cutPosition returns the scanner position at emission. For a stop, this is
// where compilation ends. It may lie past the displayed position.
func (d Diagnostic) cutPosition() lexer.Position {
	if d.cursorLine != 0 {
		return lexer.Position{Line: d.cursorLine, Column: d.cursorColumn}
	}
	return d.position()
}

// safeMonomorphize runs generic specialization and records a failure as a
// diagnostic, the way safeAnalyze does for semantic analysis.
//
// The recovery itself lives in generics.Monomorphize, so the paths outside this
// package — unit loading and `dwscript compile` — are covered too. This turns
// the reported error into the wire-format diagnostic a frontend caller expects.
func safeMonomorphize(result *Result, opts Options) bool {
	if err := loadUnits(result, opts); err != nil {
		return false
	}
	var declarations []*ast.UnitDeclaration
	for _, unit := range result.unitOrder {
		declarations = append(declarations, unit.Declaration)
	}
	err := generics.Monomorphize(result.Program, declarations...)
	if err == nil {
		return true
	}
	diag := Diagnostic{Phase: PhaseSemantic, Severity: SeverityError, Fatal: true}
	var source *ast.UnitDeclaration
	switch e := err.(type) {
	case *generics.LimitError:
		source = e.Unit
		diag.Code, diag.Message, diag.Line, diag.Column = "E_GENERICS_LIMIT", e.Message, e.Pos.Line, e.Pos.Column
	case *generics.DuplicateError:
		source = e.Unit
		diag.Code, diag.Message, diag.Line, diag.Column = "E_GENERICS_DUPLICATE", e.Message, e.Pos.Line, e.Pos.Column
	default:
		diag.Code = "E_GENERICS_PANIC"
		diag.Message = "internal generic specialization panic"
		diag.Rendered = diag.Message + ": " + err.Error()
	}
	if diag.Rendered == "" {
		diag.Rendered = dwserrors.FormatDWScriptError(diag.Message, diag.Line, diag.Column)
		for _, unit := range result.unitOrder {
			if unit.Declaration == source {
				diag.sourceFile = &unit.FilePath
				diag.Rendered = strings.TrimSuffix(diag.Rendered, "]") + ", file: " + unit.Name + "]"
				break
			}
		}
	}
	result.Diagnostics = append(result.Diagnostics, diag)
	return false
}

func safeAnalyze(analyzer *semantic.Analyzer, result *Result) (err error) {
	defer func() {
		if recovered := recover(); recovered != nil {
			err = fmt.Errorf("semantic analysis panic: %v", recovered)
			if result != nil && !result.HasFatalDiagnostics() {
				result.Diagnostics = append(result.Diagnostics, Diagnostic{
					Message:  "internal semantic analysis panic",
					Rendered: fmt.Sprintf("internal semantic analysis panic: %v\n%s", recovered, strings.TrimSpace(string(debug.Stack()))),
					Code:     "E_SEMANTIC_PANIC",
					Phase:    PhaseSemantic,
					Severity: SeverityError,
					Fatal:    true,
				})
			}
		}
	}()

	return analyzer.Analyze(result.Program)
}

// Compare a directive with each reached diagnostic, regardless of severity.
// A read-only write, for example, is displayed at the member but emitted
// after consuming the operator. A missing closer at EOF points backwards.
//
// A diagnostic from a different source uses independent line numbers. Keep
// its position in the merged stream, including hints inserted at a uses clause.
func directiveAtBoundary(left, right Diagnostic) bool {
	if left.sourceFile != right.sourceFile {
		return false
	}
	return isDirectiveDiagnostic(left) && hasEmissionPosition(right) ||
		isDirectiveDiagnostic(right) && hasEmissionPosition(left)
}

func isDirectiveDiagnostic(diag Diagnostic) bool {
	return diag.lexerDirective && diag.Line != 0
}

func hasEmissionPosition(diag Diagnostic) bool {
	return diag.Line != 0 && (diag.Phase == PhaseSemantic || diag.cursorLine != 0) &&
		diagnosticDeferredBucket(diag) == immediateBucket
}

func setDiagnosticSource(diags []Diagnostic, filename string) {
	for i := range diags {
		diags[i].sourceFile = &filename
	}
}

// These checks report an earlier name after reading a potentially multiline
// argument list, operand or enum initializer. Keep their semantic emission order.
func followsMultilineChildren(d Diagnostic) bool {
	switch semantic.SemanticErrorType(d.Code) {
	case semantic.ErrorArgumentCount, semantic.ErrorVarArgument, semantic.ErrorRedeclaration, semantic.ErrorTypeMismatch:
		return d.afterChildren
	default:
		return false
	}
}

func sortDiagnostics(diags []Diagnostic) {
	sort.SliceStable(diags, func(i, j int) bool {
		left := diags[i]
		right := diags[j]

		// After reading the root block comes the conditional-depth check,
		// then the dictionary walk, then checks for missing implementations.
		// The position of a private hint is the declaration, potentially
		// many lines before the last directive read by the compiler.
		if left.atEOF != right.atEOF || left.Code == string(semantic.HintUnusedPrivateMember) ||
			right.Code == string(semantic.HintUnusedPrivateMember) {
			return diagnosticDeferredBucket(left) < diagnosticDeferredBucket(right)
		}

		// A compiler-directive diagnostic is produced by the tokenizer, which
		// upstream pulls lazily as the compiler advances, so it is emitted where
		// the compiler reached the directive. The go-dws lexer instead runs to
		// completion first and its diagnostics are appended ahead of every
		// semantic one, which the rule below would then pin there. Order such a
		// diagnostic against a semantic message by its emission position
		// when known, including on a shared line.
		if directiveAtBoundary(left, right) {
			return positionBefore(left.cutPosition(), right.cutPosition())
		}

		if left.Severity != SeverityError && right.Severity != SeverityError {
			return false
		}
		// A hint or warning is never reordered against an error: upstream emits
		// both streams as it compiles, so the order they were produced in is the
		// order it prints them, on a shared line as much as across lines. It
		// reports the condition's error before the empty-body hint (`array_in1`,
		// `for_in1`) and the name-resolution hint before the enclosing
		// expression's error (`use_proc_result1`) for the same reason: inner
		// first, not leftmost first.
		if (left.Severity != SeverityError) != (right.Severity != SeverityError) {
			return false
		}

		// A recursive uses traversal interleaves files with unrelated line numbers.
		if left.Code == "E_UNIT_MISSING" && right.Code == "E_UNIT_MISSING" {
			return false
		}
		leftBucket := diagnosticDeferredBucket(left)
		rightBucket := diagnosticDeferredBucket(right)
		if leftBucket != rightBucket {
			return leftBucket < rightBucket
		}
		if leftBucket == forwardNotImplementedBucket || leftBucket == methodForwardBucket {
			// The analyzer already ordered these by table, owner and
			// declaration, or by routine name for global forwards.
			return false
		}

		if left.Line == 0 && right.Line != 0 {
			return false
		}
		if left.Line != 0 && right.Line == 0 {
			return true
		}
		if left.Phase == PhaseSemantic && right.Phase == PhaseSemantic && (left.Stop || right.Stop) {
			// A semantic stop follows all child diagnostics even when its scanner
			// position is on the preceding line (a comma before a newline).
			return false
		}
		// A generic operator fails at its specialization site before the
		// enclosing assignment reports the missing value inside the template.
		if left.Phase == PhaseSemantic && right.Phase == PhaseSemantic &&
			((left.afterChildren && right.Code == string(semantic.ErrorGenericOperator)) ||
				(right.afterChildren && left.Code == string(semantic.ErrorGenericOperator))) {
			return false
		}
		if left.Phase == PhaseSemantic && right.Phase == PhaseSemantic &&
			(followsMultilineChildren(left) || followsMultilineChildren(right)) {
			return false
		}
		if left.Line != right.Line {
			return left.Line < right.Line
		}
		if left.Phase == PhaseSemantic && right.Phase == PhaseSemantic && (left.afterChildren || right.afterChildren) {
			return false
		}
		if left.Phase == right.Phase && left.Severity != right.Severity {
			leftNonError := left.Severity != SeverityError
			rightNonError := right.Severity != SeverityError
			if leftNonError != rightNonError {
				return leftNonError
			}
		}
		leftCount := diagnosticArgumentCountPriority(left)
		rightCount := diagnosticArgumentCountPriority(right)
		if leftCount != rightCount {
			return leftCount < rightCount
		}
		leftStaticClass, leftIsStaticClass := diagnosticStaticClassPriority(left)
		rightStaticClass, rightIsStaticClass := diagnosticStaticClassPriority(right)
		if leftIsStaticClass && rightIsStaticClass && leftStaticClass != rightStaticClass {
			return leftStaticClass < rightStaticClass
		}
		if left.Phase == PhaseParsing && right.Phase == PhaseParsing {
			// The parser is a single pass, like upstream's compiler: the order it
			// recorded its own errors in is the order DWScript prints them, even
			// when a later error sits left of an earlier one on the same line
			// (`set of ;` reports `Type expected` at the ';' before
			// `Enumeration expected` at 'of').
			return false
		}
		if left.Column != right.Column {
			return left.Column < right.Column
		}
		if strings.Contains(left.Message, `Unknown name "`) && strings.Contains(right.Message, `";" expected`) {
			return true
		}
		if strings.Contains(right.Message, `Unknown name "`) && strings.Contains(left.Message, `";" expected`) {
			return false
		}
		leftPhase := diagnosticPhasePriority(left)
		rightPhase := diagnosticPhasePriority(right)
		if leftPhase != rightPhase {
			return leftPhase < rightPhase
		}
		leftSpecificity := diagnosticSpecificityPriority(left)
		rightSpecificity := diagnosticSpecificityPriority(right)
		if leftSpecificity != rightSpecificity {
			return leftSpecificity < rightSpecificity
		}
		return false
	})
	restoreParserStopDiagnosticOrder(diags)
}

// restoreParserStopDiagnosticOrder moves parser stops and follow-up checks
// on a deferred statement boundary after the ordinary
// semantic checks reached at their own source anchor. Keeping this out of the
// comparator avoids conflicting with phase priority across different sources.
func restoreParserStopDiagnosticOrder(diags []Diagnostic) {
	for i := len(diags) - 1; i >= 0; i-- {
		stop := diags[i]
		if stop.Phase != PhaseParsing || (!stop.Stop && !stop.boundaryFollowup) || stop.Severity != SeverityError || stop.sourceFile == nil {
			continue
		}
		last := i
		for j := i + 1; j < len(diags); j++ {
			diag := diags[j]
			if diag.Phase == PhaseSemantic && !diag.Stop && diag.Severity == SeverityError &&
				diag.sourceFile == stop.sourceFile && diag.Line == stop.Line && diag.Column == stop.Column {
				last = j
			}
		}
		if last > i {
			// Shift the intervening diagnostics together so their relative
			// order remains unchanged, including diagnostics from other sources.
			copy(diags[i:last], diags[i+1:last+1])
			diags[last] = stop
		}
	}
}

func diagnosticArgumentCountPriority(diag Diagnostic) int {
	message := strings.TrimPrefix(diag.Message, "Syntax Error: ")
	switch message {
	case "More arguments expected",
		"Too many arguments",
		"No arguments expected":
		return 0
	default:
		return 1
	}
}

func diagnosticStaticClassPriority(diag Diagnostic) (int, bool) {
	switch {
	case strings.Contains(diag.Message, ` is static, instantiation not allowed`):
		return 0, true
	case strings.Contains(diag.Message, ` is static, no instances allowed`):
		return 1, true
	default:
		return 0, false
	}
}

const (
	immediateBucket = iota
	endOfFileBucket
	privateMemberBucket
	typeForwardBucket
	methodForwardBucket
	forwardNotImplementedBucket
)

func diagnosticDeferredBucket(diag Diagnostic) int {
	if diag.atEOF {
		return endOfFileBucket
	}
	switch semantic.SemanticErrorType(diag.Code) {
	case semantic.HintUnusedPrivateMember:
		return privateMemberBucket
	case semantic.ErrorInterfaceForward, semantic.ErrorClassForward:
		return typeForwardBucket
	case semantic.ErrorMethodForward:
		return methodForwardBucket
	case semantic.ErrorRoutineForward:
		return forwardNotImplementedBucket
	}
	return immediateBucket
}

func diagnosticPhasePriority(diag Diagnostic) int {
	if diag.Phase == PhaseParsing {
		return 0
	}
	return 1
}

func diagnosticSpecificityPriority(diag Diagnostic) int {
	switch {
	case diag.Message == "Syntax Error: Object reference needed to read/write an object field":
		return 0
	case diagnosticVisibleMember.MatchString(diag.Message):
		return 0
	case diag.Message == "Syntax Error: Class method or constructor expected":
		return 1
	case diagnosticAccessibleMember.MatchString(diag.Message):
		return 1
	default:
		return 0
	}
}

// parserStopPositions gives the parse-only cutoff and the first stop
// that property resolution cannot recover. An ordinary compiler error
// contributes to neither cutoff.
func parserStopPositions(errs []*parser.ParserError) (first, definite lexer.Position) {
	for _, err := range errs {
		if err == nil || !err.Stop {
			continue
		}
		at := err.Pos
		if err.Cursor.IsValid() {
			at = err.Cursor
		}
		if first.Line == 0 || positionBefore(at, first) {
			first = at
		}
		if err.Provisional || err.DeferredIndex != nil {
			continue
		}
		if definite.Line == 0 || positionBefore(at, definite) {
			definite = at
		}
	}
	return first, definite
}

// DWScript pulls tokens lazily. Our lexer can read ahead during recovery.
// The parser sees messages through its first stop. Checked compilation
// restores those between a provisional call or index and the first definite
// stop, then applies the semantic cutoff. EOF checks require reaching EOF.
func splitLexerDiagnostics(errs []lexer.LexerError, parseErrs []*parser.ParserError) (reached, deferred []lexer.LexerError) {
	first, definite := parserStopPositions(parseErrs)
	if first.Line == 0 {
		return errs, nil
	}
	for _, err := range errs {
		if definite.Line != 0 && (err.AtEOF || positionBefore(definite, err.Pos)) {
			continue
		}
		if err.AtEOF || positionBefore(first, err.Pos) {
			deferred = append(deferred, err)
		} else {
			reached = append(reached, err)
		}
	}
	return reached, deferred
}

// positionBefore reports whether a precedes b in the same source.
func positionBefore(a, b lexer.Position) bool {
	return a.Line < b.Line || (a.Line == b.Line && a.Column < b.Column)
}

// lexerDiagnostics converts lexer diagnostics into front-end diagnostics.
//
// blocksSemantic distinguishes the two sources. A broken {$INCLUDE} means code is
// missing, so analysing the truncated program would produce noise. A message directive
// such as {$FATAL} is different: everything before it parsed correctly and DWScript
// still reports that code's errors, so semantic analysis must run.
func lexerDiagnostics(errs []lexer.LexerError, blocksSemantic bool) []Diagnostic {
	diags := make([]Diagnostic, 0, len(errs))
	for i := range errs {
		severity := lexerSeverity(errs[i].Severity)
		blocking := severity == SeverityError
		diags = append(diags, Diagnostic{
			sourceHints:    errs[i].Pos.Hints,
			lexerDirective: errs[i].Directive,
			atEOF:          errs[i].AtEOF,
			Stop:           errs[i].Stop,
			Message:        errs[i].Message,
			Rendered:       errs[i].Rendered,
			Phase:          PhaseParsing,
			Line:           errs[i].Pos.Line,
			Column:         errs[i].Pos.Column,
			Severity:       severity,
			// Only errors abort the compile; {$HINT} and {$WARNING} must let
			// semantic analysis and execution proceed.
			Fatal:          blocking,
			BlocksSemantic: blocking && blocksSemantic,
		})
	}
	return diags
}

// filterSourceHints applies the compiler default to explicit lexer hints. OFF
// directives have already been suppressed by the lexer; ON carries Default.
func filterSourceHints(diags []Diagnostic, level semantic.HintsLevel) []Diagnostic {
	if level != semantic.HintsLevelDisabled {
		return diags
	}
	filtered := diags[:0]
	for _, diagnostic := range diags {
		if diagnostic.Severity == SeverityHint && diagnostic.Phase == PhaseParsing && diagnostic.sourceHints == token.HintLevelDefault {
			continue
		}
		filtered = append(filtered, diagnostic)
	}
	return filtered
}

// lexerSeverity maps a lexer diagnostic severity onto the front-end severity.
func lexerSeverity(sev lexer.Severity) Severity {
	switch sev {
	case lexer.SeverityWarning:
		return SeverityWarning
	case lexer.SeverityHint:
		return SeverityHint
	default:
		return SeverityError
	}
}

func parserWarnings(warnings []*parser.ParserError) []Diagnostic {
	var diags []Diagnostic
	for _, w := range warnings {
		diags = append(diags, Diagnostic{
			Message: w.Message, Code: w.Code, Phase: PhaseParsing, Severity: SeverityWarning,
			Line: w.Pos.Line, Column: w.Pos.Column, Length: w.Length,
			Rendered: fmt.Sprintf("Warning: %s [line: %d, column: %d]", w.Message, w.Pos.Line, w.Pos.Column),
		})
	}
	return diags
}

func parserDiagnostics(errors []*parser.ParserError) []Diagnostic {
	diags := make([]Diagnostic, 0, len(errors))
	for _, err := range errors {
		if err == nil {
			continue
		}
		message := normalizeParserDiagnosticMessage(err.Message)
		diags = append(diags, Diagnostic{
			Message:        message,
			Code:           err.Code,
			Phase:          PhaseParsing,
			Line:           err.Pos.Line,
			Column:         err.Pos.Column,
			cursorLine:     err.Cursor.Line,
			cursorColumn:   err.Cursor.Column,
			Length:         err.Length,
			Severity:       SeverityError,
			Fatal:          true,
			BlocksSemantic: parserDiagnosticBlocksSemantic(err),
			Stop:           err.Stop,
			provisional:    err.Provisional,
			deferredIndex:  err.DeferredIndex,
		})
	}
	return diags
}

func parserDiagnosticBlocksSemantic(err *parser.ParserError) bool {
	if err == nil {
		return false
	}

	switch err.Code {
	case parser.ErrUnexpectedToken, parser.ErrUnitSection,
		parser.ErrMissingSemicolon,
		parser.ErrMissingLParen,
		parser.ErrMissingRParen,
		parser.ErrMissingRBracket,
		parser.ErrMissingRBrace,
		parser.ErrInvalidExpression,
		parser.ErrNoPrefixParse,
		parser.ErrExpectedIdent,
		parser.ErrExpectedType,
		parser.ErrExpectedOperator,
		parser.ErrInvalidSyntax,
		parser.ErrMissingThen,
		parser.ErrMissingDo,
		parser.ErrMissingOf,
		parser.ErrMissingTo,
		parser.ErrMissingIn,
		parser.ErrMissingColon,
		parser.ErrMissingAssign,
		parser.ErrInvalidType,
		parser.ErrMissingEnd:
		return false
	default:
		// Unknown parser error codes are treated conservatively until their
		// recovery semantics are classified explicitly.
		return true
	}
}

var parserBlockContextSuffix = regexp.MustCompile(` \(in .* block starting at line \d+\)$`)
var semanticVisibilityError = regexp.MustCompile(`^cannot (?:access|call) (?:private|protected) (?:field|method|property|class variable) '([^']+)' of class '([^']+)'$`)
var semanticImplicitVisibilityError = regexp.MustCompile(`^cannot access (?:private|protected) field '([^']+)'$`)
var diagnosticVisibleMember = regexp.MustCompile(`^Member symbol "([^"]+)" is not visible from this scope$`)
var diagnosticAccessibleMember = regexp.MustCompile(`^There is no accessible member with name "([^"]+)" for type `)

func normalizeParserDiagnosticMessage(message string) string {
	message = parserBlockContextSuffix.ReplaceAllString(message, "")

	if strings.HasPrefix(message, "function call must use identifier or member access") {
		return "Not a method"
	}

	if message == "expected type expression after 'array of'" {
		return "Type expected"
	}

	if message == "expected 'end' to close block" {
		return "End of block expected"
	}

	return message
}

func structuredDiagnostic(err *semantic.SemanticError) Diagnostic {
	severity := severityFromSemantic(err.Severity)
	message, line, column, rendered := normalizeSemanticDiagnostic(err.Error(), err.Message, err.Pos.Line, err.Pos.Column, severity)
	return Diagnostic{
		afterChildren: err.AfterChildren,
		Stop:          err.Stop,
		cursorLine:    err.Cursor.Line,
		cursorColumn:  err.Cursor.Column,
		Message:       message,
		Rendered:      rendered,
		Code:          string(err.Type),
		Phase:         PhaseSemantic,
		Line:          line,
		Column:        column,
		Severity:      severity,
		Fatal:         err.Severity == semantic.SeverityError,
	}
}

func semanticDiagnostics(analyzer *semantic.Analyzer) []Diagnostic {
	if analyzer == nil {
		return nil
	}

	structuredErrors := analyzer.StructuredErrors()
	legacyErrors := analyzer.Errors()
	diags := make([]Diagnostic, 0, len(structuredErrors)+len(legacyErrors))
	seen := make(map[string]struct{})
	structuredByMessage := make(map[string][]*semantic.SemanticError, len(structuredErrors))
	for _, err := range structuredErrors {
		if err == nil {
			continue
		}
		key := err.Error()
		structuredByMessage[key] = append(structuredByMessage[key], err)
	}

	for _, errStr := range legacyErrors {
		if candidates := structuredByMessage[errStr]; len(candidates) > 0 {
			err := candidates[0]
			structuredByMessage[errStr] = candidates[1:]
			diag := structuredDiagnostic(err)
			if _, ok := seen[diag.Render()]; ok && !err.PreserveDuplicate {
				continue
			}
			seen[diag.Render()] = struct{}{}
			diags = append(diags, diag)
			continue
		}

		severity, fatal := inferStringSeverity(errStr)
		line, column, message := extractPosition(errStr)
		code := semanticCodeForSeverity(severity)
		message, line, column, rendered := normalizeSemanticDiagnostic(errStr, message, line, column, severity)
		diag := Diagnostic{
			Message:  message,
			Rendered: rendered,
			Code:     code,
			Phase:    PhaseSemantic,
			Line:     line,
			Column:   column,
			Severity: severity,
			Fatal:    fatal,
		}
		if _, ok := seen[diag.Render()]; ok {
			continue
		}
		seen[diag.Render()] = struct{}{}
		diags = append(diags, diag)
	}

	return diags
}

func filterDiagnostics(diags []Diagnostic) []Diagnostic {
	if len(diags) == 0 {
		return diags
	}

	filtered := make([]Diagnostic, 0, len(diags))
	hasEarlierFatal := false
	nameExpectedByLine := make(map[int]bool)
	colonExpectedByLine := make(map[int]bool)
	dotExpectedByLine := make(map[int]bool)
	seenNameExpectedColumnByLine := make(map[int]int)

	for _, diag := range diags {
		if strings.Contains(diag.Message, "Name expected") {
			if prevCol, ok := seenNameExpectedColumnByLine[diag.Line]; ok && diag.Column > 0 && prevCol > 0 && diag.Column-prevCol <= 8 {
				continue
			}
			seenNameExpectedColumnByLine[diag.Line] = diag.Column
			nameExpectedByLine[diag.Line] = true
		}
		if strings.Contains(diag.Message, `Colon ":" expected`) {
			colonExpectedByLine[diag.Line] = true
		}
		if strings.Contains(diag.Message, `Dot "." expected`) {
			dotExpectedByLine[diag.Line] = true
		}

		if typeName := unknownTypeName(diag.Message); typeName != "" {
			for _, existing := range filtered {
				if existing.Line == diag.Line && strings.Contains(existing.Message, `";" expected`) {
					diag.Message = `Unknown name "` + typeName + `"`
					diag.Rendered = dwserrors.FormatDWScriptError(diag.Message, existing.Line, existing.Column)
					diag.Line = existing.Line
					diag.Column = existing.Column
					break
				}
			}
		}

		if diag.Phase == PhaseParsing && diag.Message == "Expression expected" && len(filtered) > 0 {
			prev := filtered[len(filtered)-1]
			if strings.Contains(prev.Message, "Record fields must be declared before record methods") && diag.Line == prev.Line+1 {
				continue
			}
		}

		drop, replaceIdx := classifyDiagnosticForFilter(diag, filtered, hasEarlierFatal, nameExpectedByLine, colonExpectedByLine, dotExpectedByLine)
		if drop {
			continue
		}
		if replaceIdx >= 0 {
			filtered = append(filtered[:replaceIdx], filtered[replaceIdx+1:]...)
		}
		if diag.Fatal {
			hasEarlierFatal = true
		}
		filtered = append(filtered, diag)
	}

	return filtered
}

func classifyDiagnosticForFilter(diag Diagnostic, filtered []Diagnostic, hasEarlierFatal bool, nameExpectedByLine map[int]bool, colonExpectedByLine map[int]bool, dotExpectedByLine map[int]bool) (drop bool, replaceIdx int) {
	replaceIdx = -1

	if nameExpectedByLine[diag.Line] && strings.Contains(diag.Message, "Expression expected before COLON") {
		return true, -1
	}
	if colonExpectedByLine[diag.Line] &&
		strings.Contains(diag.Message, "variable declaration requires a type or initializer") {
		return true, -1
	}
	if dotExpectedByLine[diag.Line] && strings.Contains(diag.Message, "already declared") {
		return true, -1
	}

	if strings.Contains(diag.Message, "instance property '") && strings.Contains(diag.Message, "cannot be a class method") {
		return true, -1
	}

	for i, existing := range filtered {
		if existing.Line != diag.Line || existing.Phase != diag.Phase {
			continue
		}

		if existing.Message == "Syntax Error: Object reference needed to read/write an object field" &&
			diag.Message == "Syntax Error: Class method or constructor expected" {
			return true, -1
		}
		if existing.Message == "Syntax Error: Class method or constructor expected" &&
			diag.Message == "Syntax Error: Object reference needed to read/write an object field" {
			return false, i
		}

		existingVisibleMember, existingIsVisible := visibleMemberName(existing.Message)
		diagVisibleMember, diagIsVisible := visibleMemberName(diag.Message)
		existingAccessibleMember, existingIsAccessible := accessibleMemberName(existing.Message)
		diagAccessibleMember, diagIsAccessible := accessibleMemberName(diag.Message)

		if existingIsVisible && diagIsAccessible && existingVisibleMember == diagAccessibleMember {
			return true, -1
		}
		if existingIsAccessible && diagIsVisible && existingAccessibleMember == diagVisibleMember {
			return false, i
		}
	}

	if !hasEarlierFatal {
		return false, replaceIdx
	}

	if diag.Phase == PhaseParsing && diag.Message == "expected 'end' to close unit declaration" {
		return true, -1
	}

	return false, replaceIdx
}

func unknownTypeName(message string) string {
	message = strings.TrimPrefix(message, "Syntax Error: ")
	const prefix = "unknown type '"
	if !strings.HasPrefix(message, prefix) {
		return ""
	}
	rest := strings.TrimPrefix(message, prefix)
	if idx := strings.Index(rest, "'"); idx >= 0 {
		return rest[:idx]
	}
	return ""
}

func visibleMemberName(message string) (string, bool) {
	matches := diagnosticVisibleMember.FindStringSubmatch(message)
	if len(matches) != 2 {
		return "", false
	}
	return matches[1], true
}

func accessibleMemberName(message string) (string, bool) {
	matches := diagnosticAccessibleMember.FindStringSubmatch(message)
	if len(matches) != 2 {
		return "", false
	}
	return matches[1], true
}

func normalizeSemanticDiagnostic(original, message string, line, column int, severity Severity) (string, int, int, string) {
	if matches := semanticVisibilityError.FindStringSubmatch(message); len(matches) == 3 {
		memberName := matches[1]
		if column > 0 {
			column++
		}
		normalized := fmt.Sprintf(`Member symbol "%s" is not visible from this scope`, memberName)
		return normalized, line, column, dwserrors.FormatDWScriptError(normalized, line, column)
	}
	if matches := semanticImplicitVisibilityError.FindStringSubmatch(message); len(matches) == 2 {
		memberName := matches[1]
		normalized := fmt.Sprintf(`Member symbol "%s" is not visible from this scope`, memberName)
		return normalized, line, column, dwserrors.FormatDWScriptError(normalized, line, column)
	}

	if strings.HasPrefix(message, "Syntax Error:") && line > 0 && column > 0 {
		renderMessage := strings.TrimSpace(strings.TrimPrefix(message, "Syntax Error:"))
		return message, line, column, dwserrors.FormatDWScriptError(renderMessage, line, column)
	}

	if strings.HasPrefix(message, "Error:") && line > 0 && column > 0 {
		return message, line, column, fmt.Sprintf("%s [line: %d, column: %d]", message, line, column)
	}

	if severity == SeverityError && line > 0 && column > 0 && !strings.HasPrefix(message, "Syntax Error:") {
		return message, line, column, dwserrors.FormatDWScriptError(message, line, column)
	}

	return message, line, column, original
}

func severityFromSemantic(sev semantic.ErrorSeverity) Severity {
	switch sev {
	case semantic.SeverityWarning:
		return SeverityWarning
	case semantic.SeverityInfo:
		return SeverityInfo
	case semantic.SeverityHint:
		return SeverityHint
	default:
		return SeverityError
	}
}

func inferStringSeverity(err string) (Severity, bool) {
	switch {
	case strings.HasPrefix(err, "Hint:"):
		return SeverityHint, false
	case strings.HasPrefix(err, "Warning:"):
		return SeverityWarning, false
	case strings.HasPrefix(err, "Info:"):
		return SeverityInfo, false
	default:
		return SeverityError, true
	}
}

func semanticCodeForSeverity(sev Severity) string {
	switch sev {
	case SeverityWarning:
		return "W_SEMANTIC"
	case SeverityInfo:
		return "I_SEMANTIC"
	case SeverityHint:
		return "H_SEMANTIC"
	default:
		return "E_SEMANTIC"
	}
}

func extractPosition(errStr string) (int, int, string) {
	lineIdx := strings.Index(errStr, "[line: ")
	if lineIdx != -1 {
		closeBracket := strings.Index(errStr[lineIdx:], "]")
		if closeBracket != -1 {
			posPart := errStr[lineIdx+7 : lineIdx+closeBracket]
			parts := strings.Split(posPart, ", column: ")
			if len(parts) == 2 {
				line, lineErr := strconv.Atoi(strings.TrimSpace(parts[0]))
				column, colErr := strconv.Atoi(strings.TrimSpace(parts[1]))
				if lineErr == nil && colErr == nil {
					message := strings.TrimSpace(errStr[:lineIdx])
					return line, column, message
				}
			}
		}
	}

	if idx := strings.LastIndex(errStr, " at "); idx != -1 {
		pos := errStr[idx+4:]
		parts := strings.Split(pos, ":")
		if len(parts) == 2 {
			line, lineErr := strconv.Atoi(parts[0])
			column, colErr := strconv.Atoi(parts[1])
			if lineErr == nil && colErr == nil {
				return line, column, strings.TrimSpace(errStr[:idx])
			}
		}
	}

	return 0, 0, errStr
}
