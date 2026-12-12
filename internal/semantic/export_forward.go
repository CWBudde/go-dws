package semantic

import "github.com/cwbudde/go-dws/internal/types"

// matchingForward snapshots the local branch DefineOverload will bind
// before replacement clears its forward state. A non-overloaded forward binds
// by name even when its header disagrees; explicit overloads bind a signature.
func (st *SymbolTable) matchingForward(name string, signature *types.FunctionType) *Symbol {
	existing, ok := st.symbols.Get(name)
	if !ok {
		return nil
	}
	if !existing.IsOverloadSet {
		if existing.matchesForward(signature, false) {
			return existing
		}
		return nil
	}
	for _, overload := range existing.Overloads {
		if overload.matchesForward(signature, true) {
			return overload
		}
	}
	return nil
}

func (s *Symbol) matchesForward(signature *types.FunctionType, inSet bool) bool {
	forward, ok := s.Type.(*types.FunctionType)
	if !s.IsForward || !ok {
		return false
	}
	if s.HasOverloadDirective {
		return forwardSignaturesMatch(forward, signature)
	}
	return !inSet || SignaturesEqual(forward, signature) &&
		forward.ReturnType.Equals(signature.ReturnType) && defaultParametersMatch(forward, signature)
}
