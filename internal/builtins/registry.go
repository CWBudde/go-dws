package builtins

import (
	"sort"
	"sync"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Category represents a category of built-in functions.
type Category string

const (
	// CategoryMath includes mathematical functions (Abs, Sin, Cos, Sqrt, etc.)
	CategoryMath Category = "math"

	// CategoryString includes string manipulation functions (UpperCase, Trim, etc.)
	CategoryString Category = "string"

	// CategoryDateTime includes date/time functions (Now, FormatDateTime, etc.)
	CategoryDateTime Category = "datetime"

	// CategoryConversion includes type conversion functions (IntToStr, StrToInt, etc.)
	CategoryConversion Category = "conversion"

	// CategoryEncoding includes encoding/escaping functions (StrToHtml, StrToJSON, etc.)
	CategoryEncoding Category = "encoding"

	// CategoryJSON includes JSON parsing and manipulation functions
	CategoryJSON Category = "json"

	// CategoryType includes type introspection functions (TypeOf, TypeOfClass)
	CategoryType Category = "type"

	// CategoryArray includes array operations (Length, Copy, Reverse, etc.)
	CategoryArray Category = "array"

	// CategoryCollections includes higher-order collection functions (Map, Filter, Reduce, etc.)
	CategoryCollections Category = "collections"

	// CategoryIO includes input/output functions (Print, PrintLn)
	CategoryIO Category = "io"

	// CategoryVariant includes Variant introspection and conversion functions
	CategoryVariant Category = "variant"

	// CategorySystem includes system and miscellaneous functions
	CategorySystem Category = "system"

	// CategoryGlobalVars includes the process-wide global variable and global
	// queue functions (WriteGlobalVar, GlobalQueuePush, etc.)
	CategoryGlobalVars Category = "globalvars"
)

// FunctionInfo holds metadata about a built-in function.
type FunctionInfo struct {
	// Unit names the implicitly imported unit that exports this function.
	// Extensions and host registrations have no implicit unit.
	Unit string

	// Function is the implementation
	Function BuiltinFunc

	// Signature holds type information for the function.
	// This enables semantic analysis of @Builtin address-of expressions.
	Signature *FunctionSignature

	// Name is the canonical name of the function
	Name string

	// Category is the functional category
	Category Category

	// Description is a brief description of what the function does
	Description string
}

// FunctionSignature describes the type signature of a built-in function.
// Enables type-safe function pointer handling for built-ins.
type FunctionSignature struct {
	// Constraints refine call compatibility without changing the nominal types
	// used for function pointers. An absent constraint uses ordinary assignment
	// compatibility (including numeric widening and Variant's wildcard role).
	Constraints []ParameterConstraint

	// VarParams marks the parameters passed by reference. A var parameter
	// requires an assignable argument whose static type matches exactly, and it
	// makes the signature unusable as a function pointer.
	VarParams []bool

	// VarNames holds the declared names used in var-argument diagnostics.
	VarNames []string

	// AllowedArgCounts describes disjoint overload arities, such as Trim's 1 or 3.
	// When empty, MinArgs and MaxArgs define the accepted interval.
	AllowedArgCounts []int

	// ReturnType is the function's return type (nil for procedures).
	ReturnType types.Type

	// ParamTypes are the types of the function's parameters.
	// For variadic functions, this contains the types of the fixed parameters.
	ParamTypes []types.Type

	// MinArgs is the minimum number of arguments (for functions with optional params).
	MinArgs int

	// MaxArgs is the maximum number of arguments (-1 for unlimited/variadic).
	MaxArgs int

	// Overloaded distinguishes multiple callable signatures from a single
	// declaration with default arguments when taking a routine address.
	Overloaded bool

	// IsVariadic indicates the function accepts variable arguments (like Print, PrintLn).
	// Variadic functions cannot be used with function pointers.
	IsVariadic bool
}

// Sig creates a FunctionSignature for a function with fixed parameters.
func Sig(params []types.Type, ret types.Type) *FunctionSignature {
	n := len(params)
	return &FunctionSignature{
		ParamTypes: params,
		ReturnType: ret,
		IsVariadic: false,
		MinArgs:    n,
		MaxArgs:    n,
	}
}

// SigOptional creates a FunctionSignature with optional parameters.
func SigOptional(params []types.Type, ret types.Type, minArgs int) *FunctionSignature {
	return &FunctionSignature{
		ParamTypes: params,
		ReturnType: ret,
		IsVariadic: false,
		MinArgs:    minArgs,
		MaxArgs:    len(params),
	}
}

// SigOverloaded represents one overload per accepted prefix of params.
func SigOverloaded(params []types.Type, ret types.Type, minArgs int) *FunctionSignature {
	sig := SigOptional(params, ret, minArgs)
	sig.Overloaded = true
	return sig
}

// SigVariadic creates a FunctionSignature for a variadic function.
func SigVariadic(params []types.Type, ret types.Type, minArgs int) *FunctionSignature {
	return &FunctionSignature{
		ParamTypes: params,
		ReturnType: ret,
		IsVariadic: true,
		MinArgs:    minArgs,
		MaxArgs:    -1, // unlimited
	}
}

// Registry manages all built-in functions.
// It provides case-insensitive lookup and categorization of built-in functions.
type Registry struct {
	functions  *ident.Map[*FunctionInfo]
	categories map[Category][]string
	mu         sync.RWMutex
}

// NewRegistry creates a new built-in function registry.
func NewRegistry() *Registry {
	return &Registry{
		functions:  ident.NewMap[*FunctionInfo](),
		categories: make(map[Category][]string),
	}
}

// Register adds a built-in function to the registry.
// The name lookup will be case-insensitive (DWScript is case-insensitive).
// If a function with the same name is already registered, it will be replaced,
// but the category list will not contain duplicate entries.
func (r *Registry) Register(name string, fn BuiltinFunc, category Category, description string) {
	r.RegisterWithSignature(name, fn, category, description, nil)
}

// RegisterWithSignature adds a built-in function with type signature to the registry.
// Enables semantic analysis of @Builtin address-of expressions.
func (r *Registry) RegisterWithSignature(name string, fn BuiltinFunc, category Category, description string, sig *FunctionSignature) {
	r.register("", name, fn, category, description, sig)
}

// ExportedBy implements unit-local lookup for a known implicit unit. The
// compiler specials and Go extensions are never namespace members.
func (r *Registry) ExportedBy(unit, name string) bool {
	return r.UnitRoutine(unit, name, 0) != nil
}

// UnitRoutine returns the declaration visible in the selected implicit
// unit. For a wrong argument count it still returns a declaration, so the
// caller can read the arguments before reporting a count error.
func (r *Registry) UnitRoutine(unit, name string, argc int) *FunctionInfo {
	if unit == "" {
		return nil
	}
	if info, ok := r.Get(name); ok {
		if ident.Equal(info.Unit, unit) {
			return info
		}
		return nil
	}
	if !ident.Equal(unit, "Internal") {
		return nil
	}
	return internalSyntaxRoutine(name, argc)
}

// Only registrations backed by the pinned compiler's RegisterInternal*
// declarations belong to Internal. Category alone cannot identify exports.
func (r *Registry) registerInternal(name string, fn BuiltinFunc, category Category, description string, sig *FunctionSignature) {
	r.register("Internal", name, fn, category, description, sig)
}

func (r *Registry) register(unit, name string, fn BuiltinFunc, category Category, description string, sig *FunctionSignature) {
	r.mu.Lock()
	defer r.mu.Unlock()

	info := &FunctionInfo{
		Unit:        unit,
		Name:        name,
		Function:    fn,
		Category:    category,
		Description: description,
		Signature:   sig,
	}

	// Check if already registered to prevent duplicate category entries
	if r.functions.Has(name) {
		// Update the function but don't add to category list again
		r.functions.Set(name, info)
		return
	}

	// Store with case-insensitive lookup (ident.Map handles normalization)
	r.functions.Set(name, info)

	// Add to category list (only for new registrations)
	r.categories[category] = append(r.categories[category], name)
}

// RegisterBatch registers multiple functions at once.
// Each entry in the batch is a tuple of (name, function, category, description).
func (r *Registry) RegisterBatch(entries []struct {
	Name        string
	Function    BuiltinFunc
	Category    Category
	Description string
}) {
	for _, entry := range entries {
		r.Register(entry.Name, entry.Function, entry.Category, entry.Description)
	}
}

// Lookup finds a built-in function by name (case-insensitive).
// Returns the function and true if found, nil and false otherwise.
func (r *Registry) Lookup(name string) (BuiltinFunc, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if info, ok := r.functions.Get(name); ok {
		return info.Function, true
	}
	return nil, false
}

// GetSignature returns the type signature for a function by name (case-insensitive).
// Returns the signature and true if found, nil and false otherwise.
// Used by semantic analyzer for @Builtin address-of validation.
func (r *Registry) GetSignature(name string) (*FunctionSignature, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if info, ok := r.functions.Get(name); ok {
		return info.Signature, info.Signature != nil
	}
	return nil, false
}

// Get retrieves the full FunctionInfo for a function by name (case-insensitive).
// Returns the info and true if found, nil and false otherwise.
func (r *Registry) Get(name string) (*FunctionInfo, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.functions.Get(name)
}

// GetByCategory returns all functions in a given category.
// The returned slice is sorted alphabetically by function name.
func (r *Registry) GetByCategory(category Category) []*FunctionInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := r.categories[category]
	result := make([]*FunctionInfo, 0, len(names))

	for _, name := range names {
		if info, ok := r.functions.Get(name); ok {
			result = append(result, info)
		}
	}

	// Sort by name for consistent ordering
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result
}

