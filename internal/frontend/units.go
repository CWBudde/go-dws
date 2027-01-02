package frontend

import (
	"errors"
	"fmt"
	"runtime/debug"
	"slices"
	"strings"

	dwserrors "github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (r *Result) deferredIndexStops() []*ast.IndexExpression {
	var indices []*ast.IndexExpression
	for _, diag := range r.Diagnostics {
		if diag.Stop && diag.deferredIndex != nil {
			indices = append(indices, diag.deferredIndex)
		}
	}
	return indices
}

func safeAnalyzeWithUnits(analyzer *semantic.Analyzer, result *Result, opts Options) (err error) {
	defer recoverUnitPanic(result, &err)
	if err = analyzeUnits(analyzer, result, opts); err != nil {
		return err
	}
	return safeAnalyze(analyzer, result)
}

func recoverUnitPanic(result *Result, err *error) {
	if recovered := recover(); recovered != nil {
		*err = fmt.Errorf("semantic analysis panic: %v", recovered)
		result.Diagnostics = append(result.Diagnostics, Diagnostic{Message: "internal semantic analysis panic", Rendered: fmt.Sprintf("%v\n%s", *err, strings.TrimSpace(string(debug.Stack()))), Code: "E_SEMANTIC_PANIC", Phase: PhaseSemantic, Severity: SeverityError, Fatal: true})
	}
}

func (r *Result) unitFailure(err error) error {
	var src *units.SourceError
	if errors.As(err, &src) {
		reached, _ := splitLexerDiagnostics(src.Directives, src.Parse)
		diags := lexerDiagnostics(reached, false)
		diags = append(diags, parserDiagnostics(src.Parse)...)
		if slices.ContainsFunc(diags, func(d Diagnostic) bool { return d.Fatal }) {
			setDiagnosticSource(diags, src.Path)
			r.Diagnostics = append(r.Diagnostics, diags...)
			return err
		}
	}
	r.Diagnostics = append(r.Diagnostics, Diagnostic{Message: err.Error(), Phase: PhaseSemantic, Severity: SeverityError, Fatal: true})
	return err
}

