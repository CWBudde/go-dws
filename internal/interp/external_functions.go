package interp

import (
	"fmt"
	"sync"

	"github.com/cwbudde/go-dws/internal/interp/contracts"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// ExternalFunctionRegistry stores external Go functions registered for DWScript.
// It provides thread-safe registration and lookup of external functions.
type ExternalFunctionRegistry struct {
	functions      map[string]*ExternalFunctionValue
	parameterTypes map[string][]ast.TypeExpression
	mu             sync.RWMutex
}

// NewExternalFunctionRegistry creates a new empty registry.
func NewExternalFunctionRegistry() *ExternalFunctionRegistry {
	return &ExternalFunctionRegistry{
		functions:      make(map[string]*ExternalFunctionValue),
		parameterTypes: make(map[string][]ast.TypeExpression),
	}
}

// Register adds an external function to the registry.
// Returns an error if a function with the same name is already registered.
func (r *ExternalFunctionRegistry) Register(name string, wrapper ExternalFunctionWrapper) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	key := ident.Normalize(name)
	if _, exists := r.functions[key]; exists {
		return fmt.Errorf("function %s is already registered", name)
	}

	// Public host signatures remain textual. Parse them once at registration;
	// evaluator argument preparation consumes structured type expressions.
	if wrapper != nil {
		parameters := wrapper.GetParamTypes()
		descriptors := make([]ast.TypeExpression, len(parameters))
		for index, typeName := range parameters {
			p := parser.New(lexer.New("var argument: " + typeName + ";"))
			program := p.ParseProgram()
			if len(p.Errors()) == 0 && len(program.Statements) == 1 {
				if declaration, ok := program.Statements[0].(*ast.VarDeclStatement); ok {
					descriptors[index] = declaration.Type
				}
			}
		}
		r.parameterTypes[key] = descriptors
	}

	r.functions[key] = &ExternalFunctionValue{
		Name:    name,
		Wrapper: wrapper,
	}

	return nil
}

// Get retrieves an external function by name.
// Returns the function and true if found, nil and false otherwise.
func (r *ExternalFunctionRegistry) Get(name string) (*ExternalFunctionValue, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	fn, exists := r.functions[ident.Normalize(name)]
	return fn, exists
}

// Has checks if an external function with the given name is registered.
func (r *ExternalFunctionRegistry) Has(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()

	_, exists := r.functions[ident.Normalize(name)]
	return exists
}

// Signature returns metadata needed to prepare arguments for an external function.
func (r *ExternalFunctionRegistry) Signature(name string) (contracts.ExternalFunctionSignature, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	fn, exists := r.functions[ident.Normalize(name)]
	if !exists || fn.Wrapper == nil {
		return contracts.ExternalFunctionSignature{}, false
	}

	return contracts.ExternalFunctionSignature{
		VarParams:  fn.Wrapper.GetVarParams(),
		ParamTypes: r.parameterTypes[ident.Normalize(name)],
	}, true
}

// FunctionTypes snapshots the checked signatures by normalized name.
// Interpreter-only wrappers can still supply just the runtime descriptors.
func (r *ExternalFunctionRegistry) FunctionTypes() map[string]*types.FunctionType {
	if r == nil {
		return nil
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	if len(r.functions) == 0 {
		return nil
	}
	result := make(map[string]*types.FunctionType, len(r.functions))
	for name, fn := range r.functions {
		if typed, ok := fn.Wrapper.(interface{ FunctionType() *types.FunctionType }); ok {
			result[name] = typed.FunctionType()
		}
	}
	return result
}

// List returns the names of all registered external functions.
func (r *ExternalFunctionRegistry) List() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()

	names := make([]string, 0, len(r.functions))
	for _, fn := range r.functions {
		names = append(names, fn.Name)
	}
	return names
}

// ExternalFunctionWrapper is an interface for wrapping Go functions.
// The public API (pkg/dwscript) provides the implementation.
type ExternalFunctionWrapper interface {
	// CallWithInterpreter invokes the wrapped function with the current execution's callback context.
	CallWithInterpreter(caller *Interpreter, args []Value) (Value, error)

	// GetVarParams returns a slice indicating which parameters are by-reference (var parameters).
	GetVarParams() []bool

	// GetParamTypes returns the parameter type names (e.g., "Integer", "array of String").
	// Used for type inference when evaluating function arguments.
	GetParamTypes() []string
}

// ExternalFunctionValue represents an external Go function as a DWScript value.
// It implements the Value interface so it can be stored in the environment.
type ExternalFunctionValue struct {
	Wrapper ExternalFunctionWrapper
	Name    string
}

// Type implements Value.Type
func (e *ExternalFunctionValue) Type() string {
	return "EXTERNAL_FUNCTION"
}

// String implements Value.String
func (e *ExternalFunctionValue) String() string {
	return fmt.Sprintf("<external function %s>", e.Name)
}

// RegisterObjectProcedure binds a host procedure taking one TObject by value.
// The host receives the actual script object, including its dynamic class.
func (i *Interpreter) RegisterObjectProcedure(name string, fn func(*ObjectInstance) error) error {
	return i.externalFunctions().Register(name, objectProcedure(fn))
}

type objectProcedure func(*ObjectInstance) error

func (objectProcedure) GetParamTypes() []string { return []string{"TObject"} }
func (objectProcedure) GetVarParams() []bool    { return []bool{false} }
func (fn objectProcedure) CallWithInterpreter(_ *Interpreter, args []Value) (Value, error) {
	if len(args) != 1 {
		return nil, fmt.Errorf("expected one object, got %d arguments", len(args))
	}
	obj, ok := args[0].(*ObjectInstance)
	if !ok || obj == nil {
		return nil, fmt.Errorf("expected a non-nil object, got %T", args[0])
	}
	return &NilValue{}, fn(obj)
}

// RetainObject keeps a host-held object alive after the script drops its
// binding. The host calls the returned function once to release its reference.
// Release on the interpreter goroutine, since this can run script destructors.
// GetException reports a finalization depth error after a late release.
func (i *Interpreter) RetainObject(obj *ObjectInstance) func() {
	release := i.ctx.RetainHostObject(obj)
	return func() {
		if err := release(); err != nil && i.GetException() == nil {
			i.raiseException("Exception", err.Error(), nil)
		}
	}
}
