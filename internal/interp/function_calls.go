package interp

import "github.com/cwbudde/go-dws/pkg/ident"

// BindHostUnit installs checked implementations for this execution. Only
// declarations in the owning unit can select these functions.
func (i *Interpreter) BindHostUnit(unit string, bindings map[string]ExternalFunctionWrapper) {
	if i.unitFunctions == nil {
		i.unitFunctions = make(map[string]map[string]ExternalFunctionWrapper)
	}
	i.unitFunctions[ident.Normalize(unit)] = bindings
}

func (i *Interpreter) callUnitFunction(unit, name string, args []Value) Value {
	if err := i.engineState.Access.CheckHostUnit(unit); err != nil {
		return i.newErrorWithLocation(i.ctx.CurrentNode(), "%s", err)
	}
	fn := i.unitFunctions[ident.Normalize(unit)][ident.Normalize(name)]
	if fn == nil {
		return i.newErrorWithLocation(i.ctx.CurrentNode(), "missing host binding %s.%s", unit, name)
	}
	return i.callExternalFunctionSafe(func() (Value, error) { return fn.CallWithInterpreter(i, args) })
}

// CallExternalFunction invokes an external Go function with evaluator-prepared arguments.
func (i *Interpreter) CallExternalFunction(funcName string, args []Value) Value {
	if i.externalFunctions() == nil {
		return i.newErrorWithLocation(i.ctx.CurrentNode(), "external function registry not initialized")
	}

	registry := i.externalFunctions()
	extFunc, ok := registry.Get(funcName)
	if !ok {
		return i.newErrorWithLocation(i.ctx.CurrentNode(), "external function '%s' not found", funcName)
	}

	return i.callExternalFunction(extFunc, args)
}

// callExternalFunction calls an external Go function registered via FFI
// It uses the existing FFI error handling infrastructure to safely call the Go function
// and convert any errors or panics to DWScript exceptions.
func (i *Interpreter) callExternalFunction(extFunc *ExternalFunctionValue, args []Value) Value {
	// This is also the boundary for unchecked calls, external aliases and
	// script callbacks re-entering the interpreter through a Go function.
	if err := i.engineState.Access.CheckHostCall(extFunc.Name); err != nil {
		return i.newErrorWithLocation(i.ctx.CurrentNode(), "%s", err)
	}
	// Use the existing callExternalFunctionSafe wrapper which handles panics
	// and converts them to EHost exceptions (from ffi_errors.go)
	return i.callExternalFunctionSafe(func() (Value, error) {
		return extFunc.Wrapper.CallWithInterpreter(i, args)
	})
}
