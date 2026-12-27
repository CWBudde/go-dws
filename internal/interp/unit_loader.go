package interp

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/genericname"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// LoadUnit loads a DWScript unit by name, using the interpreter's unit registry.
// The unit file is searched in the provided search paths (or registry's default paths if nil).
// After loading, the unit's interface symbols are processed but not yet imported into the
// current environment - use ImportUnitSymbols() to make them available.
//
// This function:
//  1. Delegates to the unit registry to find and parse the unit file
//  2. Checks for circular dependencies
//  3. Recursively loads any units that this unit depends on (via uses clauses)
//  4. Returns the loaded unit or an error
//
// The unit is cached in the registry, so subsequent LoadUnit calls for the same
// unit name return the cached instance.
//
// Example:
//
//	unit, err := interp.LoadUnit("MathUtils", []string{"./lib"})
//	if err != nil {
//	    // Handle error
//	}
//	// Unit is loaded but symbols not imported yet
//	err = interp.ImportUnitSymbols(unit)
//	// Now MathUtils functions are available
func (i *Interpreter) LoadUnit(name string, searchPaths []string) (*units.Unit, error) {
	// Ensure unit registry is initialized
	if i.unitRegistry() == nil {
		return nil, fmt.Errorf("unit registry not initialized - call SetUnitRegistry first")
	}

	// Delegate to the registry to handle file search, parsing, and dependency loading
	unit, err := i.unitRegistry().LoadUnit(name, searchPaths)
	if err != nil {
		return nil, fmt.Errorf("failed to load unit '%s': %w", name, err)
	}

	// Track that this unit has been loaded (for initialization/finalization order)
	i.trackLoadedUnit(name)

	return unit, nil
}

// SetUnitRegistry sets the unit registry for this interpreter.
// The registry manages loaded units and handles dependency resolution.
// This must be called before LoadUnit can be used.
//
// Example:
//
//	registry := units.NewUnitRegistry([]string{"./lib", "./units"})
//	interp.SetUnitRegistry(registry)
func (i *Interpreter) SetUnitRegistry(registry *units.UnitRegistry) {
	i.engineState.UnitRegistry = registry
}

// SetSource sets the source code and filename for enhanced error messages.
// Allows runtime errors to display source code snippets.
func (i *Interpreter) SetSource(source, filename string) {
	i.engineState.SourceCode = source
	i.engineState.SourceFile = filename
}

// GetUnitRegistry returns the interpreter's unit registry.
// Returns nil if no registry has been set.
func (i *Interpreter) GetUnitRegistry() *units.UnitRegistry {
	return i.unitRegistry()
}

// trackLoadedUnit records that a unit has been loaded.
// This maintains the load order for proper initialization/finalization sequencing.
func (i *Interpreter) trackLoadedUnit(name string) {
	// Check if already tracked (avoid duplicates)
	for _, loaded := range i.loadedUnits() {
		if loaded == name {
			return
		}
	}
	i.addLoadedUnit(name)
}

// IsUnitLoaded checks if a unit has been loaded by name.
// The check is case-insensitive (as DWScript is case-insensitive).
func (i *Interpreter) IsUnitLoaded(name string) bool {
	if i.unitRegistry() == nil {
		return false
	}
	_, exists := i.unitRegistry().GetUnit(name)
	return exists
}

// ListLoadedUnits returns the names of all loaded units in load order.
func (i *Interpreter) ListLoadedUnits() []string {
	loadedUnits := i.loadedUnits()
	result := make([]string, len(loadedUnits))
	copy(result, loadedUnits)
	return result
}

