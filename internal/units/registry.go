package units

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/sourcefs"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// UnitRegistry manages loaded units and handles unit dependencies.
// It caches compiled units to avoid reloading and detects circular dependencies.
type UnitRegistry struct {
	host            HostSources
	sources         *sourcefs.Roots
	includeResolver lexer.IncludeResolver
	macroClock      lexer.MacroClock
	readSource      func(string) ([]byte, error)
	// units maps unit names to loaded Unit instances (case-insensitive)
	units *ident.Map[*Unit]

	// loading tracks units currently being loaded to detect circular dependencies
	loading map[string]bool

	// cache stores parsed units to speed up repeated loads
	cache *UnitCache

	// sourceFile is excluded from unit lookup; a driver can share a unit's stem.
	sourceFile string
	extensions []string

	// registrationOrder retains uses traversal order for initialization ties.
	registrationOrder []string

	// loadingChain tracks the current dependency chain for error reporting
	loadingChain []string

	// searchPaths are directories to search for unit files
	searchPaths           []string
	defines               []string
	dwscriptCompatibility bool
	filterScript          bool
	jsonQueries           bool
	allowDiscovery        bool
}

// SetSourceLookup configures the unit file suffixes and include callback before
// loading. Empty suffixes use .dws then .pas. A nil callback resolves includes
// relative to each unit's directory.
func (r *UnitRegistry) SetSourceLookup(extensions []string, resolver lexer.IncludeResolver) {
	r.extensions = slices.Clone(extensions)
	r.includeResolver = resolver
}

// SetSourceReader supplies a host reader after unit name and path resolution.
// The default is os.ReadFile.
func (r *UnitRegistry) SetSourceReader(read func(string) ([]byte, error)) {
	r.readSource = read
}

// SetMacroClock selects the main compiler's clock for unit time macros.
func (r *UnitRegistry) SetMacroClock(clock lexer.MacroClock) {
	r.macroClock = clock
}

// SetSourceFile excludes the top-level source from subsequent unit lookup.
func (r *UnitRegistry) SetSourceFile(path string) {
	r.sourceFile = path
}

// SetDWScriptCompatibility applies the main program's parser rules to imported units.
func (r *UnitRegistry) SetDWScriptCompatibility(enabled bool) {
	r.dwscriptCompatibility = enabled
}

// SetFilterScript applies the caller's pas2js grammar to dependencies.
func (r *UnitRegistry) SetFilterScript(enabled bool) {
	r.filterScript = enabled
}

// SetJSONQueries applies the main program's query syntax to imported units.
func (r *UnitRegistry) SetJSONQueries(enabled bool) {
	r.jsonQueries = enabled
}

// SetDefines configures initial conditional symbols for loaded unit sources.
func (r *UnitRegistry) SetDefines(names []string) {
	r.defines = append([]string(nil), names...)
}

// NewUnitRegistry creates a new unit registry with the given search paths.
// If no search paths are provided, only the current directory is searched.
func NewUnitRegistry(searchPaths []string) *UnitRegistry {
	return NewSourceRegistry(searchPaths, nil)
}

// NewSourceRegistry scopes discovery, source reads and unit-relative includes
// to the same roots. A restricted registry never consults the unrooted cache.
func NewSourceRegistry(searchPaths []string, roots *sourcefs.Roots) *UnitRegistry {
	if roots == nil && searchPaths == nil {
		searchPaths = []string{"."}
	}
	return &UnitRegistry{
		allowDiscovery: true,
		sources:        roots,
		units:          ident.NewMap[*Unit](),
		loading:        make(map[string]bool),
		loadingChain:   make([]string, 0),
		searchPaths:    searchPaths,
		cache:          NewUnitCache(),
	}
}

// RegisterUnit registers a unit in the registry.
// Returns an error if a unit with the same name (case-insensitive) is already registered.
func (r *UnitRegistry) RegisterUnit(name string, unit *Unit) error {
	// Check if already registered
	if r.units.Has(name) {
		return fmt.Errorf("unit '%s' is already registered", name)
	}

	// Register the unit
	r.units.Set(name, unit)
	r.registrationOrder = append(r.registrationOrder, name)
	return nil
}

// GetUnit retrieves a unit by name from the registry.
// Returns the unit and true if found, nil and false otherwise.
// The name lookup is case-insensitive.
func (r *UnitRegistry) GetUnit(name string) (*Unit, bool) {
	return r.units.Get(name)
}