// loadUnits resolves the graph before specialization, including when semantic
// checks are disabled. Keep these exact declarations for analysis and execution.
func loadUnits(result *Result, opts Options) (err error) {
	defer recoverUnitPanic(result, &err)
	opts.HostUnits.Import(result.Program)
	imports := units.ProgramImports(result.Program)
	if len(imports) == 0 {
		return nil
	}
	paths, source := opts.UnitSearchPaths, opts.Filename
	if roots := opts.SourceRoots; roots != nil {
		paths = roots.SearchPaths(opts.IncludeDir, paths)
		source = roots.Anchor(source)
	} else if len(paths) == 0 {
		if dir := includeDirFor(opts.Filename); dir != "" {
			paths = []string{dir}
		}
	}
	registry := units.NewSourceRegistry(paths, opts.SourceRoots)
	registry.SetSourceFile(source)
	registry.SetHostSources(opts.HostUnits)
	registry.SetSourceLookup(opts.UnitExtensions, opts.IncludeResolver)
	registry.SetSourceReader(opts.UnitReader)
	registry.SetMacroClock(opts.MacroClock)
	registry.SetDefines(opts.Defines)
	registry.SetDWScriptCompatibility(opts.DWScriptCompatibility)
	registry.SetFilterScript(opts.FilterScript)
	registry.SetJSONQueries(opts.JSONQueries)
	result.UnitRegistry = registry
	if err := registry.LoadImports(imports); err != nil {
		var mismatch *units.NameMismatch
		if errors.As(err, &mismatch) {
			pos := mismatch.Unit.Declaration.Name.Pos()
			const message = "Unit name does not match file name"
			result.Diagnostics = append(result.Diagnostics, Diagnostic{
				Message: message, Code: "E_UNIT_NAME", Phase: PhaseSemantic, Severity: SeverityError, Fatal: true,
				Rendered: fmt.Sprintf("Syntax Error: %s [line: %d, column: %d, file: %s]", message, pos.Line, pos.Column, mismatch.Requested),
				Line:     pos.Line, Column: pos.Column, sourceFile: &mismatch.Unit.FilePath,
			})
			return err
		}
		var cycle *units.InterfaceCycle
		if errors.As(err, &cycle) {
			pos := cycle.Reference.Pos()
			const message = "Circular referencing units detected"
			result.Diagnostics = append(result.Diagnostics, Diagnostic{
				Message: message, Code: "E_UNIT_CYCLE", Phase: PhaseSemantic, Severity: SeverityError, Fatal: true,
				Rendered: fmt.Sprintf("Syntax Error: %s [line: %d, column: %d, file: %s]", message, pos.Line, pos.Column, cycle.Owner.Name),
				Line:     pos.Line, Column: pos.Column, sourceFile: &cycle.Owner.FilePath,
			})
			return err
		}
		var missing units.MissingImports
		if !errors.As(err, &missing) {
			return result.unitFailure(err)
		}
		for _, item := range missing {
			pos := item.Reference.Pos()
			message := fmt.Sprintf(`Unknown unit "%s"`, item.Reference.Value)
			rendered := dwserrors.FormatDWScriptError(message, pos.Line, pos.Column)
			if item.UnitName != "" {
				message = fmt.Sprintf(`Unit "%s" referenced in unit "%s" not found`, item.Reference.Value, item.UnitName)
				rendered = fmt.Sprintf("Syntax Error: %s [line: %d, column: %d, file: %s]", message, pos.Line, pos.Column, item.UnitName)
			}
			result.Diagnostics = append(result.Diagnostics, Diagnostic{
				Message: message, Rendered: rendered, Code: "E_UNIT_MISSING",
				Phase: PhaseSemantic, Severity: SeverityError, Fatal: true,
				Line: pos.Line, Column: pos.Column, sourceFile: &item.FilePath,
			})
		}
		return err
	}
	order, err := registry.ComputeInitializationOrder()
	if err != nil {
		return result.unitFailure(err)
	}
	for _, name := range order {
		unit, ok := registry.GetUnit(name)
		if !ok {
			return result.unitFailure(fmt.Errorf("unit %q not found in registry", name))
		}
		// Implicit units already live in every analyzer's enclosing scope.
		if !unit.Implicit {
			result.unitOrder = append(result.unitOrder, unit)
		}
	}
	return nil
}

func analyzeUnits(analyzer *semantic.Analyzer, result *Result, opts Options) error {
	registry := result.UnitRegistry
	if registry == nil {
		return nil
	}
	available := make(map[string]*semantic.SymbolTable)
	sources := templateSources(result.unitOrder)
	unfinished := make(map[*units.Unit]func() error)
	var pending []*units.Unit
	// A specialized body needs the private scope of its template. In a cycle
	// that scope can belong to a unit whose own implementation still waits.
	var finish func(unit *units.Unit) error
	finish = func(unit *units.Unit) error {
		complete := unfinished[unit]
		if complete == nil {
			return nil
		}
		delete(unfinished, unit)
		for _, source := range sources[unit] {
			if err := finish(source); err != nil {
				return err
			}
		}
		return complete()
	}
	for _, unit := range result.unitOrder {
		complete, err := prepareUnit(result, analyzer, unit, available, opts)
		if err != nil {
			return err
		}
		unfinished[unit] = complete
		// In an implementation cycle the peer interface may be published
		// later in the order. Acyclic units retain their original check order.
		if slices.ContainsFunc(unit.Uses, func(dep string) bool {
			dependency, ok := registry.GetUnit(dep)
			return ok && !dependency.Implicit && available[ident.Normalize(dep)] == nil
		}) || slices.ContainsFunc(sources[unit], func(source *units.Unit) bool {
			return unfinished[source] != nil
		}) {
			pending = append(pending, unit)
		} else if err := finish(unit); err != nil {
			return err
		}
	}
	for _, unit := range pending {
		if err := finish(unit); err != nil {
			return err
		}
	}
	for _, unitAnalyzer := range result.unitAnalyzers {
		unitAnalyzer.ResolveUnitHostCalls()
	}
	return provideProgramUnits(analyzer, result, available)
}

