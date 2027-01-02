package semantic

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// warnUnitNameFileMismatch emits DWScript's warning when the declared unit
// name does not match the source file's base name.
func (a *Analyzer) warnUnitNameFileMismatch(unit *ast.UnitDeclaration) {
	if unit == nil || unit.Name == nil || a.sourceFile == "" || a.parseHadErrors {
		return
	}
	base := filepath.Base(a.sourceFile)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	if !ident.Equal(unit.Name.Value, base) {
		a.addWarning("Unit name does not match file name [line: %d, column: %d]",
			unit.Name.Token.Pos.Line, unit.Name.Token.Pos.Column)
	}
}

// AnalyzeUnit performs semantic analysis on a unit declaration without dependencies.
// For units with uses clauses, use AnalyzeUnitWithDependencies instead.
// It validates that:
//  1. Each interface routine requiring a body has exactly one matching implementation
//  2. Implementation signatures match interface signatures exactly
//  3. Types are valid and consistent
//
// The analyzed unit's exported symbols are added to the analyzer's symbol table.
func (a *Analyzer) AnalyzeUnit(unit *ast.UnitDeclaration) error {
	return a.AnalyzeUnitWithDependencies(unit, nil)
}

// AnalyzeUnitWithDependencies performs semantic analysis on a unit declaration with dependency resolution.
// The availableUnits map provides symbol tables for units that can be imported via uses clauses.
// Keys are unit names (case-insensitive).
//
// It validates that:
//  1. Uses clauses can be resolved (all imported units exist)
//  2. Imported symbols don't conflict
//  3. Each interface routine requiring a body has exactly one matching implementation
//  4. Implementation signatures match interface signatures exactly
//  5. Types are valid and consistent
//
// The analyzed unit's exported symbols (and imported symbols) are added to the analyzer's symbol table.
func (a *Analyzer) AnalyzeUnitWithDependencies(unit *ast.UnitDeclaration, availableUnits map[string]*SymbolTable) error {
	finish, err := a.prepareUnit(unit, availableUnits, false)
	if err != nil {
		return err
	}
	return finish()
}

// PrepareUnit publishes an imported interface and returns its implementation pass.
// The caller may add peer interfaces to availableUnits before calling finish.
// Host types are published alongside the unit's own declarations and are
// visible only to programs importing its interface.
// CompleteUnitMembers settles missing bodies once the importing program ends.
func (a *Analyzer) PrepareUnit(unit *ast.UnitDeclaration, availableUnits map[string]*SymbolTable, hostTypes ...types.Type) (finish func() error, err error) {
	if a.hostCalls != nil {
		a.hostCalls.unitReferences = make(map[*ast.Identifier]*types.FunctionType)
	}
	return a.prepareUnit(unit, availableUnits, true, hostTypes...)
}