// InitializeUnits executes initialization blocks for all loaded units in dependency order.
// Units with no dependencies are initialized first, followed by units that depend on them.
// Each unit is initialized exactly once, even if this method is called multiple times.
//
// This should be called after all units are loaded but before the main program executes.
//
// Returns an error if:
//   - A circular dependency is detected
//   - A unit's initialization block encounters a runtime error
//   - A dependency is missing
//
// Example initialization order:
//
//	If Unit C uses Unit B, and Unit B uses Unit A:
//	  1. Unit A initialized
//	  2. Unit B initialized
//	  3. Unit C initialized
func (i *Interpreter) InitializeUnits() error {
	if i.unitRegistry() == nil {
		// No units to initialize
		return nil
	}

	// Compute the initialization order using topological sort
	order, err := i.unitRegistry().ComputeInitializationOrder()
	if err != nil {
		return fmt.Errorf("failed to compute initialization order: %w", err)
	}

	// Initialize each unit in dependency order
	for _, unitName := range order {
		// Skip if already initialized
		if i.initializedUnits()[unitName] {
			continue
		}

		// Get the unit from the registry
		unit, exists := i.unitRegistry().GetUnit(unitName)
		if !exists {
			return fmt.Errorf("unit '%s' not found in registry", unitName)
		}

		// Execute the initialization section if it exists
		if unit.InitializationSection != nil {
			// Evaluate the initialization block
			i.typeSystem.RegisterNodeUnit(unit.InitializationSection, unit.Name)
			result := i.Eval(unit.InitializationSection)

			// Check if initialization raised an exception
			if i.exceptionValue() != nil {
				return fmt.Errorf("exception in initialization of unit '%s': %v", unitName, i.exceptionValue())
			}

			// Check for errors (though Eval typically returns error values, not Go errors)
			if errVal, ok := result.(*ErrorValue); ok {
				return fmt.Errorf("error initializing unit '%s': %s", unitName, errVal.Message)
			}
		}

		// Mark as initialized
		i.initializedUnits()[unitName] = true
	}

	return nil
}

// FinalizeUnits executes finalization blocks for all loaded units in reverse dependency order.
// Units are finalized in the opposite order of initialization (LIFO - Last In, First Out).
// This ensures that units are cleaned up in the reverse order they were set up.
//
// This should be called at program exit, after the main program has finished executing.
//
// Errors during finalization are collected but do not stop the finalization process.
// All units will attempt to finalize even if earlier units encounter errors.
//
// Returns the first error encountered during finalization, or nil if all succeeded.
//
// Example finalization order:
//
//	If initialization order was [A, B, C], finalization order is [C, B, A]
func (i *Interpreter) FinalizeUnits() (finalErr error) {
	defer i.suspendOutputException()()
	defer func() {
		if err := i.ctx.ReleaseProgramBindings(); err != nil && finalErr == nil {
			finalErr = err
		}
	}()
	if i.unitRegistry() == nil {
		// No units to finalize
		return nil
	}

	// Get initialization order
	order, err := i.unitRegistry().ComputeInitializationOrder()
	if err != nil {
		// If we can't compute order, finalize in reverse load order
		order = i.loadedUnits()
	}

	var firstError error

	// A failed write may have interrupted initialization partway through.
	initializedOnly := i.ctx.OutputFailure() != nil
	// Finalize in reverse order (LIFO)
	for idx := len(order) - 1; idx >= 0; idx-- {
		unitName := order[idx]
		if initializedOnly && !i.initializedUnits()[unitName] {
			continue
		}

		// Get the unit from the registry
		unit, exists := i.unitRegistry().GetUnit(unitName)
		if !exists {
			// Unit was unloaded or not found - skip
			continue
		}

		// Execute the finalization section if it exists
		if unit.FinalizationSection != nil {
			// Evaluate the finalization block
			i.typeSystem.RegisterNodeUnit(unit.FinalizationSection, unit.Name)
			result := i.Eval(unit.FinalizationSection)

			// Capture errors but continue finalizing other units
			if i.exceptionValue() != nil {
				if firstError == nil {
					firstError = fmt.Errorf("exception in finalization of unit '%s': %v", unitName, i.exceptionValue())
				}
				// Clear the exception to allow other finalizations to proceed
				i.clearException()
			}

			if errVal, ok := result.(*ErrorValue); ok {
				if firstError == nil {
					firstError = fmt.Errorf("error finalizing unit '%s': %s", unitName, errVal.Message)
				}
			}
		}
	}

	return firstError
}