// LoadUnit loads a unit by name, searching in the configured search paths.
// The unit is parsed, its dependencies are recursively loaded, and it's registered in the registry.
// Returns an error if:
//   - The unit file cannot be found
//   - The unit file cannot be parsed
//   - An interface-only cycle is detected
//   - A dependency cannot be loaded
func (r *UnitRegistry) LoadUnit(name string, searchPaths []string) (*Unit, error) {
	start := len(r.registrationOrder)
	unit, err := r.loadUnit(name, searchPaths, false)
	if err := r.finishLoad(start, err); err != nil {
		return nil, err
	}
	return unit, nil
}

func (r *UnitRegistry) loadUnit(name string, searchPaths []string, forAnalysis bool) (*Unit, error) {
	if unit, exists := r.units.Get(name); exists {
		if !forAnalysis && unit.RecoveryError != nil {
			return nil, unit.RecoveryError
		}
		return unit, nil
	}
	if !r.allowDiscovery {
		return nil, fmt.Errorf("unit %q is not in the compiled program: %w", name, errUnitNotFound)
	}
	return r.discoverUnit(name, searchPaths, forAnalysis)
}

func (r *UnitRegistry) discoverUnit(name string, searchPaths []string, forAnalysis bool) (*Unit, error) {
	normalized := ident.Normalize(name)
	if r.loading[normalized] {
		// Build the cycle path for better error reporting
		cyclePath := append(r.loadingChain, name)
		return nil, fmt.Errorf("circular dependency detected: %s", strings.Join(cyclePath, " -> "))
	}

	// Mark as loading and add to chain
	r.loading[normalized] = true
	r.loadingChain = append(r.loadingChain, name)
	defer func() {
		// Clean up loading state when done
		delete(r.loading, normalized)
		if len(r.loadingChain) > 0 {
			r.loadingChain = r.loadingChain[:len(r.loadingChain)-1]
		}
	}()

	// Merge search paths (prefer provided paths, then registry's default paths)
	paths := searchPaths
	if len(paths) == 0 {
		paths = r.searchPaths
	}

	// Clear keeps the parse cache. Rebuild the dependency graph even on
	// cache hits so validation and initialization see every peer.
	if cached, found := r.cachedUnit(normalized); found {
		imports := sectionImports(nil, cached.InterfaceSection)
		imports = sectionImports(imports, cached.ImplementationSection)
		if err := r.loadImports(imports, paths, cached, forAnalysis); err != nil {
			return nil, err
		}
		return cached, r.RegisterUnit(name, cached)
	}

	// Find the unit file
	filePath := name + ".pas"
	var err error
	if _, host := r.host.Sources[normalized]; !host {
		filePath, err = findUnitExcluding(r.sources, name, paths, r.sourceFile, r.extensions...)
	}
	if errors.Is(err, errUnitNotFound) && semantic.IsImplicitUnit(name) {
		// Keep the dependency graph intact for explicit uses. Its builtins
		// already live in the enclosing compiler and interpreter scopes.
		unit := NewUnit(name, "")
		unit.Implicit = true
		return unit, r.RegisterUnit(name, unit)
	}
	if err != nil {
		return nil, fmt.Errorf("cannot load unit '%s': %w", name, err)
	}

	unit, imports, err := r.readUnit(name, filePath, forAnalysis)
	if err != nil {
		return nil, err
	}
	if err := r.loadImports(imports, paths, unit, forAnalysis); err != nil {
		return nil, err
	}

	// Register the unit
	if err := r.RegisterUnit(name, unit); err != nil {
		return nil, err
	}

	return unit, nil
}

func (r *UnitRegistry) cachedUnit(name string) (*Unit, bool) {
	if r.sources != nil || len(r.host.Sources) > 0 {
		return nil, false
	}
	return r.cache.Get(name)
}