// provideProgramUnits makes the directly imported interfaces visible to the main program.
func provideProgramUnits(analyzer *semantic.Analyzer, result *Result, available map[string]*semantic.SymbolTable) error {
	for _, name := range units.ProgramImports(result.Program) {
		unit, ok := result.UnitRegistry.GetUnit(name.Value)
		if !ok {
			return result.unitFailure(fmt.Errorf("unit %q not found in registry", name.Value))
		}
		if unit.Implicit {
			continue
		}
		if err := analyzer.ProvideUnitSymbols(name.Value, available[ident.Normalize(name.Value)]); err != nil {
			return result.unitFailure(err)
		}
	}
	return nil
}

// prepareUnit publishes one interface. The returned pass checks its
// implementation once every required interface has become available.
func prepareUnit(result *Result, analyzer *semantic.Analyzer, unit *units.Unit, available map[string]*semantic.SymbolTable, opts Options) (func() error, error) {
	directives := filterSourceHints(lexerDiagnostics(unit.DirectiveDiagnostics, false), opts.HintsLevel)
	setDiagnosticSource(directives, unit.FilePath)
	recovering := len(unit.SectionErrors) != 0
	for _, diagnostic := range unit.DirectiveDiagnostics {
		if diagnostic.UnknownSwitch {
			recovering = true
			continue
		}
		if diagnostic.Constant && diagnostic.Severity == lexer.SeverityError {
			result.Diagnostics = append(result.Diagnostics, directives...)
			return nil, fmt.Errorf("compiler directive error in unit %q", unit.Name)
		}
	}
	unitAnalyzer := semantic.NewAnalyzer()
	unitAnalyzer.SetHostFunctions(opts.HostFunctions, opts.HostCalls)
	if unit.Host {
		unitAnalyzer.SetHostUnit(unit.Name)
	}
	unitAnalyzer.SetDWScriptCompatibility(opts.DWScriptCompatibility)
	unitAnalyzer.SetAllowClosures(opts.AllowClosures)
	unitAnalyzer.SetSemanticInfo(analyzer.GetSemanticInfo())
	unitAnalyzer.ShareUnitGenericScopes(analyzer)
	unitAnalyzer.ShareUnitMemberUsage(analyzer)
	unitAnalyzer.SetHintsLevel(opts.HintsLevel)
	unitAnalyzer.SetSymbolDictionaryDiagnostics(!opts.DisableSymbolDictionaryDiagnostics)
	unitAnalyzer.SetVariablesAsVarOnly(opts.VariablesAsVarOnly)
	unitAnalyzer.SetFilterScript(opts.FilterScript)
	unitAnalyzer.SetJSONQueries(opts.JSONQueries)
	// Upstream initializes the unit symbol tables in the same guarded block as
	// the program's, so a stop in the main source skips the end-of-compilation
	// checks of the units too.
	unitAnalyzer.SetCompileStopped(result.HasParserStop())
	unitAnalyzer.SetSource(unit.Source, unit.FilePath)
	var hostTypes []types.Type
	if unit.IsBigIntegers() {
		hostTypes = []types.Type{types.BigInteger}
	}
	finish, prepareErr := unitAnalyzer.PrepareUnit(unit.Declaration, available, hostTypes...)
	complete := func() error {
		err := prepareErr
		if err == nil {
			err = finish()
		}
		// A completed unit with an ordinary body error still exports its
		// interface. The main script may stop before the tables initialize.
		var analysis *semantic.AnalysisError
		resume := prepareErr == nil && errors.As(err, &analysis) &&
			!slices.ContainsFunc(unitAnalyzer.StructuredErrors(), func(d *semantic.SemanticError) bool { return d.Stop })
		fatal := result.collectUnitDiagnostics(unit, unitAnalyzer, directives, recovering || resume)
		if err != nil && !fatal {
			return result.unitFailure(err)
		}
		if resume {
			return nil
		}
		return err
	}
	if prepareErr != nil {
		return nil, complete()
	}
	if unit.IsScriptRTTI() {
		// Register equality on this module's identity record alone. An ordinary
		// script record with the same spelling does not acquire the operator.
		info := unitAnalyzer.GetRecords()["trttitypeinfo"]
		if info == nil {
			return nil, result.unitFailure(fmt.Errorf("missing RTTI type identity"))
		}
		info.Equatable = true
	}
	unit.Symbols = unitAnalyzer.GetUnitSymbols(unit.Name)
	if err := unit.BindNumericConstructor(); err != nil {
		return nil, result.unitFailure(err)
	}
	available[ident.Normalize(unit.Name)] = unit.Symbols
	return complete, nil
}

