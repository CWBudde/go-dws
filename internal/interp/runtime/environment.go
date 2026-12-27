package runtime

import (
	"fmt"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// Environment represents a symbol table for variable storage and scope management.
// It supports nested scopes through the outer environment reference, enabling
// proper lexical scoping for DWScript programs.
//
// Implementation Note:
// DWScript is a case-insensitive language. The store uses ident.Map which
// automatically normalizes keys for case-insensitive lookup. This ensures that
// "myVariable", "MyVariable", and "MYVARIABLE" all refer to the same variable.
// The ident.Map also preserves the original casing of keys for error messages.
type Environment struct {
	// A receiver scope records the exact method, including its overload.
	method *MethodMetadata
	// Explicit class annotations on slots survive unchecked execution.
	declaredClasses map[string]IClassInfo
	// Imported names point to their declaring unit. Aliases never own values.
	imports map[string]*Environment
	// store is a case-insensitive map of variable names to their runtime values.
	// Keys are automatically normalized by ident.Map for case-insensitive lookup
	// in accordance with DWScript semantics.
	store *ident.Map[Value]
	// Escaping locals share a lifetime counter for the original slot.
	cells map[string]*captureCell
	// Borrowed class variables are shadowed by locals and excluded from cleanup.
	classVars map[string]classVarSlot
	// outer references the enclosing (parent) environment for nested scopes
	outer       *Environment
	privateUnit string

	// Only script declarations own their slots. Self, function aliases
	// and exposed fields are borrowed and are never registered here.
	owned        []string
	programScope bool
}

type classVarSlot struct {
	values   map[string]Value
	metadata *RecordMetadata
	key      string
}

// BindReceiverMethod marks the lexical receiver scope of an object or class
// method. Its immediately enclosed function scope owns the parameter slots.
func (e *Environment) BindReceiverMethod(method *MethodMetadata) {
	e.method = method
}

// MethodFrame returns the enclosing method and the scope holding its actual
// parameters. Blocks inside the body may have their own local bindings.
func (e *Environment) MethodFrame() (*MethodMetadata, *Environment) {
	for frame := e; frame != nil && frame.outer != nil; frame = frame.outer {
		if method := frame.outer.method; method != nil {
			return method, frame
		}
	}
	return nil, nil
}

// BindDeclaredClass records a slot's declared class independently of the
// current object's dynamic type. Assignments preserve this binding.
func (e *Environment) BindDeclaredClass(name string, class IClassInfo) {
	if e.declaredClasses == nil {
		e.declaredClasses = make(map[string]IClassInfo)
	}
	e.declaredClasses[ident.Normalize(name)] = class
}

// DeclaredClass follows the same shadowing and import rules as Get.
func (e *Environment) DeclaredClass(name string) IClassInfo {
	key := ident.Normalize(name)
	for scope := e; scope != nil; scope = scope.outer {
		if _, ok := scope.GetLocal(name); ok {
			return scope.declaredClasses[key]
		}
		if owner := scope.imports[key]; owner != nil {
			return owner.declaredClasses[key]
		}
	}
	return nil
}

// BindClassVars makes the declaring type's storage visible in this scope.
// Get and Set work on the underlying values so ordinary assignment rules apply,
// including collection resets and object lifetime management. Record metadata
// also maintains a separate map of class variables.
func (e *Environment) BindClassVars(values map[string]Value, metadata *RecordMetadata) {
	if len(values) == 0 {
		return
	}
	if e.classVars == nil {
		e.classVars = make(map[string]classVarSlot, len(values))
	}
	for key := range values {
		e.classVars[ident.Normalize(key)] = classVarSlot{values: values, metadata: metadata, key: key}
	}
}

// NewEnvironment creates a new root-level environment with no outer scope.
// This is typically used for the global scope of a program.
func NewEnvironment() *Environment {
	return &Environment{
		store: ident.NewMap[Value](),
		outer: nil,
	}
}

// NewEnclosedEnvironment creates a new environment that is enclosed by the given
// outer environment. This is used for creating nested scopes such as function
// bodies, blocks, or control flow structures.
//
// When resolving variables, the inner environment is checked first, then the
// outer environments are searched recursively up the scope chain.
func NewEnclosedEnvironment(outer *Environment) *Environment {
	return &Environment{
		store: ident.NewMap[Value](),
		outer: outer,
	}
}

// NewUnitEnvironment creates the private declaration scope of an explicit implementation.
func NewUnitEnvironment(outer *Environment, unit string) *Environment {
	env := NewEnclosedEnvironment(outer)
	env.privateUnit = unit
	return env
}

// PrivateUnit returns the unit owning this declaration scope, if any.
func (e *Environment) PrivateUnit() string { return e.privateUnit }

// NewEnclosed creates a new enclosed environment. This breaks the circular import dependency
// and allows the evaluator package to create proper scopes without importing interp.
func (e *Environment) NewEnclosed() interface{} {
	return NewEnclosedEnvironment(e)
}

// ImportUnit exposes a unit's public declarations as live aliases. Later
// imports take precedence over earlier ones, below local declarations.
func (e *Environment) ImportUnit(public *Environment) {
	if public == nil || public.Size() == 0 {
		return
	}
	if e.imports == nil {
		e.imports = make(map[string]*Environment)
	}
	public.Range(func(name string, _ Value) bool {
		e.imports[ident.Normalize(name)] = public
		return true
	})
}

// Get retrieves a variable value by name. It searches the current environment
// first, then recursively searches outer (parent) environments if not found.
// DWScript is case-insensitive - ident.Map handles normalization automatically.
//
// Returns the value and true if found, or nil and false if the variable is
// undefined in this scope chain.
func (e *Environment) Get(name string) (Value, bool) {
	// Check current environment (ident.Map handles case-insensitive lookup)
	if val, ok := e.GetLocal(name); ok {
		return val, true
	}

	// Do not follow a public environment's parent back to the importer.
	if e.imports != nil {
		if owner := e.imports[ident.Normalize(name)]; owner != nil {
			return owner.GetLocal(name)
		}
	}

	// If not found and we have an outer scope, search there
	if e.outer != nil {
		return e.outer.Get(name)
	}

	// Variable not found in any scope
	return nil, false
}

// Set updates an existing variable's value. It searches the current environment
// first, then recursively searches outer environments to find where the variable
// is defined. DWScript is case-insensitive - ident.Map handles normalization automatically.
//
// Returns an error if the variable is not defined in any scope in the chain.
// Use Define() to create a new variable in the current scope.
func (e *Environment) Set(name string, val Value) error {
	// Check if variable exists in current environment (ident.Map handles normalization)
	if e.store.Has(name) {
		e.store.Set(name, val)
		return nil
	}

	if e.classVars != nil {
		if slot, ok := e.classVars[ident.Normalize(name)]; ok {
			slot.values[slot.key] = val
			if slot.metadata != nil && slot.metadata.ClassVars != nil {
				slot.metadata.ClassVars[slot.key] = val
			}
			return nil
		}
	}

	// If not in current scope, try outer scope
	// through unit imports first, then the enclosing environment.
	if e.imports != nil {
		if owner := e.imports[ident.Normalize(name)]; owner != nil {
			owner.store.Set(name, val)
			return nil
		}
	}
	if e.outer != nil {
		return e.outer.Set(name, val)
	}

	// Variable doesn't exist in any scope
	return fmt.Errorf("undefined variable: %s", name)
}

// Define creates a new variable in the current environment's scope.
// If a variable with the same name already exists in this scope, it is
// overwritten (no error is returned). DWScript is case-insensitive -
// ident.Map handles normalization automatically.
//
// This differs from Set() which only updates existing variables and errors
// if the variable is not found. Define() is used for variable declarations,
// while Set() is used for assignments.
func (e *Environment) Define(name string, val Value) {
	if e.declaredClasses != nil {
		delete(e.declaredClasses, ident.Normalize(name))
	}
	// ident.Map handles case-insensitive storage automatically
	e.store.Set(name, val)
}

// Has checks if a variable is defined in the current environment or any outer scope.
func (e *Environment) Has(name string) bool {
	_, ok := e.Get(name)
	return ok
}

// GetLocal retrieves a variable value only from the current environment,
// without searching outer scopes. This is useful for checking if a variable
// is shadowing an outer variable. DWScript is case-insensitive -
// ident.Map handles normalization automatically.
func (e *Environment) GetLocal(name string) (Value, bool) {
	if val, ok := e.store.Get(name); ok || e.classVars == nil {
		return val, ok
	}
	if slot, ok := e.classVars[ident.Normalize(name)]; ok {
		return slot.values[slot.key], true
	}
	return nil, false
}

// Size counts local definitions, excluding borrowed class variables and outer scopes.
func (e *Environment) Size() int {
	return e.store.Len()
}

// Range visits local definitions, excluding borrowed class variables and outer scopes.
// The function f is called for each variable with the name and value.
// If f returns false, iteration stops.
//
// This method is used by cleanup routines that need to inspect all variables in a scope.
func (e *Environment) Range(f func(name string, value Value) bool) {
	if e.store == nil {
		return
	}
	e.store.Range(f)
}

// Outer returns the outer (parent) environment, or nil if this is the root environment.
// This is primarily used for testing and debugging.
func (e *Environment) Outer() *Environment {
	return e.outer
}