func (r *UnitRegistry) readUnit(name, filePath string, forAnalysis bool) (*Unit, []*ast.Identifier, error) {
	if source, ok := r.host.Sources[ident.Normalize(name)]; ok {
		return r.parseUnit(name, filePath, source, hostLexer(source), true, forAnalysis)
	}
	read := r.readSource
	if read == nil {
		read = r.sources.ReadFile
	}
	source, err := read(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("cannot read unit file '%s': %w", filePath, err)
	}

	// Parse the unit file
	resolver := r.includeResolver
	if resolver == nil {
		resolver = lexer.SourceIncludeResolver(filepath.Dir(filePath), r.sources)
	}
	l := lexer.New(string(source), lexer.WithIncludeResolver(resolver), lexer.WithDefines(r.defines...),
		lexer.WithFilterScript(r.filterScript), lexer.WithMacroClock(r.macroClock))
	return r.parseUnit(name, filePath, string(source), l, false, forAnalysis)
}

func (r *UnitRegistry) parseUnit(name, filePath, source string, l *lexer.Lexer, host, forAnalysis bool) (*Unit, []*ast.Identifier, error) {
	p := parser.NewParserBuilder(l).WithStrictMode(r.dwscriptCompatibility).
		WithFilterScript(r.filterScript && !host).WithJSONQueries(r.jsonQueries).Build()
	program := p.ParseProgram()

	unit := NewUnit(name, filePath)
	unit.Host = host
	if err := checkUnitSource(unit, p, forAnalysis); err != nil {
		// A source reader may have expanded includes. Keep the token
		// locations available for the reader's original-source mapping.
		if r.readSource != nil {
			err = &SourceError{Path: filePath, Parse: p.Errors(), Directives: p.LexerDirectiveDiagnostics(), cause: err}
		}
		return nil, nil, err
	}

	// Extract the unit declaration from the program
	// A unit file should have exactly one statement: the UnitDeclaration
	if len(program.Statements) == 0 {
		return nil, nil, fmt.Errorf("unit file '%s' is empty", filePath)
	}

	if host && len(program.Statements) != 1 {
		return nil, nil, fmt.Errorf("expected a single declaration for host unit %q", name)
	}
	unitDecl, ok := program.Statements[0].(*ast.UnitDeclaration)
	if !ok {
		// This might be a program file, not a unit file
		return nil, nil, fmt.Errorf("file '%s' is not a unit (expected 'unit' declaration)", filePath)
	}

	// Create the unit from the parsed declaration
	unit.Name = unitDecl.Name.Value
	unit.Declaration = unitDecl
	unit.Source = source
	if host {
		bindHostImports(unitDecl.InterfaceSection)
		bindHostImports(unitDecl.ImplementationSection)
	} else {
		r.host.Import(program)
	}
	unit.DirectiveDiagnostics = p.LexerDirectiveDiagnostics()
	unit.SectionErrors = p.Errors()
	unit.SectionWarnings = p.Warnings()

	// Extract sections from the parsed AST
	unit.InterfaceSection = unitDecl.InterfaceSection
	unit.ImplementationSection = unitDecl.ImplementationSection
	unit.InitializationSection = unitDecl.InitSection
	unit.FinalizationSection = unitDecl.FinalSection

	// Keep the original identifiers until loading finishes. The dependency
	// graph needs names only, but a missing import belongs to its uses token.
	var imports []*ast.Identifier
	for _, ref := range ProgramImports(program) {
		if _, registered := r.host.Sources[ident.Normalize(ref.Value)]; host && !registered {
			return nil, nil, MissingImports{{Reference: ref, UnitName: unit.Name, FilePath: filePath}}
		}
		if !ident.Contains(unit.Uses, ref.Value) {
			unit.Uses = append(unit.Uses, ref.Value)
			imports = append(imports, ref)
		}
	}
	return unit, imports, nil
}

// checkUnitSource limits recovery to errors that leave a usable declaration tree.
func checkUnitSource(unit *Unit, p *parser.Parser, forAnalysis bool) error {
	name := unit.Name
	if errs := p.LexerIncludeErrors(); len(errs) > 0 {
		return fmt.Errorf("include errors in unit '%s': %v", name, errs)
	}

	// Preserve fatal directives even if truncation also caused parser errors.
	// Malformed literals share this channel. Keep their source positions for
	// strict loads and let the frontend render them during analysis.
	for _, diagnostic := range p.LexerDirectiveDiagnostics() {
		if diagnostic.Severity != lexer.SeverityError {
			continue
		}
		if diagnostic.Constant {
			// A strict loader has no later analysis pass to reject this source.
			err := fmt.Errorf("%s:%d:%d: %s", unit.FilePath, diagnostic.Pos.Line, diagnostic.Pos.Column, diagnostic.Message)
			if !forAnalysis {
				return err
			}
			unit.RecoveryError = err
			continue
		}
		err := fmt.Errorf("compiler directive error in unit %q: %s", name, diagnostic.Error())
		if !forAnalysis || !diagnostic.UnknownSwitch {
			return err
		}
		unit.RecoveryError = err
	}

	// Misplaced statements and duplicate sections leave the declarations
	// intact, so the frontend can still check outstanding forwards.
	if errs := p.Errors(); len(errs) != 0 {
		messages := make([]string, len(errs))
		recoverable := forAnalysis
		for i, err := range errs {
			messages[i] = err.Error()
			recoverable = recoverable && err.Code == parser.ErrUnitSection
		}
		err := fmt.Errorf("parse errors in unit '%s': %s", name, strings.Join(messages, "; "))
		if !recoverable {
			return err
		}
		unit.RecoveryError = err
	}

	return nil
}