func (a *Analyzer) prepareUnit(unit *ast.UnitDeclaration, availableUnits map[string]*SymbolTable, importedUnit bool, hostTypes ...types.Type) (finish func() error, err error) {
	if unit == nil {
		return nil, fmt.Errorf("cannot analyze nil unit")
	}
	defer a.recoverCompileStop(&err)

	a.warnUnitNameFileMismatch(unit)
	previousInUnit := a.inUnitDecl
	a.inUnitDecl = true
	defer func() { a.inUnitDecl = previousInUnit }()

	normalizedUnits := make(map[string]*SymbolTable, len(availableUnits))
	for name, symbols := range availableUnits {
		normalizedUnits[ident.Normalize(name)] = symbols
		a.availableUnitSymbols[ident.Normalize(name)] = symbols
	}
	imported := make(map[string]string)
	publicSection := unit.InterfaceSection
	implementationSection := unit.ImplementationSection
	// The parser places section-less declarations in an implicit implementation
	// block. These declarations are public, including their executable bodies.
	// A leading uses clause has its own synthetic interface block; explicit
	// implementation sections remain private even without an interface section.
	if (publicSection == nil || publicSection.Token.Type == token.USES) &&
		implementationSection != nil && implementationSection.Token.Type != token.IMPLEMENTATION {
		// The synthetic leading uses block precedes section-less declarations.
		if err := a.importUnitUses(publicSection, normalizedUnits, imported); err != nil {
			return nil, err
		}
		publicSection = implementationSection
		implementationSection = nil
	}

	// An enclosed scope separates the public API from builtins and dependencies.
	a.symbols = NewEnclosedSymbolTable(a.symbols)
	exports := a.symbols
	exports.unitExport = &unitExport{
		name: unit.Name.Value, deprecated: unit.IsDeprecated, deprecatedMessage: unit.DeprecatedMessage,
	}
	beforeTypes := a.typeRegistry.AllTypes()
	for _, typ := range hostTypes {
		a.registerTypeWithPos(typ.String(), typ, unit.Name.Pos())
	}
	interfaceFunctions := make(map[string][]*ast.FunctionDecl)
	var bodies []*ast.FunctionDecl
	bodyInsertions := make(map[*ast.FunctionDecl]*diagnosticInsertion)
	bodyLookups := make(map[*ast.FunctionDecl]sourceScopeSnapshot)
	recordBody := func(decl *ast.FunctionDecl) {
		bodies = append(bodies, decl)
		bodyInsertions[decl] = a.newDiagnosticInsertion()
		bodyLookups[decl] = a.captureSourceScope(a.symbols)
	}
	if err := a.analyzeUnitPublicSection(publicSection, normalizedUnits, imported, interfaceFunctions, recordBody); err != nil {
		return nil, err
	}
	a.publishUnitSymbols(unit, exports, beforeTypes)
	a.privateUnitBoundary = len(a.pendingPrivateTypes)
	a.unitForwardBoundary = len(a.forwardMethodOrder)

	return func() (err error) {
		defer a.recoverCompileStop(&err)
		a.inUnitDecl = true
		defer func() { a.inUnitDecl = previousInUnit }()
		for name, symbols := range availableUnits {
			key := ident.Normalize(name)
			normalizedUnits[key] = symbols
			a.availableUnitSymbols[key] = symbols
		}
		// Private declarations and implementation-only imports never become exports.
		a.symbols = NewEnclosedSymbolTable(exports)
		a.symbols.outerBeforeImports = true
		previous := a.interfaceUses
		a.interfaceUses = explicitUnitUses(publicSection)
		defer func() { a.interfaceUses = previous }()
		implemented := make(map[*ast.FunctionDecl]bool)
		if err := a.analyzeUnitImplementationSection(implementationSection, normalizedUnits, imported, interfaceFunctions, implemented, recordBody); err != nil {
			return err
		}
		a.analyzeUnitRoutineBodies(bodies, bodyInsertions, bodyLookups)
		// Interface implementations were matched above rather than through
		// DefineOverload, so settle their forward state here; what remains
		// forward was never implemented.
		for decl := range implemented {
			exports.resolveForwardAt(decl.Name.Value, decl.Name.Token.Pos)
		}
		a.analyzeUnitLifecycleSections(unit)
		// The importer may still encounter a compiler stop. Preserve the
		// declared routines before settling their exported forward flags.
		if importedUnit {
			a.unitRoutineForwards = unimplementedForwards(exports, a.symbols)
		} else {
			a.reportUnimplementedForwards(exports, a.symbols)
		}
		// The importing program must not report them again.
		exports.resolveForwards()
		if a.hasActualErrors() {
			return &AnalysisError{Errors: a.errors}
		}
		return nil
	}, nil
}