// collectUnitDiagnostics records one unit's messages and reports whether a
// fatal diagnostic already explains an analysis failure.
func (r *Result) collectUnitDiagnostics(unit *units.Unit, unitAnalyzer *semantic.Analyzer, directives []Diagnostic, recovering bool) bool {
	diagnostics := semanticDiagnostics(unitAnalyzer)
	// A malformed header can be recognized only after resolving its owner.
	// Keep the warning and stop at the same token together at the import.
	for i, diag := range diagnostics {
		if diag.Stop && i > 0 && diagnostics[i-1].Severity == SeverityWarning && diagnostics[i-1].position() == diag.position() {
			recovering = true
		}
	}
	for i := range diagnostics {
		diag := &diagnostics[i]
		if !recovering && diag.Severity == SeverityHint && diag.Line > 0 && strings.HasSuffix(diag.Rendered, "]") {
			diag.Rendered = strings.TrimSuffix(diag.Rendered, "]") + ", file: " + unit.Name + "]"
		}
	}
	// Section errors preserve the declaration tree and do not stop the
	// compiler. A semantic stop still cuts later messages in this file.
	directives = append(directives, parserDiagnostics(unit.SectionErrors)...)
	directives = append(directives, parserWarnings(unit.SectionWarnings)...)
	unitDiagnostics := dropDiagnosticsAfterStop(append(directives, diagnostics...))
	setDiagnosticSource(unitDiagnostics, unit.FilePath)
	if r.unitAnalyzers == nil {
		r.unitAnalyzers = make(map[*units.Unit]*semantic.Analyzer)
	}
	r.unitAnalyzers[unit] = unitAnalyzer
	if recovering {
		if r.unitRecovery == nil {
			r.unitRecovery = make(map[*units.Unit][]Diagnostic)
		}
		sortDiagnostics(unitDiagnostics)
		r.unitRecovery[unit] = unitDiagnostics
	} else {
		r.Diagnostics = append(r.Diagnostics, unitDiagnostics...)
	}
	return slices.ContainsFunc(diagnostics, func(d Diagnostic) bool { return d.Fatal })
}

