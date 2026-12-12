package semantic

import (
	"errors"
	"fmt"
	"sort"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Symbol represents a symbol in the symbol table (variable or function)
type Symbol struct {
	// unitBody is the implementation selected for a unit routine.
	unitBody *ast.FunctionDecl
	// forwardDefaultSignature captures scalar default expressions in the original
	// declaration scope. It is immutable after successful forward registration.
	forwardDefaultSignature *types.FunctionType
	// EnumElement marks an enum constant; enum-typed variables leave it nil.
	EnumElement *ast.EnumElementBinding
	// lookupOnly marks type/unit identities whose existing APIs own value typing.
	lookupOnly bool
	// methodScopeMember identifies a synthesized member, rather than a lexical local.
	methodScopeMember bool
	isUnitName        bool
	Type              types.Type
	// ClassFieldOwner is set only on the synthesized bindings that make a class's
	// own fields visible by bare name inside a method body or a property
	// expression accessor. It names the declaring class, so a bare-name reference
	// can be attributed back to the field for unused-private-field tracking; a
	// local that shadows a field is an ordinary symbol and leaves it nil.
	ClassFieldOwner       *types.ClassType
	Value                 interface{}
	Name                  string
	DeprecationMessage    string
	Documentation         string
	Overloads             []*Symbol
	Usages                []token.Position
	DeclPosition          token.Position
	IsForward             bool
	HasOverloadDirective  bool
	IsOverloadSet         bool
	IsConst               bool
	isResourceString      bool
	IsDeprecated          bool
	ReadOnly              bool
	SuppressUnusedWarning bool
	// Written records that an assignment stored into this symbol. It backs the
	// "reference type passed as VAR, but never written to" hint; a read alone
	// leaves it false (see Usages for read-or-write tracking).
	Written bool
	// IsLoopVariable marks a `for` control variable. Writing to one is legal but
	// draws DWScript's `Assignment to FOR-Loop variable` warning, so the flag has
	// to survive until the body is analyzed; it is not the same as ReadOnly.
	IsLoopVariable bool
	// IsEnumTypeName marks the synthetic symbol an enum declaration registers under
	// its type name (so High(TEnum) and TEnum.Value resolve). A parameter or local
	// that shadows the type name is an ordinary value symbol and leaves it false.
	IsEnumTypeName bool
	// IsRecordTypeName identifies the declaration value in deferred source snapshots.
	IsRecordTypeName bool
}

// SymbolTable manages symbols and scopes during semantic analysis.
// Unlike the interpreter's symbol table, this one tracks compile-time
// type information for variables and functions.
type SymbolTable struct {
	// routineBoundary separates locals (including nested blocks) from captured names.
	routineBoundary bool
	// classMethodOwner marks the boundary between method locals and outer names.
	classMethodOwner   *types.ClassType
	classMethodStatic  bool
	declarations       declarationTable
	parameters         declarationTable
	internalParameters declarationTable
	sourceSnapshot     *declarationTable
	importedParents    []*SymbolTable
	outerBeforeImports bool
	// unitExport is set only on the public symbol table of a compiled unit.
	unitExport *unitExport
	// exportedTypes accompanies a unit interface scope when it is imported.
	exportedTypes  map[string]types.Type
	enumNamespaces map[*types.EnumType]map[string]*Symbol
	// Current scope's symbols (case-insensitive via ident.Map)
	symbols *ident.Map[*Symbol]

	// Parent scope (nil for global scope)
	outer *SymbolTable

	// children holds the nested scopes that were kept alive for post-analysis
	// inspection. It stays empty unless this scope is retained (see Retain):
	// the analyzer creates and discards many short-lived scopes, so scopes are
	// not linked to their parent by default.
	children []*SymbolTable

	// scopeName names the construct that owns this scope, such as the function
	// whose body it is. Nested scopes inherit it; it is empty for the global
	// scope.
	scopeName string

	// depth is the nesting level of this scope: 0 for the global scope, one
	// more than the enclosing scope otherwise.
	depth int

	// retain records that this scope, and every scope nested inside it,
	// survives analysis.
	retain bool
}

// ScopedSymbol pairs a symbol with the scope that declared it.
type ScopedSymbol struct {
	Symbol *Symbol
	// Scope names the construct owning the declaring scope (a function or a
	// lambda). It is empty for the global scope.
	Scope string
	// Depth is the nesting level of the declaring scope: 0 for the global scope.
	Depth int
}

// NewSymbolTable creates a new symbol table
func NewSymbolTable() *SymbolTable {
	return &SymbolTable{
		symbols:            ident.NewMap[*Symbol](),
		parameters:         declarationTable{ordered: true},
		internalParameters: declarationTable{ordered: true},
		outer:              nil,
	}
}

// NewEnclosedSymbolTable creates a new symbol table enclosed by an outer scope.
// The new scope sits one level deeper than its parent and inherits the parent's
// scope name. If the parent is retained, so is the child, and the child is
// linked into the parent's children.
func NewEnclosedSymbolTable(outer *SymbolTable) *SymbolTable {
	st := NewSymbolTable()
	st.outer = outer
	if outer != nil {
		st.depth = outer.depth + 1
		st.scopeName = outer.scopeName
		if outer.retain {
			st.retain = true
			outer.children = append(outer.children, st)
		}
	}
	return st
}

func newRoutineScope(outer *SymbolTable) *SymbolTable {
	st := NewEnclosedSymbolTable(outer)
	st.routineBoundary = true
	return st
}

// isRoutineLocal checks the resolved symbol's identity so that shadowing and
// deferred source snapshots use the same lookup rules as the loop header.
func (st *SymbolTable) isRoutineLocal(name string, sym *Symbol) bool {
	for scope := st; scope != nil; scope = scope.outer {
		if local, ok := scope.findLocal(name); ok {
			return local == sym
		}
		if scope.routineBoundary {
			return false
		}
	}
	return false
}

// Retain marks this scope, and every scope later nested inside it, as surviving
// analysis so that it can be inspected afterwards (for example by
// Program.Symbols). name identifies the owning construct and is inherited by
// nested scopes.
//
// Retention is opt-in rather than the default because the analyzer allocates
// throwaway scopes - a per-call scope for unit-qualified calls, for instance -
// that would otherwise accumulate for the lifetime of the analyzer.
func (st *SymbolTable) Retain(name string) {
	st.retain = true
	st.scopeName = name
}

// linkedToRetainedParent reports whether this scope is already reachable from
// its enclosing scope's children, which NewEnclosedSymbolTable arranges for
// every scope opened inside a retained one. Callers that enumerate retained
// scopes and recurse into Children use it to avoid visiting such a scope twice.
func (st *SymbolTable) linkedToRetainedParent() bool {
	if st.outer == nil || !st.outer.retain {
		return false
	}
	for _, child := range st.outer.children {
		if child == st {
			return true
		}
	}
	return false
}

// Depth returns the nesting level of this scope: 0 for the global scope.
func (st *SymbolTable) Depth() int {
	return st.depth
}

// ScopeName returns the name of the construct owning this scope, or "" when the
// scope is global or unnamed.
func (st *SymbolTable) ScopeName() string {
	return st.scopeName
}

// Children returns the retained scopes nested directly inside this one.
func (st *SymbolTable) Children() []*SymbolTable {
	return st.children
}

// LocalSymbols returns the symbols declared in this scope only, ordered by
// declaration position and then by name so that the result is deterministic.
func (st *SymbolTable) LocalSymbols() []ScopedSymbol {
	result := make([]ScopedSymbol, 0, st.symbols.Len())
	st.symbols.Range(func(_ string, sym *Symbol) bool {
		result = append(result, ScopedSymbol{Symbol: sym, Scope: st.scopeName, Depth: st.depth})
		return true
	})
	seen := make(map[*Symbol]bool, len(result))
	for _, entry := range result {
		seen[entry.Symbol] = true
	}
	for _, sym := range st.declarations.entries {
		if sym.EnumElement != nil && !seen[sym] {
			result = append(result, ScopedSymbol{Symbol: sym, Scope: st.scopeName, Depth: st.depth})
		}
	}
	sortScopedSymbols(result)
	return result
}

// AllSymbolsWithScope returns the symbols visible from this scope, walking the
// enclosing chain from the outermost scope inwards. Unlike AllSymbols it does
// not flatten the chain: every scope contributes its own symbols, each tagged
// with the depth and name of the scope that declared it, so a local that
// shadows an outer symbol appears alongside the symbol it shadows.
func (st *SymbolTable) AllSymbolsWithScope() []ScopedSymbol {
	var result []ScopedSymbol
	if st.outer != nil {
		result = st.outer.AllSymbolsWithScope()
	}
	for _, parent := range st.importedParents {
		result = append(result, parent.AllSymbolsWithScope()...)
	}
	return append(result, st.LocalSymbols()...)
}

// NestedSymbolsWithScope returns the symbols declared in this scope and,
// recursively, in every retained scope nested inside it. The enclosing chain is
// not included.
func (st *SymbolTable) NestedSymbolsWithScope() []ScopedSymbol {
	result := st.LocalSymbols()
	for _, child := range st.children {
		result = append(result, child.NestedSymbolsWithScope()...)
	}
	return result
}

// sortScopedSymbols orders symbols by declaration position, then by name.
func sortScopedSymbols(symbols []ScopedSymbol) {
	sort.SliceStable(symbols, func(i, j int) bool {
		a, b := symbols[i].Symbol, symbols[j].Symbol
		if a.DeclPosition.Line != b.DeclPosition.Line {
			return a.DeclPosition.Line < b.DeclPosition.Line
		}
		if a.DeclPosition.Column != b.DeclPosition.Column {
			return a.DeclPosition.Column < b.DeclPosition.Column
		}
		return a.Name < b.Name
	})
}

// Define defines a new variable symbol in the current scope
// DWScript is case-insensitive, handled by ident.Map
func (st *SymbolTable) Define(name string, typ types.Type, pos token.Position) {
	st.put(name, &Symbol{
		Name:         name, // Keep original case for error messages
		Type:         typ,
		ReadOnly:     false,
		IsConst:      false,
		DeclPosition: pos,
		Usages:       make([]token.Position, 0),
	})
}

// DefineEnumTypeName defines the symbol an enum declaration registers under its
// type name, marked so it is not mistaken for a value of that enum type.
func (st *SymbolTable) DefineEnumTypeName(name string, typ types.Type, pos token.Position) {
	st.Define(name, typ, pos)
	if sym, ok := st.symbols.Get(name); ok {
		sym.IsEnumTypeName = true
	}
}

// DefineClassField defines a synthesized binding that exposes a class field by
// bare name in the current scope, recording the declaring class on the symbol.
func (st *SymbolTable) DefineClassField(name string, typ types.Type, owner *types.ClassType) {
	st.put(name, &Symbol{
		Name:            name, // Keep original case for error messages
		Type:            typ,
		ClassFieldOwner: owner,
		DeclPosition:    token.Position{},
		Usages:          make([]token.Position, 0),
	})
}

// DefineReadOnly defines a new read-only variable symbol in the current scope
func (st *SymbolTable) DefineReadOnly(name string, typ types.Type, pos token.Position) {
	st.put(name, &Symbol{
		Name:                  name, // Keep original case for error messages
		Type:                  typ,
		ReadOnly:              true,
		IsConst:               false,
		DeclPosition:          pos,
		Usages:                make([]token.Position, 0),
		SuppressUnusedWarning: true,
	})
}

// DefineParameter defines a new parameter symbol in the current scope.
func (st *SymbolTable) DefineParameter(name string, typ types.Type, pos token.Position, readOnly bool) {
	sym := &Symbol{
		Name:                  name,
		Type:                  typ,
		ReadOnly:              readOnly,
		IsConst:               false,
		DeclPosition:          pos,
		Usages:                make([]token.Position, 0),
		SuppressUnusedWarning: true,
	}
	st.symbols.Set(name, sym)
	st.parameters.add(sym)
}

// DefineLoopVariable defines a new loop control variable that should not
// participate in unused-variable warnings.
func (st *SymbolTable) DefineLoopVariable(name string, typ types.Type, pos token.Position) {
	st.put(name, &Symbol{
		Name:                  name,
		Type:                  typ,
		ReadOnly:              false,
		IsConst:               false,
		DeclPosition:          pos,
		Usages:                make([]token.Position, 0),
		SuppressUnusedWarning: true,
		IsLoopVariable:        true,
	})
}

// DefineConst defines a new constant symbol in the current scope
func (st *SymbolTable) DefineConst(name string, typ types.Type, value interface{}, pos token.Position) *Symbol {
	sym := &Symbol{
		Name:                  name, // Keep original case for error messages
		Type:                  typ,
		ReadOnly:              true,
		IsConst:               true,
		Value:                 value,
		DeclPosition:          pos,
		Usages:                make([]token.Position, 0),
		SuppressUnusedWarning: true,
	}
	st.put(name, sym)
	return sym
}

// DefineFunction defines a new function symbol in the current scope
func (st *SymbolTable) DefineFunction(name string, funcType *types.FunctionType, pos token.Position) {
	st.put(name, &Symbol{
		Name:                  name, // Keep original case for error messages
		Type:                  funcType,
		ReadOnly:              false, // Functions are not assignable
		IsConst:               false,
		DeclPosition:          pos,
		Usages:                make([]token.Position, 0),
		SuppressUnusedWarning: true,
	})
}

// MarkDeprecated records a `deprecated` directive on an already-defined symbol.
// It is separate from DefineOverload because the directive belongs to the name,
// not to one signature: a forward declaration, its implementation and every
// overload share a single symbol, and a reference to the name is what upstream
// warns about.
func (st *SymbolTable) MarkDeprecated(name, message string) {
	sym, ok := st.symbols.Get(name)
	if !ok {
		if st.outer != nil {
			st.outer.MarkDeprecated(name, message)
		}
		return
	}
	sym.IsDeprecated = true
	if message != "" {
		sym.DeprecationMessage = message
	}
}

// hasReturnTypeConflict checks other local routines at the same scope level.
// Changing only the result cannot distinguish a call by its arguments.
func (st *SymbolTable) hasReturnTypeConflict(name string, signature *types.FunctionType) bool {
	existing, ok := st.symbols.Get(name)
	if !ok {
		return false
	}
	candidates := existing.Overloads
	if !existing.IsOverloadSet {
		candidates = []*Symbol{existing}
	}
	for _, candidate := range candidates {
		other, ok := candidate.Type.(*types.FunctionType)
		if ok && SignaturesEqual(other, signature) && !other.ReturnType.Equals(signature.ReturnType) {
			return true
		}
	}
	return false
}

// DefineOverload defines a new function overload or adds to an existing overload set.
// Returns error if function exists without overload directive, has duplicate signature,
// is ambiguous with default parameters, or forward declaration doesn't match implementation.
func (st *SymbolTable) DefineOverload(
	name string,
	funcType *types.FunctionType,
	hasOverloadDirective bool,
	isForward bool,
	pos token.Position,
) error {
	st.declarations.find(name)
	existing, exists := st.symbols.Get(name)

	if !exists {
		st.defineNewSymbol(name, funcType, hasOverloadDirective, isForward, pos)
		return nil
	}

	if err := st.ensureFunctionSymbol(name, existing); err != nil {
		return err
	}

	// An ordinary forward binds by name, including mismatching headers. A lone
	// explicit overload must select its signature before replacement clears the
	// pending forward; otherwise a genuinely new overload consumes that forward.
	if !existing.IsOverloadSet && existing.IsForward && !isForward {
		existingFunc, ok := existing.Type.(*types.FunctionType) // ensureFunctionSymbol checked this above
		if ok && (!existing.HasOverloadDirective || forwardSignaturesMatch(existingFunc, funcType)) {
			return st.replaceForwardWithImplementation(name, existing, funcType, hasOverloadDirective)
		}
	}

	if !existing.IsForward && isForward {
		return fmt.Errorf("forward declaration for '%s' must come before implementation", name)
	}

	if !existing.IsOverloadSet && existing.IsForward && isForward {
		if existingFunc, ok := existing.Type.(*types.FunctionType); ok &&
			SignaturesEqual(existingFunc, funcType) && existingFunc.ReturnType.Equals(funcType.ReturnType) {
			return errDuplicateForward()
		}
	}

	if err := st.validateOverloadDirectives(name, existing, hasOverloadDirective, isForward); err != nil {
		return err
	}

	// Check for duplicate signatures and resolve forward declarations in overload sets
	resolved, err := st.checkSignaturesAndResolveForward(name, existing, funcType, hasOverloadDirective, isForward)
	if err != nil {
		return err
	}
	if resolved {
		return nil
	}

	// A new member of an existing overload set (one that did not implement a
	// forward above) needs the directive. DWScript reports that before looking
	// at default-parameter ambiguity (fixture OverloadsFail/forwards).
	if err := requireOverloadDirective(name, existing, hasOverloadDirective, isForward); err != nil {
		return err
	}

	// Check for ambiguous overloads with default parameters
	if err := st.checkAmbiguousOverload(name, funcType, existing); err != nil {
		return err
	}

	return st.addOverloadToSet(name, existing, funcType, hasOverloadDirective, isForward, pos)
}

// forwardSignaturesMatch selects an explicitly overloaded forward using the
// existing parameter/mode and return criteria. An implementation can omit a
// declared default, but cannot add one. Names and default data remain unchecked.
func forwardSignaturesMatch(forward, implementation *types.FunctionType) bool {
	if !SignaturesEqual(forward, implementation) || !forward.ReturnType.Equals(implementation.ReturnType) {
		return false
	}
	for i := range implementation.Parameters {
		hasForward := i < len(forward.DefaultValues) && forward.DefaultValues[i] != nil
		hasImplementation := i < len(implementation.DefaultValues) && implementation.DefaultValues[i] != nil
		if hasImplementation && !hasForward {
			return false
		}
	}
	return true
}

func (st *SymbolTable) defineNewSymbol(name string, funcType *types.FunctionType, hasOverloadDirective, isForward bool, pos token.Position) {
	st.put(name, &Symbol{
		Name:                 name,
		Type:                 funcType,
		ReadOnly:             false,
		IsConst:              false,
		IsOverloadSet:        false, // Not an overload set yet
		Overloads:            nil,
		HasOverloadDirective: hasOverloadDirective,
		IsForward:            isForward, // Track if this is a forward declaration
		DeclPosition:         pos,
		Usages:               make([]token.Position, 0),
	})
}

func (st *SymbolTable) ensureFunctionSymbol(name string, existing *Symbol) error {
	if !existing.IsOverloadSet {
		if _, isFuncType := existing.Type.(*types.FunctionType); !isFuncType {
			return fmt.Errorf("'%s' is already declared as a non-function symbol", name)
		}
	}
	return nil
}

func (st *SymbolTable) replaceForwardWithImplementation(name string, existing *Symbol, funcType *types.FunctionType, hasOverloadDirective bool) error {
	// This is an implementation following a forward declaration
	existingFunc, ok := existing.Type.(*types.FunctionType)
	if !ok {
		return fmt.Errorf("symbol '%s' is not a function type", name)
	}

	// The implementation binds to the forward even when the headers disagree:
	// DWScript reports the mismatch, not a second "forward declared but not
	// implemented" (fixtures FailureScripts/declaration_mismatch1/2).
	existing.IsForward = false

	// Validate that signatures match (including default parameters)
	if !SignaturesEqual(existingFunc, funcType) {
		return fmt.Errorf("implementation signature for '%s' does not match forward declaration", name)
	}
	if !existingFunc.ReturnType.Equals(funcType.ReturnType) {
		return fmt.Errorf("implementation return type for '%s' does not match forward declaration", name)
	}
	if !existing.HasOverloadDirective && !defaultParametersMatch(existingFunc, funcType) {
		return fmt.Errorf("implementation signature for '%s' does not match forward declaration", name)
	}

	// Validate overload directive consistency
	// Forward can have 'overload' and implementation can omit it (DWScript allows this)
	// But if forward omits 'overload', implementation should too
	if !existing.HasOverloadDirective && hasOverloadDirective {
		return fmt.Errorf("implementation has 'overload' directive but forward declaration does not for '%s'", name)
	}
	// Note: We allow existing.HasOverloadDirective && !hasOverloadDirective (forward has overload, impl doesn't)

	// Replace forward declaration with implementation
	if !existing.HasOverloadDirective {
		existing.Type = funcType // Ordinary forwards retain their name-bound policy.
	}
	// Explicit overloads retain the original signature and declared defaults.
	return nil
}

func (st *SymbolTable) validateOverloadDirectives(name string, existing *Symbol, hasOverloadDirective, isForward bool) error {
	if isForward {
		// Current is a forward - check all existing overloads for directive consistency
		if existing.IsOverloadSet {
			for _, overload := range existing.Overloads {
				if overload.HasOverloadDirective && !hasOverloadDirective {
					firstFuncType, ok := existing.Overloads[0].Type.(*types.FunctionType)
					if !ok {
						return fmt.Errorf("expected function type for overload, but got %T", existing.Overloads[0].Type)
					}
					return errOverloadDirectiveMissing(getFunctionKind(firstFuncType), name)
				}
			}
		} else {
			// Second overload (both forwards) - both first and second must have directive (or neither, for now)
			if existing.HasOverloadDirective && !hasOverloadDirective {
				existingFuncType, ok := existing.Type.(*types.FunctionType)
				if !ok {
					return fmt.Errorf("expected function type for existing symbol '%s', but got %T", name, existing.Type)
				}
				return errOverloadDirectiveMissing(getFunctionKind(existingFuncType), name)
			}
			if !existing.HasOverloadDirective && hasOverloadDirective {
				// First one didn't have it, but second does - this is also an error
				// However, DWScript allows this in some cases, so we'll be lenient here
				// and just update the first one to mark it as part of an overload set
				existing.HasOverloadDirective = true
			}
		}
		return nil
	}

	// Current is an implementation
	if !existing.IsOverloadSet {
		// Not an overload set yet - check if first has directive but second doesn't
		if existing.HasOverloadDirective && !hasOverloadDirective {
			existingFuncType, ok := existing.Type.(*types.FunctionType)
			if !ok {
				return fmt.Errorf("expected function type for existing symbol '%s', but got %T", name, existing.Type)
			}
			return errOverloadDirectiveMissing(getFunctionKind(existingFuncType), name)
		}
		if !existing.HasOverloadDirective && hasOverloadDirective {
			// First one didn't have it, but second does
			existing.HasOverloadDirective = true
		}
	}
	// For existing.IsOverloadSet case, we check directive requirement in addOverloadToSet
	// because we need to know if it matches a forward first (which is checked in checkSignaturesAndResolveForward)

	return nil
}

func (st *SymbolTable) checkSignaturesAndResolveForward(
	name string,
	existing *Symbol,
	funcType *types.FunctionType,
	hasOverloadDirective, isForward bool,
) (bool, error) {
	if existing.IsOverloadSet {
		for i, overload := range existing.Overloads {
			existingFunc, ok := overload.Type.(*types.FunctionType)
			if !ok {
				// This should ideally not happen if 'overload' is indeed part of an overload set
				return false, fmt.Errorf("expected function type for overload in set, but got %T", overload.Type)
			}
			if SignaturesEqual(existingFunc, funcType) {
				if existingFunc.ReturnType.Equals(funcType.ReturnType) {
					hasDefaults1 := hasDefaultParameters(existingFunc)
					hasDefaults2 := hasDefaultParameters(funcType)

					// Forward + implementation pair: check if default parameters match
					if overload.IsForward && !isForward {
						if overload.HasOverloadDirective && !forwardSignaturesMatch(existingFunc, funcType) ||
							!overload.HasOverloadDirective && !defaultParametersMatch(existingFunc, funcType) {
							continue
						}
						// Forward can have 'overload'; implementation can omit it
						if !overload.HasOverloadDirective && hasOverloadDirective {
							return false, fmt.Errorf("implementation has 'overload' directive but forward declaration does not for '%s'", name)
						}
						existing.Overloads[i].IsForward = false
						if !overload.HasOverloadDirective {
							existing.Overloads[i].Type = funcType
						}
						return true, nil
					}

					// Check for duplicate forwards
					if overload.IsForward && isForward {
						return false, errDuplicateForward()
					}

					if hasDefaults1 && !hasDefaults2 {
						return false, errMethodAlreadyExists(name)
					} else if !hasDefaults1 && hasDefaults2 {
						continue
					} else if defaultParametersMatch(existingFunc, funcType) {
						return false, errMethodAlreadyExists(name)
					} else {
						continue
					}
				}
				// The declaration pass diagnoses return-only differences before registration.
			}
		}
	} else {
		// Check if new signature is different from existing
		existingFunc, ok := existing.Type.(*types.FunctionType)
		if !ok {
			// This should ideally not happen if 'existing' is indeed a function symbol
			return false, fmt.Errorf("expected function type for existing symbol, but got %T", existing.Type)
		}
		if SignaturesEqual(existingFunc, funcType) {
			if existingFunc.ReturnType.Equals(funcType.ReturnType) {
				hasDefaults1 := hasDefaultParameters(existingFunc)
				hasDefaults2 := hasDefaultParameters(funcType)

				if (hasDefaults1 && !hasDefaults2) || defaultParametersMatch(existingFunc, funcType) {
					// ReadProcDecl checks ordinary names at the identifier. An
					// overload instead reaches the body redefinition check.
					if !existing.HasOverloadDirective {
						return false, &scriptDiagnostic{
							msg:       fmt.Sprintf(`Name "%s" already exists`, name),
							anchor:    anchorRoutineName,
							checkBody: true,
						}
					}
					return false, errMethodAlreadyExists(name)
				}
			}
		}
	}
	return false, nil
}

// requireOverloadDirective rejects an implementation joining an existing
// overload set without the "overload" directive. The sentence names the kind
// of the set's first overload.
func requireOverloadDirective(name string, existing *Symbol, hasOverloadDirective, isForward bool) error {
	if !existing.IsOverloadSet || isForward || hasOverloadDirective {
		return nil
	}
	firstFuncType, ok := existing.Overloads[0].Type.(*types.FunctionType)
	if !ok {
		return fmt.Errorf("expected function type for first overload in set, but got %T", existing.Overloads[0].Type)
	}
	return errOverloadDirectiveMissing(getFunctionKind(firstFuncType), name)
}

func (st *SymbolTable) addOverloadToSet(name string, existing *Symbol, funcType *types.FunctionType, hasOverloadDirective, isForward bool, pos token.Position) error {
	if existing.IsOverloadSet {
		// Add to existing overload set
		existing.Overloads = append(existing.Overloads, &Symbol{
			Name:                 name,
			Type:                 funcType,
			ReadOnly:             false,
			IsConst:              false,
			IsOverloadSet:        false,
			Overloads:            nil,
			HasOverloadDirective: hasOverloadDirective,
			IsForward:            isForward,
			DeclPosition:         pos,
			Usages:               make([]token.Position, 0),
		})
	} else {
		// Convert to overload set
		firstOverload := &Symbol{
			forwardDefaultSignature: existing.forwardDefaultSignature,
			unitBody:                existing.unitBody,
			Name:                    existing.Name,
			Type:                    existing.Type,
			ReadOnly:                false,
			IsConst:                 false,
			IsOverloadSet:           false,
			Overloads:               nil,
			HasOverloadDirective:    existing.HasOverloadDirective,
			IsForward:               existing.IsForward,
			DeclPosition:            existing.DeclPosition,
			Usages:                  existing.Usages,
			Documentation:           existing.Documentation,
			IsDeprecated:            existing.IsDeprecated,
			DeprecationMessage:      existing.DeprecationMessage,
		}
		secondOverload := &Symbol{
			Name:                 name,
			Type:                 funcType,
			ReadOnly:             false,
			IsConst:              false,
			IsOverloadSet:        false,
			Overloads:            nil,
			HasOverloadDirective: hasOverloadDirective,
			IsForward:            isForward,
			DeclPosition:         pos,
			Usages:               make([]token.Position, 0),
		}
		// The map retains its overload-set API; the source table retains each
		// actual routine declaration. Implementing a forward never reaches here.
		for i, entry := range st.declarations.entries {
			if entry == existing {
				st.declarations.entries[i] = firstOverload
			}
		}
		existing.IsOverloadSet = true
		existing.Overloads = []*Symbol{firstOverload, secondOverload}
		existing.Type = nil
	}
	if pos.Line > 0 {
		st.declarations.add(existing.Overloads[len(existing.Overloads)-1])
	}
	return nil
}

// getFunctionKind returns "procedure" or "function" based on return type
func getFunctionKind(funcType *types.FunctionType) string {
	if funcType.ReturnType == types.VOID {
		return "procedure"
	}
	return "function"
}

// checkAmbiguousOverload checks if a new overload would be ambiguous with existing overloads,
// especially with default parameters.
func (st *SymbolTable) checkAmbiguousOverload(name string, newSig *types.FunctionType, existing *Symbol) error {
	// Get all existing signatures
	var existingSigs []*types.FunctionType
	if existing.IsOverloadSet {
		for _, overload := range existing.Overloads {
			funcType, ok := overload.Type.(*types.FunctionType)
			if !ok {
				// This indicates an internal inconsistency, should not happen
				return fmt.Errorf("expected function type for overload, but got %T", overload.Type)
			}
			existingSigs = append(existingSigs, funcType)
		}
	} else {
		funcType, ok := existing.Type.(*types.FunctionType)
		if !ok {
			// This indicates an internal inconsistency, should not happen
			return fmt.Errorf("expected function type for existing symbol, but got %T", existing.Type)
		}
		existingSigs = []*types.FunctionType{funcType}
	}

	// Check if the new signature could be ambiguous with any existing signature
	// due to default parameters
	for _, existingSig := range existingSigs {
		if isAmbiguous(newSig, existingSig) {
			return errOverloadAmbiguous(name)
		}
	}

	return nil
}

// isAmbiguous checks whether default parameters let two signatures match
// the same argument list. Return-only conflicts are diagnosed separately,
// keeping both declarations available for duplicate and forward checks.
func isAmbiguous(sig1, sig2 *types.FunctionType) bool {
	if SignaturesEqual(sig1, sig2) && !sig1.ReturnType.Equals(sig2.ReturnType) {
		return false
	}

	// Get the parameter counts and minimum required counts
	params1 := len(sig1.Parameters)
	params2 := len(sig2.Parameters)

	// Count required parameters (non-default) for each signature
	required1 := params1
	required2 := params2

	if sig1.DefaultValues != nil {
		for i := len(sig1.DefaultValues) - 1; i >= 0; i-- {
			if sig1.DefaultValues[i] != nil {
				required1 = i
			} else {
				break
			}
		}
	}

	if sig2.DefaultValues != nil {
		for i := len(sig2.DefaultValues) - 1; i >= 0; i-- {
			if sig2.DefaultValues[i] != nil {
				required2 = i
			} else {
				break
			}
		}
	}

	// Check if there's an overlap in the number of arguments that both could accept
	minArgs1 := required1
	maxArgs1 := params1
	minArgs2 := required2
	maxArgs2 := params2

	// For each possible argument count, check if both signatures could match
	for argCount := 0; argCount <= max(maxArgs1, maxArgs2); argCount++ {
		// Check if both signatures accept this argument count
		canAccept1 := argCount >= minArgs1 && argCount <= maxArgs1
		canAccept2 := argCount >= minArgs2 && argCount <= maxArgs2

		if canAccept1 && canAccept2 {
			// Both signatures accept this number of arguments
			// Check if the parameter types and modifiers are compatible
			allMatch := true
			for i := 0; i < argCount; i++ {
				if i < params1 && i < params2 {
					// Compare the types
					if !sig1.Parameters[i].Equals(sig2.Parameters[i]) {
						allMatch = false
						break
					}
					// Also check parameter modifiers - different modifiers make signatures distinct
					if i < len(sig1.VarParams) && i < len(sig2.VarParams) {
						if sig1.VarParams[i] != sig2.VarParams[i] {
							allMatch = false
							break
						}
					}
					if i < len(sig1.ConstParams) && i < len(sig2.ConstParams) {
						if sig1.ConstParams[i] != sig2.ConstParams[i] {
							allMatch = false
							break
						}
					}
					if i < len(sig1.LazyParams) && i < len(sig2.LazyParams) {
						if sig1.LazyParams[i] != sig2.LazyParams[i] {
							allMatch = false
							break
						}
					}
				}
			}

			if allMatch {
				// This argument count would match both signatures - ambiguous!
				return true
			}
		}
	}

	return false
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// GetOverloadSet retrieves all overloads for a function name.
// Returns slice of all overload symbols, single-element slice for non-overloaded functions, or nil.
func (st *SymbolTable) GetOverloadSet(name string) []*Symbol {
	sym, ok := st.Resolve(name)
	if !ok {
		return nil
	}
	if sym.IsOverloadSet {
		return sym.Overloads
	}
	return []*Symbol{sym}
}

// Resolve looks up a symbol by name in the current and outer scopes (case-insensitive).
func (st *SymbolTable) Resolve(name string) (*Symbol, bool) {
	return st.resolveIdentity(name, false)
}

// resolveIdentity can include source type/unit identities for namespace checks.
// The implementation table prefers its own interface's locals, then imports,
// then the interface's remaining parents; builtin ancestors are not locals.
func (st *SymbolTable) resolveIdentity(name string, includeTypes bool) (*Symbol, bool) {
	find := (*SymbolTable).findLocal
	if includeTypes {
		find = (*SymbolTable).findLocalIdentity
	}
	if sym, ok := find(st, name); ok {
		if st.outerBeforeImports && sym.unitBody != nil {
			return st.implementationRoutine(name, sym, includeTypes), true
		}
		return sym, true
	}
	if st.outerBeforeImports && st.outer != nil {
		if sym, ok := find(st.outer, name); ok {
			return sym, true
		}
	}
	if imported := st.resolveImports(name, includeTypes); imported != nil {
		return imported, true
	}
	if st.outer != nil {
		return st.outer.resolveIdentity(name, includeTypes)
	}
	return nil, false
}

// A later private routine remains callable from a deferred body unless an
// import already supplied that name when the body was read.
func (st *SymbolTable) implementationRoutine(name string, local *Symbol, includeTypes bool) *Symbol {
	if st.sourceSnapshot != nil {
		if _, declared := st.sourceSnapshot.find(name); !declared {
			if imported := st.resolveImports(name, includeTypes); imported != nil {
				return imported
			}
		}
	}
	if st.outer != nil && local.HasOverloadDirective {
		if public, ok := st.outer.findLocal(name); ok && public.HasOverloadDirective {
			return combineUnitOverloads(local, public)
		}
	}
	return local
}

// resolveImports combines consecutive overload declarations in import precedence order.
func (st *SymbolTable) resolveImports(name string, includeTypes bool) *Symbol {
	var imported *Symbol
	for _, parent := range st.importedParents {
		if sym, ok := parent.resolveIdentity(name, includeTypes); ok {
			if !sym.HasOverloadDirective {
				if imported == nil {
					return sym
				}
				break
			}
			imported = combineUnitOverloads(imported, sym)
		}
	}
	return imported
}

// IsDeclaredInCurrentScope checks if a symbol is declared in the current scope (case-insensitive).
func (st *SymbolTable) IsDeclaredInCurrentScope(name string) bool {
	_, ok := st.findLocal(name)
	return ok
}

// PushScope creates a new nested scope (managed by Analyzer).
func (st *SymbolTable) PushScope() {}

// PopScope returns to the parent scope (managed by Analyzer).
func (st *SymbolTable) PopScope() {}

// AllSymbols returns all symbols in the current and outer scopes (keys normalized).
func (st *SymbolTable) AllSymbols() map[string]*Symbol {
	result := make(map[string]*Symbol)
	if st.outer != nil {
		for name, sym := range st.outer.AllSymbols() {
			result[name] = sym
		}
	}
	for i := len(st.importedParents) - 1; i >= 0; i-- {
		parent := st.importedParents[i]
		for name, sym := range parent.AllSymbols() {
			result[name] = sym
		}
	}
	if st.outerBeforeImports && st.outer != nil {
		for name, sym := range st.outer.AllSymbols() {
			result[name] = sym
		}
	}
	st.symbols.Range(func(name string, sym *Symbol) bool {
		result[ident.Normalize(name)] = sym
		return true
	})
	// Flatten names only after canonical lookup, retaining overload wrappers.
	for name := range result {
		if sym, ok := st.Resolve(name); ok {
			result[name] = sym
		} else {
			delete(result, name)
		}
	}
	return result
}

// RecordUsage records a usage of a symbol at the given position (for LSP find-references).
func (st *SymbolTable) RecordUsage(name string, pos token.Position) {
	sym, ok := st.Resolve(name)
	if ok {
		sym.Usages = append(sym.Usages, pos)
		return
	}
}

// FindDefinition finds the definition of a symbol by name (case-insensitive).
func (st *SymbolTable) FindDefinition(name string) (*Symbol, token.Position, bool) {
	sym, ok := st.Resolve(name)
	if ok {
		return sym, sym.DeclPosition, true
	}
	return nil, token.Position{}, false
}

// FindReferences returns all usage positions for a given symbol name (case-insensitive).
func (st *SymbolTable) FindReferences(name string) []token.Position {
	sym, ok := st.Resolve(name)
	if ok {
		refs := make([]token.Position, len(sym.Usages))
		copy(refs, sym.Usages)
		return refs
	}
	return nil
}

// UnusedSymbols returns all declared but unused symbols in the current scope.
func (st *SymbolTable) UnusedSymbols() []*Symbol {
	var unused []*Symbol
	st.symbols.Range(func(name string, sym *Symbol) bool {
		if len(sym.Usages) == 0 {
			if sym.IsOverloadSet {
				anyUsed := false
				for _, overload := range sym.Overloads {
					if len(overload.Usages) > 0 {
						anyUsed = true
						break
					}
				}
				if !anyUsed {
					unused = append(unused, sym)
				}
			} else {
				unused = append(unused, sym)
			}
		}
		return true
	})
	return unused
}

// hasDefaultParameters checks if a function signature has any default parameters
func hasDefaultParameters(sig *types.FunctionType) bool {
	if sig.DefaultValues == nil {
		return false
	}
	for _, defaultVal := range sig.DefaultValues {
		if defaultVal != nil {
			return true
		}
	}
	return false
}

// defaultParametersMatch compares symmetric default presence for ordinary forward
// binding and the existing duplicate-signature policy.
func defaultParametersMatch(sig1, sig2 *types.FunctionType) bool {
	if len(sig1.Parameters) != len(sig2.Parameters) {
		return false
	}
	for i := 0; i < len(sig1.Parameters); i++ {
		has1 := i < len(sig1.DefaultValues) && sig1.DefaultValues[i] != nil
		has2 := i < len(sig2.DefaultValues) && sig2.DefaultValues[i] != nil
		if has1 != has2 {
			return false
		}
	}
	return true
}

// resolveForwards marks every routine of this scope as implemented.
func (st *SymbolTable) resolveForwards() {
	st.symbols.Range(func(_ string, sym *Symbol) bool {
		sym.IsForward = false
		for _, overload := range sym.Overloads {
			overload.IsForward = false
		}
		return true
	})
}

// UnimplementedForwards returns the routines declared `forward` in this scope
// (not in outer scopes) that never received an implementation, in the order
// DWScript reports them: by name, case-insensitively, and among the overloads
// of one name the latest declaration first.
func (st *SymbolTable) UnimplementedForwards() []*Symbol {
	var forwards []*Symbol
	st.symbols.Range(func(_ string, sym *Symbol) bool {
		if sym.IsOverloadSet {
			for _, overload := range sym.Overloads {
				if overload.IsForward {
					forwards = append(forwards, overload)
				}
			}
		} else if sym.IsForward {
			forwards = append(forwards, sym)
		}
		return true
	})
	sortForwards(forwards)
	return forwards
}

// resolveForwardAt marks the routine name declared at pos as implemented.
func (st *SymbolTable) resolveForwardAt(name string, pos token.Position) {
	sym, ok := st.symbols.Get(name)
	if !ok {
		return
	}
	if sym.DeclPosition == pos {
		sym.IsForward = false
	}
	for _, overload := range sym.Overloads {
		if overload.DeclPosition == pos {
			overload.IsForward = false
		}
	}
}

// sortForwards orders unimplemented forwards as DWScript reports them: by
// name, case-insensitively, and among the overloads of one name the latest
// declaration first.
func sortForwards(forwards []*Symbol) {
	sort.SliceStable(forwards, func(i, j int) bool {
		ni, nj := ident.Normalize(forwards[i].Name), ident.Normalize(forwards[j].Name)
		if ni != nj {
			return ni < nj
		}
		pi, pj := forwards[i].DeclPosition, forwards[j].DeclPosition
		if pi.Line != pj.Line {
			return pi.Line > pj.Line
		}
		return pi.Column > pj.Column
	})
}

// diagnosticAnchor names the part of a routine declaration DWScript reports a
// declaration diagnostic at.
type diagnosticAnchor int

const (
	// anchorDecl is the declaration's first token (`procedure`/`function`).
	anchorDecl diagnosticAnchor = iota
	anchorRoutineName
	// anchorHeaderEnd is ast.FunctionDecl.HeaderEndPos.
	anchorHeaderEnd
	// anchorForward is the `forward` directive.
	anchorForward
)

// scriptDiagnostic is an error whose text is a DWScript diagnostic sentence,
// reproduced verbatim (including its leading capital) because scripts and the
// fixture suites observe it.
type scriptDiagnostic struct {
	msg       string
	anchor    diagnosticAnchor
	stop      bool
	checkBody bool // The header failed, but the resolved parameters still scope its body.
}

func (d *scriptDiagnostic) Error() string { return d.msg }

// declarationAnchor returns where err must be reported for a routine
// declaration; errors that are not script diagnostics use anchorDecl.
func declarationAnchor(err error) diagnosticAnchor {
	var d *scriptDiagnostic
	if errors.As(err, &d) {
		return d.anchor
	}
	return anchorDecl
}

// declarationStopsCompilation identifies declaration branches that abandon
// compilation, independently of their diagnostic sentence.
func declarationStopsCompilation(err error) bool {
	var d *scriptDiagnostic
	return errors.As(err, &d) && d.stop
}

// errMethodAlreadyExists reports a redeclaration with an identical signature.
func errMethodAlreadyExists(name string) error {
	return &scriptDiagnostic{
		msg:       fmt.Sprintf("There is already a method with name \"%s\"", name),
		anchor:    anchorHeaderEnd,
		checkBody: true,
	}
}

// errDuplicateForward reports a second forward declaration of one signature.
func errDuplicateForward() error {
	return &scriptDiagnostic{
		msg:    "There is already a forward declaration of this function",
		anchor: anchorForward,
		stop:   true,
	}
}

// errOverloadDirectiveMissing reports an overload that lacks the "overload"
// directive; kind is "procedure" or "function" (of the first overload).
func errOverloadDirectiveMissing(kind, name string) error {
	return &scriptDiagnostic{checkBody: true, msg: fmt.Sprintf("Overloaded %s \"%s\" must be marked with the \"overload\" directive", kind, name)}
}

// errOverloadAmbiguous reports an overload whose default parameters make it
// indistinguishable from an earlier one.
func errOverloadAmbiguous(name string) error {
	return &scriptDiagnostic{msg: fmt.Sprintf("Overload of \"%s\" will be ambiguous with a previously declared version", name)}
}