// AllCategories returns a list of all categories that have registered functions.
func (r *Registry) AllCategories() []Category {
	r.mu.RLock()
	defer r.mu.RUnlock()

	categories := make([]Category, 0, len(r.categories))
	for category := range r.categories {
		categories = append(categories, category)
	}

	// Sort for consistent ordering
	sort.Slice(categories, func(i, j int) bool {
		return categories[i] < categories[j]
	})

	return categories
}

// AllFunctions returns all registered functions, sorted alphabetically by name.
func (r *Registry) AllFunctions() []*FunctionInfo {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]*FunctionInfo, 0, r.functions.Len())
	r.functions.Range(func(_ string, info *FunctionInfo) bool {
		result = append(result, info)
		return true
	})

	// Sort by name for consistent ordering
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})

	return result
}

// Count returns the total number of registered functions.
func (r *Registry) Count() int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.functions.Len()
}

// CategoryCount returns the number of functions in a specific category.
func (r *Registry) CategoryCount(category Category) int {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return len(r.categories[category])
}

// Has checks if a function is registered (case-insensitive).
func (r *Registry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	return r.functions.Has(name)
}

// Clear removes all registered functions.
// This is primarily useful for testing.
func (r *Registry) Clear() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.functions.Clear()
	r.categories = make(map[Category][]string)
}
