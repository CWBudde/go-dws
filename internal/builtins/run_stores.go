package builtins

import (
	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// RunStores holds the storage handles for a single execution. Each interpreter
// and VM run has its own instance. Only the stores themselves can be shared.
type RunStores struct {
	globals *GlobalVarStore
	private *PrivateVarStore
}

// HostGlobals returns the platform's store or nil when none was supplied.
func HostGlobals(host platform.Platform) *GlobalVarStore {
	if provider, ok := host.(interface{ GlobalVars() *GlobalVarStore }); ok {
		return provider.GlobalVars()
	}
	return nil
}

// Globals resolves a host-supplied store on first use. VM and restricted
// runs always use local storage in the absence of an explicit provider.
func (s *RunStores) Globals(host platform.Platform, access *hostplatform.Access) *GlobalVarStore {
	if access.CheckState() != nil {
		return nil
	}
	if s.globals != nil {
		return s.globals
	}
	s.globals = HostGlobals(host)
	if s.globals == nil {
		s.globals = NewGlobalVarStore()
		s.globals.SetClock(host.Now)
	}
	return s.globals
}

// Private never shares private variables through a global store provider.
func (s *RunStores) Private(host platform.Platform, access *hostplatform.Access) *PrivateVarStore {
	if access == nil {
		return DefaultPrivateVars
	}
	if access.CheckState() != nil {
		return nil
	}
	if s.private == nil {
		s.private = NewPrivateVarStore()
		s.private.SetClock(host.Now)
	}
	return s.private
}

// All value-based state operations enter through this guard. The evaluator
// checks lazy and var-parameter operations before evaluating their operands.
func requireState(fn BuiltinFunc) BuiltinFunc {
	return func(ctx Context, args []Value) Value {
		if err := ctx.HostAccess().CheckState(); err != nil {
			return ctx.NewError("%s", err)
		}
		return fn(ctx, args)
	}
}