// mergeUnitDiagnostics reads imports in source order. The first uses spelling,
// including a transitive import, supplies the logical filename in DWScript.
// A unit's declaration position is local to that file, so insert case hints and
// recovered source errors at the import after sorting within each source.
func (r *Result) mergeUnitDiagnostics(main []Diagnostic, level semantic.HintsLevel) []Diagnostic {
	if r.UnitRegistry == nil {
		return main
	}
	seen := make(map[*units.Unit]bool)
	var merged []Diagnostic
	// Private members are checked after the main table, once per imported
	// unit. Preserve the first uses spelling without sorting unrelated files
	// by their declaration coordinates.
	pending := r.unitAnalyzers
	r.unitAnalyzers = nil
	var privateHints, missingBodies []Diagnostic
	var visit func(string)
	visit = func(name string) {
		unit, ok := r.UnitRegistry.GetUnit(name)
		if !ok || unit.Implicit || seen[unit] {
			return
		}
		seen[unit] = true
		merged = appendUnitCaseHint(merged, unit, name, level)
		if analyzer := pending[unit]; analyzer != nil {
			for _, member := range analyzer.CompleteUnitMembers(r.Program.End()) {
				d := structuredDiagnostic(member)
				d.Rendered = strings.TrimSuffix(d.Render(), "]") + ", file: " + name + "]"
				d.sourceFile = &unit.FilePath
				if member.Type == semantic.HintUnusedPrivateMember {
					privateHints = append(privateHints, d)
				} else {
					missingBodies = append(missingBodies, d)
				}
			}
		}
		for _, dep := range unit.Uses {
			visit(dep)
		}
		for _, diag := range r.unitRecovery[unit] {
			if rendered := diag.Render(); diag.Line > 0 && strings.HasSuffix(rendered, "]") {
				diag.Rendered = strings.TrimSuffix(rendered, "]") + ", file: " + name + "]"
			}
			merged = append(merged, diag)
		}
	}
	for _, ref := range units.ProgramImports(r.Program) {
		for len(main) > 0 && positionBefore(main[0].position(), ref.Pos()) {
			if main[0].Stop && positionBefore(main[0].cutPosition(), ref.Pos()) {
				return append(merged, main...)
			}
			merged = append(merged, main[0])
			main = main[1:]
		}
		visit(ref.Value)
	}
	merged = append(merged, main...)
	if slices.ContainsFunc(merged, func(d Diagnostic) bool { return d.Stop }) {
		return merged
	}
	merged = append(merged, missingBodies...)
	if len(privateHints) == 0 {
		return merged
	}
	// All declarations are checked before either table is initialized.
	beforeBodies := slices.IndexFunc(merged, func(d Diagnostic) bool {
		return diagnosticDeferredBucket(d) > privateMemberBucket
	})
	if beforeBodies < 0 {
		return append(merged, privateHints...)
	}
	return slices.Insert(merged, beforeBodies, privateHints...)
}

func appendUnitCaseHint(diags []Diagnostic, unit *units.Unit, name string, level semantic.HintsLevel) []Diagnostic {
	if name == unit.Name || !ident.Equal(name, unit.Name) {
		return diags
	}
	pos := unit.Declaration.Name.Pos()
	if pos.Hints == token.HintLevelDisabled || (pos.Hints == token.HintLevelDefault && level == semantic.HintsLevelDisabled) {
		return diags
	}
	const message = "Unit name case does not match file name"
	return append(diags, Diagnostic{
		Message: message, Phase: PhaseSemantic, Severity: SeverityHint,
		Rendered: fmt.Sprintf("Hint: %s [line: %d, column: %d, file: %s]", message, pos.Line, pos.Column, name),
		Line:     pos.Line, Column: pos.Column, sourceFile: &unit.FilePath,
	})
}

// templateSources lists the units whose private scope a unit needs to check a
// specialization that was emitted beside one of its own types.
func templateSources(order []*units.Unit) map[*units.Unit][]*units.Unit {
	origins := make(map[ast.Node]*units.Unit)
	for _, unit := range order {
		if unit.ImplementationSection == nil {
			continue
		}
		for _, stmt := range unit.ImplementationSection.Statements {
			anchor, ok := stmt.(*ast.EmptyStatement)
			if !ok || anchor.GenericCheck == nil {
				continue
			}
			for _, binding := range anchor.GenericCheck.UnitDecls {
				origins[binding.Decl] = unit
			}
			for _, binding := range anchor.GenericCheck.UnitMethods {
				origins[binding.Method] = unit
			}
		}
	}
	if len(origins) == 0 {
		return nil
	}
	sources := make(map[*units.Unit][]*units.Unit)
	for _, unit := range order {
		ast.Inspect(unit.Declaration, func(node ast.Node) bool {
			if source := origins[node]; source != nil && source != unit && !slices.Contains(sources[unit], source) {
				sources[unit] = append(sources[unit], source)
			}
			return true
		})
	}
	return sources
}