// CompleteUnitMembers settles the unit after the main script has been read.
// The frontend merges each unit's dictionary hints before checking bodies,
// preserving the unit's source identity in both groups.
func (a *Analyzer) CompleteUnitMembers(end token.Position) []*SemanticError {
	start := len(a.structuredErrors)
	a.reportPrivateMemberHints(end)
	a.validateForwardMethods()
	if !a.compileStopped() {
		a.reportRoutineForwards(a.unitRoutineForwards)
	}
	a.unitRoutineForwards = nil
	return a.structuredErrors[start:]
}

// analyzeUnitPublicSection registers public declarations in source order and
// records executable bodies at their declaration insertion points.
func (a *Analyzer) analyzeUnitPublicSection(
	publicSection *ast.BlockStatement,
	normalizedUnits map[string]*SymbolTable,
	imported map[string]string,
	interfaceFunctions map[string][]*ast.FunctionDecl,
	recordBody func(*ast.FunctionDecl),
) error {
	if publicSection != nil {
		for _, stmt := range publicSection.Statements {
			if a.stopped {
				break
			}
			if uses, ok := stmt.(*ast.UsesClause); ok {
				if err := a.importUnitUses(&ast.BlockStatement{Statements: []ast.Statement{uses}}, normalizedUnits, imported); err != nil {
					return err
				}
				continue
			}
			if decl, ok := stmt.(*ast.FunctionDecl); ok && decl.ClassName == nil {
				if decl.Name == nil {
					a.addError("function declaration missing name")
					continue
				}
				// Recover here so bodies registered before this signature still
				// run at their source-order diagnostic insertion points.
				if a.analyzeUntilStop(func() { a.registerRoutineHeader(decl, publicSection.Token.Type == token.INTERFACE) }) {
					break
				}
				name := ident.Normalize(decl.Name.Value)
				interfaceFunctions[name] = append(interfaceFunctions[name], decl)
				// A peer implementation can be checked before this unit's
				// implementation in a cycle. Keep the selected signature's
				// identity until we can link it to the matching body.
				a.bindUnitBody(a.symbols, decl, decl)
				if decl.Body != nil {
					recordBody(decl)
				}
			} else {
				a.analyzeTopLevelStatement(stmt)
				a.bindUnitStorage(stmt)
			}
		}
	}
	return nil
}

// bindUnitStorage names the declaring unit as soon as a public variable or
// constant exists. Accessor expressions, default arguments and field
// initializers in the same interface run later, in an importer's scope.
func (a *Analyzer) bindUnitStorage(stmt ast.Statement) {
	var names []*ast.Identifier
	switch decl := stmt.(type) {
	case *ast.VarDeclStatement:
		names = decl.Names
	case *ast.ConstDecl:
		names = []*ast.Identifier{decl.Name}
	}
	for _, name := range names {
		if name == nil {
			continue
		}
		if symbol, found := a.symbols.symbols.Get(name.Value); found {
			symbol.storageUnit = a.symbols.unitExport.name
		}
	}
}