// SourceError retains errors from a transformed unit that could not be
// registered. Error and Unwrap preserve the original loader failure.
type SourceError struct {
	cause      error
	Path       string
	Parse      []*parser.ParserError
	Directives []lexer.LexerError
}

func (e *SourceError) Error() string { return e.cause.Error() }
func (e *SourceError) Unwrap() error { return e.cause }

// NameMismatch identifies an import whose file declares a different unit.
// Its declared name cannot be used to address the registered dependency.
type NameMismatch struct {
	Unit      *Unit
	Requested string
}

func (e *NameMismatch) Error() string {
	return fmt.Sprintf("unit %q does not match requested unit %q", e.Unit.Name, e.Requested)
}

// MissingImport identifies an unresolved reference in a program or unit.
type MissingImport struct {
	Reference *ast.Identifier
	UnitName  string
	FilePath  string
}

// MissingImports collects unresolved references in depth-first source order.
type MissingImports []MissingImport

func (m MissingImports) Error() string {
	var messages []string
	for _, missing := range m {
		messages = append(messages, fmt.Sprintf("cannot load unit '%s'", missing.Reference.Value))
	}
	return strings.Join(messages, ", ")
}

// LoadImports loads program imports for frontend analysis, retaining recoverable diagnostics.
func (r *UnitRegistry) LoadImports(imports []*ast.Identifier) error {
	start := len(r.registrationOrder)
	return r.finishLoad(start, r.loadImports(imports, nil, nil, true))
}

func (r *UnitRegistry) loadImports(imports []*ast.Identifier, paths []string, owner *Unit, forAnalysis bool) error {
	var missing MissingImports
	for _, ref := range imports {
		// Defer back edges until all interface declarations are available.
		if owner != nil && r.loading[ident.Normalize(ref.Value)] {
			continue
		}
		unit, err := r.loadUnit(ref.Value, paths, forAnalysis)
		if err == nil && !ident.Equal(unit.Name, ref.Value) {
			return &NameMismatch{Unit: unit, Requested: ref.Value}
		}
		var nested MissingImports
		switch {
		case err == nil:
			continue
		case errors.As(err, &nested):
			missing = append(missing, nested...)
		case errors.Is(err, errUnitNotFound):
			item := MissingImport{Reference: ref, FilePath: r.sourceFile}
			if owner != nil {
				item.UnitName = owner.Name
				item.FilePath = owner.FilePath
			}
			missing = append(missing, item)
		default:
			if owner != nil {
				return fmt.Errorf("failed to load dependency '%s' for unit '%s': %w", ref.Value, owner.Name, err)
			}
			return err
		}
	}
	if len(missing) > 0 {
		return missing
	}
	return nil
}

// UnregisterUnit removes a unit from the registry.
// This is primarily useful for testing or when reloading a unit.
func (r *UnitRegistry) UnregisterUnit(name string) {
	r.units.Delete(name)
	r.registrationOrder = slices.DeleteFunc(r.registrationOrder, func(key string) bool {
		return ident.Equal(key, name)
	})
}

// Clear removes all units from the registry.
// This is primarily useful for testing.
func (r *UnitRegistry) Clear() {
	r.units.Clear()
	r.registrationOrder = nil
	r.loading = make(map[string]bool)
}

// ListUnits returns a list of all registered unit names.
func (r *UnitRegistry) ListUnits() []string {
	names := make([]string, 0, r.units.Len())
	r.units.Range(func(_ string, unit *Unit) bool {
		names = append(names, unit.Name)
		return true
	})
	return names
}