// ImportUnitSymbols imports exported symbols from a unit into the current environment.
// This makes the unit's interface section declarations (functions, types, constants, etc.)
// available in the current scope without requiring qualified names.
//
// Imports are live aliases to unit storage. Program declarations can shadow
// them, and direct uses order determines precedence when execution starts.
//
// Example:
//
//	unit MathUtils:
//	  function Add(x, y: Integer): Integer;
//
//	After ImportUnitSymbols(mathUnit):
//	  Add(3, 5)  // Can call without "MathUtils." prefix
//
// Returns an error if the unit is not properly loaded or if symbol extraction fails.
func (i *Interpreter) ImportUnitSymbols(unit *units.Unit) error {
	if unit == nil {
		return fmt.Errorf("cannot import symbols from nil unit")
	}

	// Register every source section before evaluating declarations, including
	// nested callbacks and contract expressions that may execute in another unit.
	for _, section := range []*ast.BlockStatement{unit.InterfaceSection, unit.ImplementationSection, unit.InitializationSection, unit.FinalizationSection} {
		if section != nil {
			i.typeSystem.RegisterNodeUnit(section, unit.Name)
		}
	}

	importer := i.Env()
	defer i.RestoreEnvironment(importer)
	public := i.ctx.NewPublicUnitEnv(unit.Name)
	for _, dependency := range unit.Uses {
		public.ImportUnit(i.ctx.PublicUnitEnv(dependency))
	}
	i.SetEnvironment(public)
	// A sectionless unit runs directly in its public scope. An explicit
	// implementation rebinds its lifecycle blocks to its private child.
	i.ctx.BindUnitEnv(unit.InitializationSection, public)
	i.ctx.BindUnitEnv(unit.FinalizationSection, public)
	if err := i.importUnitDeclarations(unit); err != nil {
		return err
	}
	importer.ImportUnit(public)
	return nil
}

func (i *Interpreter) importUnitDeclarations(unit *units.Unit) error {
	// Process the interface section to extract exported symbols
	// The interface section contains declarations that should be made available
	var interfaceStatements []ast.Statement
	if unit.InterfaceSection != nil {
		interfaceStatements = unit.InterfaceSection.Statements
	}

	// First, evaluate interface section declarations (function signatures, types, etc.)
	for _, stmt := range interfaceStatements {
		// Skip uses clauses - they're handled during unit loading
		if _, ok := stmt.(*ast.UsesClause); ok {
			continue
		}

		i.importUnitStatement(unit, stmt)

		// Check for errors during symbol import
		if i.exceptionValue() != nil {
			return fmt.Errorf("exception while importing symbols from unit '%s': %v", unit.Name, i.exceptionValue())
		}
	}

	// Now evaluate the implementation section to get function bodies
	// The implementation section contains the actual function implementations
	// that correspond to the declarations in the interface section
	if unit.ImplementationSection != nil {
		// Section-less units publish their declarations in the importing scope.
		// Explicit implementations share private storage across calls and lifecycle blocks.
		if unit.ImplementationSection.Token.Type == token.IMPLEMENTATION {
			defer i.RestoreEnvironment(i.Env())
			env := runtime.NewUnitEnvironment(i.Env(), unit.Name)
			defer shareUnitSpecializations(env)
			i.SetEnvironment(env)
			for _, block := range []*ast.BlockStatement{unit.InitializationSection, unit.FinalizationSection} {
				if block != nil {
					i.ctx.BindUnitEnv(block, env)
				}
			}
		}
		for _, stmt := range unit.ImplementationSection.Statements {
			if fn, ok := stmt.(*ast.FunctionDecl); ok && !i.typeSystem.HasUnitMethodScope(fn.Body) {
				i.ctx.BindUnitEnv(fn.Body, i.Env())
			}
		}
		for _, stmt := range unit.ImplementationSection.Statements {
			// Skip uses clauses
			if _, ok := stmt.(*ast.UsesClause); ok {
				continue
			}

			i.importUnitStatement(unit, stmt)

			// Check for errors
			if i.exceptionValue() != nil {
				return fmt.Errorf("exception while importing implementations from unit '%s': %v", unit.Name, i.exceptionValue())
			}
		}
	}

	return nil
}