func (a *Analyzer) publishUnitSymbols(unit *ast.UnitDeclaration, exports *SymbolTable, beforeTypes map[string]types.Type) {
	exports.exportedTypes = make(map[string]types.Type)
	for name, typ := range a.typeRegistry.AllTypes() {
		// A partial continuation reuses the imported class descriptor. Publish
		// it only when this interface declares its own part of the class.
		if class, ok := typ.(*types.ClassType); ok && class.IsPartial {
			if local, found := exports.declarations.find(name); found && local.Type == class {
				exports.exportedTypes[name] = class
				continue
			}
		}
		if descriptor, ok := a.typeRegistry.ResolveDescriptor(name); ok && descriptor.importedFrom == "" {
			if _, existed := beforeTypes[name]; !existed {
				exports.exportedTypes[name] = typ
			}
		}
	}
	publicSymbols := NewSymbolTable()
	publicSymbols.unitExport = exports.unitExport
	publicSymbols.localOperators = exports.localOperators
	// Keep declaration order and export each local helper once, even when
	// indexed under both its named target and its underlying type.
	seen := make(map[*types.HelperType]bool)
	for _, helper := range a.helperOrder {
		if helper.Decl == nil || seen[helper] {
			continue
		}
		// Function helpers have a synthetic owner and no ordinary name
		// in the symbol table. Export only this unit's declarations.
		_, function := helper.Decl.(*ast.FunctionDecl)
		local, ok := exports.symbols.Get(helper.Name)
		if function && a.helperImports[helper] == "" || ok && local.Type == helper {
			publicSymbols.unitExport.helpers = append(publicSymbols.unitExport.helpers, helper)
			seen[helper] = true
		}
	}
	if unit.IsNamespace && unit.InterfaceSection != nil {
		for _, stmt := range unit.InterfaceSection.Statements {
			if uses, ok := stmt.(*ast.UsesClause); ok {
				for _, ref := range uses.Units {
					if dep := a.GetUnitSymbols(ref.Value); dep != nil && dep.unitExport != nil {
						publicSymbols.unitExport.reexports = append(publicSymbols.unitExport.reexports, dep)
					}
				}
			}
		}
	}
	publicSymbols.exportedTypes = exports.exportedTypes
	publicSymbols.declarations = exports.declarations.snapshot()
	publicSymbols.enumNamespaces = exports.enumNamespaces
	exports.symbols.Range(func(name string, symbol *Symbol) bool {
		if _, routine := symbol.Type.(*types.FunctionType); !routine && !symbol.IsOverloadSet && !symbol.lookupOnly && symbol.EnumElement == nil {
			symbol.storageUnit = unit.Name.Value
		}
		publicSymbols.symbols.Set(name, symbol)
		return true
	})
	key := ident.Normalize(unit.Name.Value)
	a.unitSymbols[key] = publicSymbols
	// A nested specialization emitted in a caller may depend on a template
	// the caller does not directly import. Share only the resolved constraints.
	if a.unitConstraints != nil && len(exports.unitExport.constraints) > 0 {
		a.unitConstraints[key] = exports.unitExport.constraints
	}
}

// analyzeUnitImplementationSection matches implementations before recording
// their bodies, preserving the public/private source scopes and stop boundary.
func (a *Analyzer) analyzeUnitImplementationSection(
	implementationSection *ast.BlockStatement,
	normalizedUnits map[string]*SymbolTable,
	imported map[string]string,
	interfaceFunctions map[string][]*ast.FunctionDecl,
	implemented map[*ast.FunctionDecl]bool,
	recordBody func(*ast.FunctionDecl),
) error {
	if implementationSection != nil {
		for _, stmt := range implementationSection.Statements {
			if a.stopped {
				break
			}
			if uses, ok := stmt.(*ast.UsesClause); ok {
				if err := a.importUnitUses(&ast.BlockStatement{Statements: []ast.Statement{uses}}, normalizedUnits, imported); err != nil {
					return err
				}
				continue
			}
			decl, ok := stmt.(*ast.FunctionDecl)
			if !ok || decl.ClassName != nil {
				a.analyzeTopLevelStatement(stmt)
				continue
			}
			if decl.Name == nil {
				a.addError("function implementation missing name")
				continue
			}
			candidates := interfaceFunctions[ident.Normalize(decl.Name.Value)]
			var checkBody bool
			if a.analyzeUntilStop(func() { checkBody = a.bindUnitImplementation(decl, candidates, implemented) }) {
				break
			}
			if checkBody {
				recordBody(decl)
			}
		}
	}
	return nil
}