// GetCache returns the unit registry's compilation cache
func (r *UnitRegistry) GetCache() *UnitCache {
	return r.cache
}

// InvalidateCache invalidates a specific unit in the cache
func (r *UnitRegistry) InvalidateCache(name string) {
	normalized := ident.Normalize(name)
	r.cache.Invalidate(normalized)
}

// ClearCache clears all entries from the compilation cache
func (r *UnitRegistry) ClearCache() {
	r.cache.Clear()
}

// ComputeInitializationOrder returns the order in which units should be initialized
// using topological sort (Kahn's algorithm). Units with no dependencies are initialized
// first, followed by units that depend on them. Units that become ready together
// are queued in reverse registration order, matching DWScript's uses precedence.
//
// Implementation edges within cycles do not constrain initialization.
// Returns an error if the remaining dependencies contain a cycle.
//
// Example:
//
//	If Unit B uses Unit A, and Unit C uses Unit B, the order will be: [A, B, C]
func (r *UnitRegistry) ComputeInitializationOrder() ([]string, error) {
	// LoadUnit visits uses clauses left to right, registering each dependency
	// before its importer. Walk backwards for both the initial queue and each
	// list of dependents so neither tie depends on Go map iteration.
	inDegree := make(map[string]int, len(r.registrationOrder))
	dependents := make(map[string][]string)
	queue := make([]string, 0, len(r.registrationOrder))
	for _, name := range slices.Backward(r.registrationOrder) {
		unit, _ := r.units.Get(name)
		key := ident.Normalize(name)
		deps := r.orderingDependencies(unit)
		inDegree[key] = len(deps)
		if len(deps) == 0 {
			queue = append(queue, key)
		}
		for _, dep := range deps {
			if !r.units.Has(dep) {
				return nil, fmt.Errorf("unit '%s' depends on '%s', which is not loaded", name, dep)
			}
			depKey := ident.Normalize(dep)
			dependents[depKey] = append(dependents[depKey], key)
		}
	}

	// Process units in topological order
	initOrder := make([]string, 0, r.units.Len())

	for len(queue) > 0 {
		// Remove a unit with no dependencies
		current := queue[0]
		queue = queue[1:]
		// Append the unit's actual name (with original case), not the normalized key
		if unit, exists := r.units.Get(current); exists {
			initOrder = append(initOrder, unit.Name)
		}

		// Reduce in-degree for all units that depend on current
		for _, dependent := range dependents[current] {
			inDegree[dependent]--
			if inDegree[dependent] == 0 {
				// This unit now has all its dependencies satisfied
				queue = append(queue, dependent)
			}
		}
	}

	// If we didn't process all units, there's a cycle
	if len(initOrder) != r.units.Len() {
		// Find a unit involved in the cycle for error reporting
		remaining := make([]string, 0)
		for _, unitName := range r.registrationOrder {
			if inDegree[ident.Normalize(unitName)] > 0 {
				remaining = append(remaining, unitName)
			}
		}
		return nil, fmt.Errorf("circular dependency detected among units: %s", strings.Join(remaining, ", "))
	}

	return initOrder, nil
}

// Seal keeps the resolved graph and discards all compiler services, including
// source readers, clock callbacks and the file-backed parse cache. Both the
// interpreter and lazy lowering must use exactly this set of dependencies.
func (r *UnitRegistry) Seal() {
	*r = UnitRegistry{
		units:             r.units,
		registrationOrder: r.registrationOrder,
		cache:             NewUnitCache(),
	}
}

// CloneForExecution shares analyzed ASTs while isolating runtime function tables.
// Each execution needs its own registry because importing unit implementations
// fills FunctionSymbols lazily. A nil registry yields an empty graph. Neither
// case allows new imports from the filesystem.
func (r *UnitRegistry) CloneForExecution() *UnitRegistry {
	clone := &UnitRegistry{units: ident.NewMap[*Unit](), cache: NewUnitCache()}
	if r == nil {
		return clone
	}
	clone.registrationOrder = slices.Clone(r.registrationOrder)
	r.units.Range(func(name string, unit *Unit) bool {
		executionUnit := *unit
		executionUnit.FunctionSymbols = ident.NewMap[[]*ast.FunctionDecl]()
		clone.units.Set(name, &executionUnit)
		return true
	})
	return clone
}
