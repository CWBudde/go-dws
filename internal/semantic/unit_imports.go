package semantic

import (
	"fmt"
	"maps"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

var implicitUnitNames = []string{"System", "Internal", "Default"}

// IsImplicitUnit reports whether the analyzer already provides this unit
// when no file of that name exists.
func IsImplicitUnit(name string) bool {
	return ident.Contains(implicitUnitNames, name)
}

// explicitUnitUses collects only references actually written in the interface.
// An implicit unit entry alone does not count as a prior declaration.
func explicitUnitUses(section *ast.BlockStatement) map[string]bool {
	if section == nil {
		return nil
	}
	names := make(map[string]bool)
	for _, stmt := range section.Statements {
		if uses, ok := stmt.(*ast.UsesClause); ok {
			for _, ref := range uses.Units {
				names[ident.Normalize(ref.Value)] = true
			}
		}
	}
	return names
}

// ReadUses looks up the interface symbol case-insensitively, then checks
// the exact spelling within this one list (TSimpleStringList.IndexOf).
func (a *Analyzer) hintRepeatedUse(ref *ast.Identifier, seen map[string]bool) {
	pos := ref.Pos()
	if a.interfaceUses[ident.Normalize(ref.Value)] {
		a.addHintAt(pos, `Unit "%s" already declared in interface section [line: %d, column: %d]`, ref.Value, pos.Line, pos.Column)
	}
	if seen[ref.Value] {
		a.addHintAt(pos, `Unit "%s" redeclared [line: %d, column: %d]`, ref.Value, pos.Line, pos.Column)
	}
	seen[ref.Value] = true
}

// unitExport retains public dependencies in uses order for namespace units.
type unitExport struct {
	// Bind constraints in the interface without making its imports public.
	constraints       map[ast.GenericConstraint]types.Type
	name              string
	deprecatedMessage string
	reexports         []*SymbolTable
	helpers           []*types.HelperType
	operators         map[*types.OperatorSignature]ast.OverloadBinding
	deprecated        bool
}

func (a *Analyzer) warnDeprecatedUnit(ref *ast.Identifier, symbols *SymbolTable) {
	if u := symbols.unitExport; u != nil && u.deprecated {
		a.warnDeprecated(u.name, u.deprecatedMessage, ref.Pos())
	}
}

// SetSemanticInfo shares the compilation's metadata across unit analyzers.
func (a *Analyzer) SetSemanticInfo(info *ast.SemanticInfo) { a.semanticInfo = info }

// GetUnitSymbols returns only the public declarations of an analyzed unit.
func (a *Analyzer) GetUnitSymbols(name string) *SymbolTable {
	return a.unitSymbols[ident.Normalize(name)]
}

// ProvideUnitSymbols makes analyzed unit metadata available for a later uses
// clause without making its symbols or types visible in the source scope.
func (a *Analyzer) ProvideUnitSymbols(name string, symbols *SymbolTable) error {
	if symbols == nil {
		return fmt.Errorf("unit '%s' has no analyzed symbols", name)
	}
	a.availableUnitSymbols[ident.Normalize(name)] = symbols
	return nil
}

func (a *Analyzer) activateSourceUnit(ref *ast.Identifier) {
	name := ref.Value
	a.symbols.registerUnitEntry(name)
	if symbols, ok := a.availableUnitSymbols[ident.Normalize(name)]; ok {
		a.warnDeprecatedUnit(ref, symbols)
		if err := a.ImportUnitSymbols(name, symbols); err != nil {
			a.addError("%v", err)
		}
	}
}

// ImportUnitSymbols makes a unit's exported declarations available to a program.
func (a *Analyzer) ImportUnitSymbols(name string, symbols *SymbolTable) error {
	if symbols == nil {
		return fmt.Errorf("unit '%s' has no analyzed symbols", name)
	}
	return a.importUnitTree(name, symbols, make(map[*SymbolTable]bool))
}

// Visit shared dependencies once when namespaces form a diamond.
func (a *Analyzer) importUnitTree(name string, symbols *SymbolTable, seen map[*SymbolTable]bool) error {
	if seen[symbols] {
		return nil
	}
	seen[symbols] = true
	if u := symbols.unitExport; u != nil {
		for _, dep := range u.reexports {
			depName := dep.unitExport.name
			a.symbols.registerUnitEntry(depName)
			if err := a.importUnitTree(depName, dep, seen); err != nil {
				return err
			}
		}
	}
	a.unitSymbols[ident.Normalize(name)] = symbols
	// Imported declarations remain in their own lookup table: their names must
	// not perturb the program's local duplicate search.
	// Repeated uses repositions a parent rather than duplicating it.
	parents := []*SymbolTable{symbols}
	for _, parent := range a.symbols.importedParents {
		if parent != symbols {
			parents = append(parents, parent)
		}
	}
	a.symbols.importedParents = parents
	unitKey := ident.Normalize(name)
	if u := symbols.unitExport; u != nil && !a.typeRegistry.activeImports[unitKey] {
		if len(u.operators) != 0 {
			if a.operatorBindings == nil {
				a.operatorBindings = make(map[*types.OperatorSignature]ast.OverloadBinding)
			}
			maps.Copy(a.operatorBindings, u.operators)
		}
		for _, helper := range u.helpers {
			if a.helperImports == nil {
				a.helperImports = make(map[*types.HelperType]string)
			}
			a.helperImports[helper] = unitKey
			switch decl := helper.Decl.(type) {
			case *ast.HelperDecl:
				a.registerDeclaredHelper(helper, decl)
			case *ast.FunctionDecl:
				a.registerHelper(ident.Normalize(helper.TargetType.String()), helper)
			}
		}
	}
	a.typeRegistry.activeImports[unitKey] = true
	for enumType, elements := range symbols.enumNamespaces {
		a.enumElements[enumType] = elements
	}
	for typeName, typ := range symbols.exportedTypes {
		for _, importedName := range []string{typeName, name + "." + typeName} {
			if existing, ok := a.typeRegistry.Resolve(importedName); ok {
				if existing == typ {
					continue
				}
				if importedName == typeName && a.pageRedeclaration(typeName, existing, typ) {
					continue
				}
			}
			if err := a.typeRegistry.registerImported(importedName, typ, name); err != nil {
				return err
			}
		}
	}

	return nil
}

// A page can redeclare an external imported from a unit. Keep the local
// shell and also expose the unit-qualified declaration.
func (a *Analyzer) pageRedeclaration(name string, existing, imported types.Type) bool {
	if !a.filterScript || !a.predeclaredClassTypes[ident.Normalize(name)] {
		return false
	}
	local, localClass := existing.(*types.ClassType)
	foreign, foreignClass := imported.(*types.ClassType)
	return localClass && local.IsExternal && foreignClass && foreign.IsExternal
}

func (a *Analyzer) importUnitUses(section *ast.BlockStatement, available map[string]*SymbolTable, imported map[string]string) error {
	if section == nil {
		return nil
	}
	for _, stmt := range section.Statements {
		uses, ok := stmt.(*ast.UsesClause)
		if !ok {
			continue
		}
		seen := make(map[string]bool)
		for _, name := range uses.Units {
			a.hintRepeatedUse(name, seen)
			symbols, ok := available[ident.Normalize(name.Value)]
			if !ok && IsImplicitUnit(name.Value) {
				continue
			}
			if !ok {
				return fmt.Errorf("unit '%s' not found (required by uses clause)", name.Value)
			}
			if err := checkImportConflicts(name, symbols, available, imported); err != nil {
				return err
			}
			a.warnDeprecatedUnit(name, symbols)
			a.symbols.registerUnitEntry(name.Value)
			if err := a.ImportUnitSymbols(name.Value, symbols); err != nil {
				return err
			}
		}
	}
	return nil
}

func checkImportConflicts(name *ast.Identifier, symbols *SymbolTable, available map[string]*SymbolTable, imported map[string]string) error {
	var conflict error
	symbols.symbols.Range(func(key string, symbol *Symbol) bool {
		key = ident.Normalize(key)
		if previous, exists := imported[key]; exists && !ident.Equal(previous, name.Value) {
			previousSymbol, _ := available[ident.Normalize(previous)].symbols.Get(key)
			if symbol.HasOverloadDirective && previousSymbol != nil && previousSymbol.HasOverloadDirective {
				return true
			}
			if symbol.EnumElement != nil && previousSymbol != nil && previousSymbol.EnumElement != nil {
				imported[key] = name.Value
				return true
			}
			conflict = fmt.Errorf("symbol conflict: '%s' is exported by both '%s' and '%s'", symbol.Name, previous, name.Value)
			return false
		}
		imported[key] = name.Value
		return true
	})
	return conflict
}

// importedUnitNamespace recognizes an active unit only when the receiver's
// selected lexical identity is that namespace, not a parameter/local/type.
func (a *Analyzer) importedUnitNamespace(name string) (*SymbolTable, bool) {
	unit, active := a.unitSymbols[ident.Normalize(name)]
	if !active {
		return nil, false
	}
	if sym, found := a.symbols.resolveIdentity(name, true); found && !sym.isUnitName {
		return nil, false
	}
	return unit, true
}

// exportedClass resolves a public class through its owning unit's interface.
func (st *SymbolTable) exportedClass(name string) *types.ClassType {
	if class, ok := st.exportedType(name).(*types.ClassType); ok {
		return class
	}
	return nil
}

func (st *SymbolTable) exportedType(name string) types.Type {
	if st == nil {
		return nil
	}
	for key, typ := range st.exportedTypes {
		if ident.Equal(name, key) {
			return typ
		}
	}
	return nil
}

// bindUnitBody links the signature in the declaration scope to its body. Return
// the defaults captured for this exact overload in the public scope.
func (a *Analyzer) bindUnitBody(st *SymbolTable, header, body *ast.FunctionDecl) *types.FunctionType {
	sym, ok := st.symbols.Get(header.Name.Value)
	if !ok {
		return nil
	}
	for _, candidate := range unitCandidates(sym) {
		if candidate.DeclPosition == header.Name.Pos() {
			candidate.unitBody = body
			if sig, ok := candidate.Type.(*types.FunctionType); ok {
				bindExternalName(sig, body)
				if body.IsExternal && a.hostUnit != "" {
					sig.ExternalUnit = a.hostUnit
					a.semanticInfo.SetResolvedType(body, sig)
					// The public header captured defaults before it knew which
					// external implementation would supply the body.
					if defaults := candidate.forwardDefaultSignature; defaults != nil {
						defaults.ExternalUnit, defaults.ExternalName = sig.ExternalUnit, sig.ExternalName
					}
				}
			}
			return candidate.forwardDefaultSignature
		}
	}
	return nil
}

func unitCandidates(sym *Symbol) []*Symbol {
	if sym.IsOverloadSet {
		return sym.Overloads
	}
	return []*Symbol{sym}
}

// combineUnitOverloads creates a lookup view. Neither source table is mutated.
func combineUnitOverloads(first, next *Symbol) *Symbol {
	if first == nil {
		return next
	}
	candidates := append([]*Symbol(nil), unitCandidates(first)...)
	candidates = append(candidates, unitCandidates(next)...)
	return &Symbol{Name: first.Name, HasOverloadDirective: true, IsOverloadSet: true, Overloads: candidates}
}