// bindUnitImplementation tries the public overloads before registering a
// private routine. It reports whether to check the body, even if a duplicate
// declaration prevented it from being bound.
func (a *Analyzer) bindUnitImplementation(decl *ast.FunctionDecl, candidates []*ast.FunctionDecl, implemented map[*ast.FunctionDecl]bool) bool {
	if len(candidates) != 0 && candidates[0].IsOverload && !decl.IsForward {
		header, rejected := a.unitOverloadHeader(decl, candidates)
		if rejected {
			// Check the rejected body, leaving the public forwards untouched.
			return decl.Body != nil
		}
		if header != nil {
			return a.completeUnitHeader(header, decl, implemented)
		}
		candidates = nil // New private overload.
	}
	// Matching a public signature bypasses registerRoutineHeader. Check
	// implementation defaults here, before any body or later imports.
	if len(candidates) != 0 {
		for _, param := range decl.Parameters {
			if typ, err := a.unitSignatureType(param.Type); err == nil {
				a.analyzeParameterDeclaration(param, typ)
			}
		}
	}
	var mismatch error
	for i, candidate := range candidates {
		if err := a.validateFunctionSignatureMatch(candidate, decl); err != nil {
			if i == 0 {
				mismatch = err
			}
			continue
		}
		return a.completeUnitHeader(candidate, decl, implemented)
	}
	if len(candidates) > 0 && (!decl.IsOverload || !candidates[0].IsOverload) {
		a.addStructuredError(NewGenericError(decl.Name.Pos(), fmt.Sprintf(
			"implementation of '%s' doesn't match interface: %v", decl.Name.Value, mismatch)))
		return false
	}
	a.registerRoutineHeader(decl, false)
	a.bindUnitBody(a.symbols, decl, decl)
	return true
}

func (a *Analyzer) completeUnitHeader(candidate, decl *ast.FunctionDecl, implemented map[*ast.FunctionDecl]bool) bool {
	// EXPORT is only unexpected while the header still awaits its body; after
	// that the routine is a duplicate and is reported as one below.
	if decl.IsExport && candidate.IsForward && !candidate.IsExternal && !implemented[candidate] {
		a.addPunctuationStop(decl.ExportPos, "BEGIN expected")
	}
	if decl.IsForward && !decl.IsExternal {
		a.rejectUnitForward(decl, candidate, implemented[candidate])
		return false
	}
	if implemented[candidate] {
		// Keep the first binding and check the duplicate body in source order.
		if candidate.IsOverload {
			a.addStructuredError(NewGenericError(decl.HeaderEndPos, errMethodAlreadyExists(decl.Name.Value).Error()))
		} else {
			a.addStructuredError(NewGenericError(decl.Name.Pos(), fmt.Sprintf(`Name "%s" already exists`, decl.Name.Value)))
		}
		return decl.Body != nil
	}
	signature := a.bindUnitBody(a.symbols.outer, candidate, decl)
	if signature != nil {
		a.checkImplementationDefaults(decl, signature)
	}
	if signature != nil && requiredParamCount(signature) < len(decl.Parameters) {
		// The interface supplies the defaults. The body still refers to
		// its own parameter names, which may differ from the interface.
		bound := *signature
		bound.ParamNames = make([]string, len(decl.Parameters))
		for i, param := range decl.Parameters {
			bound.ParamNames[i] = param.Name.Value
		}
		a.semanticInfo.SetResolvedType(decl, &bound)
	}
	a.semanticInfo.SetUnitRoutine(candidate.Name, decl)
	implemented[candidate] = true
	return true
}

// unitOverloadHeader compares the implementation in its own scope with the
// already resolved public headers. Importing the unit must produce the same
// selection as reading the declarations in a single program.
func (a *Analyzer) unitOverloadHeader(decl *ast.FunctionDecl, headers []*ast.FunctionDecl) (header *ast.FunctionDecl, rejected bool) {
	sig := a.routineSignature(decl)
	if sig == nil {
		return nil, true
	}
	exports, name := a.symbols.outer, decl.Name.Value
	if match := exports.matchingForward(name, sig, a.defaultConstants); match != nil {
		for _, candidate := range headers {
			if candidate.Name.Pos() == match.DeclPosition {
				return candidate, false
			}
		}
	}
	existing, found := exports.symbols.Get(name)
	if !found {
		return nil, false
	}
	var err error
	switch {
	case !decl.IsOverload:
		err = exports.validateOverloadDirectives(name, existing, false, false)
		if err == nil {
			err = requireOverloadDirective(name, existing, false, false)
		}
	case exports.hasReturnTypeConflict(name, sig):
		err = errOverloadAmbiguous(name)
	default:
		err = exports.checkAmbiguousOverload(name, sig, existing)
	}
	if err != nil {
		a.addStructuredError(NewGenericError(decl.Pos(), err.Error()))
	}
	return nil, err != nil
}