// A type first instantiated in an implementation can be requested by other
// importers. Publish only its compiler-generated bindings in this run's root.
func shareUnitSpecializations(env *runtime.Environment) {
	env.Range(func(name string, value runtime.Value) bool {
		if genericname.IsLocal(name) {
			env.Outer().Define(name, value)
		}
		return true
	})
}

func (i *Interpreter) importUnitStatement(unit *units.Unit, stmt ast.Statement) {
	if anchor, ok := stmt.(*ast.EmptyStatement); ok && anchor.GenericCheck != nil {
		bind := func(body *ast.BlockStatement) {
			i.typeSystem.RegisterUnitMethod(body, unit.Name)
			i.ctx.BindUnitEnv(body, i.Env())
		}
		for _, binding := range anchor.GenericCheck.UnitDecls {
			for _, body := range binding.InlineBodies() {
				bind(body)
			}
		}
		for _, binding := range anchor.GenericCheck.UnitMethods {
			bind(binding.Method.Body)
		}
	}
	if fn, ok := stmt.(*ast.FunctionDecl); ok && fn.ClassName == nil {
		view := unit.RoutineWithDefaults(fn, i.engineState.SemanticInfo)
		unit.RegisterFunction(view)
		if fn.Name != nil {
			i.typeSystem.RegisterFunctionWithUnitOrReplace(unit.Name, fn.Name.Value, fn, view)
		}
		return
	}

	_ = i.Eval(stmt)
}

// ResolveQualifiedFunction resolves a qualified function identifier (UnitName.FunctionName)
// to the function declaration. This allows calling functions from a unit using the unit prefix.
//
// Example:
//
//	fn, err := interp.ResolveQualifiedFunction("MathUtils", "Add")
//	// fn is the *ast.FunctionDecl for Add from MathUtils
//
// Returns the function declaration and nil on success, or nil and an error if:
//   - The unit is not loaded
//   - The function is not found in the unit's interface
//   - The unit has no exported functions
func (i *Interpreter) ResolveQualifiedFunction(unitName, functionName string) (*ast.FunctionDecl, error) {
	if i.unitRegistry() == nil {
		return nil, fmt.Errorf("unit registry not initialized")
	}

	// Get the unit from the registry
	unit, exists := i.unitRegistry().GetUnit(unitName)
	if !exists {
		return nil, fmt.Errorf("unit '%s' not loaded", unitName)
	}

	if overloads := unit.LookupFunction(functionName); len(overloads) > 0 {
		return overloads[0], nil
	}

	if overloads := i.typeSystem.LookupQualifiedFunction(unit.Name, functionName); len(overloads) > 0 {
		return overloads[0], nil
	}

	return nil, fmt.Errorf("function '%s' not found in unit '%s'", functionName, unitName)
}

// ResolveQualifiedVariable resolves a qualified variable/constant identifier
// (UnitName.VariableName) to its value.
//
// Returns the value and nil on success, or nil and an error if not found.
func (i *Interpreter) ResolveQualifiedVariable(unitName, variableName string) (Value, error) {
	if i.unitRegistry() == nil {
		return nil, fmt.Errorf("unit registry not initialized")
	}

	// Get the unit from the registry
	_, exists := i.unitRegistry().GetUnit(unitName)
	if !exists {
		return nil, fmt.Errorf("unit '%s' not loaded", unitName)
	}

	if public := i.ctx.PublicUnitEnv(unitName); public != nil {
		if val, ok := public.GetLocal(variableName); ok {
			return val, nil
		}
	}

	return nil, fmt.Errorf("variable '%s' not found in unit '%s'", variableName, unitName)
}