// rejectUnitForward mirrors DefineOverload without changing the public symbols.
// An overload set checks directives before checking for another forward.
func (a *Analyzer) rejectUnitForward(decl, candidate *ast.FunctionDecl, implemented bool) {
	exports := a.symbols.outer
	name := decl.Name.Value
	existing, found := exports.symbols.Get(name)
	overloaded := found && existing.IsOverloadSet
	if overloaded {
		if err := exports.validateOverloadDirectives(name, existing, decl.IsOverload, true); err != nil {
			a.addStructuredError(NewGenericError(decl.Pos(), err.Error()))
			return
		}
	}
	if candidate.IsForward && !implemented {
		a.addPunctuationStop(decl.ForwardPos, errDuplicateForward().Error())
	}
	if overloaded {
		a.addStructuredError(NewGenericError(decl.HeaderEndPos, errMethodAlreadyExists(name).Error()))
	} else {
		a.addStructuredError(NewGenericError(decl.Pos(), errForwardAfterImplementation(name).Error()))
	}
}

func (a *Analyzer) analyzeUnitRoutineBodies(
	bodies []*ast.FunctionDecl,
	bodyInsertions map[*ast.FunctionDecl]*diagnosticInsertion,
	bodyLookups map[*ast.FunctionDecl]sourceScopeSnapshot,
) {
	for _, decl := range bodies {
		if decl.Body == nil {
			continue
		}
		// Unit bodies are deferred too. Restore their diagnostics at the
		// declaration so a later compiler stop cannot hide an earlier body
		// error, and an earlier body stop cuts off later declaration errors.
		a.analyzeAtDiagnosticInsertion(bodyInsertions[decl], func() {
			restore := bodyLookups[decl].activate()
			defer restore()
			funcType, err := a.buildFunctionType(decl)
			if err != nil {
				a.addError("invalid function signature for '%s': %v", decl.Name.Value, err)
				return
			}
			returnType := funcType.ReturnType
			if returnType == nil {
				returnType = types.VOID
			}
			a.analyzeFunctionBody(decl, funcType.Parameters, returnType)
		})
	}
}

func (a *Analyzer) analyzeUnitLifecycleSections(unit *ast.UnitDeclaration) {
	for _, section := range []*ast.BlockStatement{unit.InitSection, unit.FinalSection} {
		if section != nil {
			for _, stmt := range section.Statements {
				if a.stopped || a.analyzeTopLevelStatement(stmt) {
					break
				}
			}
		}
	}
}

// ResolveQualifiedSymbol resolves a qualified symbol reference like "UnitName.SymbolName".
// Returns the symbol if found, or an error if the unit or symbol doesn't exist.
//
// This enables disambiguation when multiple units export symbols with the same name:
//
//	Math.Add(1, 2)     // Use Add from Math unit
//	Strings.Add(a, b)  // Use Add from Strings unit
func (a *Analyzer) ResolveQualifiedSymbol(unitName, symbolName string) (*Symbol, error) {
	// Normalize unit name for case-insensitive lookup
	normalizedUnitName := ident.Normalize(unitName)

	// Source expression callers check the active unit namespace first. This
	// public inspection API may also inspect a provided, not-yet-used unit.
	// Look up the unit's symbol table
	unitSymbols, found := a.unitSymbols[normalizedUnitName]
	if !found {
		unitSymbols, found = a.availableUnitSymbols[normalizedUnitName]
	}
	if !found {
		return nil, fmt.Errorf("unit '%s' not found or not imported", unitName)
	}

	// Look up the symbol within that unit (case-insensitive via ident.Map)
	symbol, found := unitSymbols.Resolve(symbolName)
	if !found {
		return nil, fmt.Errorf("symbol '%s' not found in unit '%s'", symbolName, unitName)
	}

	return symbol, nil
}

// buildFunctionType constructs a FunctionType from a function declaration.
// It resolves parameter types and the return type.
func (a *Analyzer) buildFunctionType(decl *ast.FunctionDecl) (*types.FunctionType, error) {
	funcType := &types.FunctionType{
		Parameters: make([]types.Type, 0),
	}

	// Resolve parameter types
	for _, param := range decl.Parameters {
		if param.Type == nil {
			return nil, fmt.Errorf("parameter '%s' missing type", param.Name.Value)
		}

		paramType, err := a.unitSignatureType(param.Type)
		if err != nil {
			return nil, fmt.Errorf("unknown type '%s' for parameter '%s': %v", getTypeExpressionName(param.Type), param.Name.Value, err)
		}

		funcType.Parameters = append(funcType.Parameters, paramType)
	}

	// Resolve return type
	if decl.ReturnType != nil {
		returnType, err := a.unitSignatureType(decl.ReturnType)
		if err != nil {
			return nil, fmt.Errorf("unknown return type '%s': %v", getTypeExpressionName(decl.ReturnType), err)
		}
		funcType.ReturnType = returnType
	}

	return funcType, nil
}

// unitSignatureType resolves an implementation annotation in its declaration
// scope once, even when testing several overloads and later checking the body.
func (a *Analyzer) unitSignatureType(expr ast.TypeExpression) (types.Type, error) {
	if resolved := a.semanticInfo.GetResolvedType(expr); resolved != nil {
		return resolved, nil
	}
	return a.resolveTypeExpression(expr)
}

func unitParameterMode(param *ast.Parameter) string {
	switch {
	case param.ByRef:
		return "var"
	case param.IsConst:
		return "const"
	case param.IsLazy:
		return "lazy"
	default:
		return "value"
	}
}

// validateFunctionSignatureMatch uses the types recorded in the public scope.
// Implementation-only imports must not change the meaning of the interface.
func (a *Analyzer) validateFunctionSignatureMatch(header, body *ast.FunctionDecl) error {
	if len(header.Parameters) != len(body.Parameters) {
		return fmt.Errorf("parameter count mismatch: interface has %d, implementation has %d",
			len(header.Parameters), len(body.Parameters))
	}

	for i, param := range header.Parameters {
		impl := body.Parameters[i]
		actual, err := a.unitSignatureType(impl.Type)
		if err != nil {
			return err
		}
		if !types.OperatorTypesEqual(a.semanticInfo.GetResolvedType(param.Type), actual) {
			return fmt.Errorf("parameter %d type mismatch: interface has '%s', implementation has '%s'",
				i+1, getTypeExpressionName(param.Type), getTypeExpressionName(impl.Type))
		}
		if want, got := unitParameterMode(param), unitParameterMode(impl); want != got {
			return fmt.Errorf("parameter %d mode mismatch: interface has '%s', implementation has '%s'", i+1, want, got)
		}
	}

	if (header.ReturnType == nil) != (body.ReturnType == nil) {
		return fmt.Errorf("return type mismatch: one has return type, the other doesn't")
	}
	if body.ReturnType != nil {
		actual, err := a.unitSignatureType(body.ReturnType)
		if err != nil {
			return err
		}
		if !types.OperatorTypesEqual(a.semanticInfo.GetResolvedType(header.ReturnType), actual) {
			return fmt.Errorf("return type mismatch: interface has '%s', implementation has '%s'",
				getTypeExpressionName(header.ReturnType), getTypeExpressionName(body.ReturnType))
		}
	}
	return nil
}
