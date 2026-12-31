package builtins

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// These routines have only AST handlers. They need a declaration for unit
// lookup and argument checking, but no value-only entry in Registry.Lookup.
// The two-argument TryStrToInt form omits the base before the output slot.
var internalSyntaxRoutines = func() map[string][]*FunctionInfo {
	routines := make(map[string][]*FunctionInfo)
	add := func(name string, sig *FunctionSignature) {
		key := ident.Normalize(name)
		info := &FunctionInfo{Unit: "Internal", Name: name, Signature: sig}
		routines[key] = append(routines[key], info)
	}
	i, f, s, b := types.INTEGER, types.FLOAT, types.STRING, types.BOOLEAN
	add("DecodeDate", Sig([]types.Type{f, i, i, i}, nil).withVarNames(1, "y", "m", "d"))
	add("DecodeTime", Sig([]types.Type{f, i, i, i, i}, nil).withVarNames(1, "h", "m", "s", "ms"))
	add("DivMod", SigOverloaded([]types.Type{i, i, i, i}, nil, 4).withVarNames(2, "result", "remainder"))
	add("Insert", Sig([]types.Type{s, s, i}, nil).withVarNames(1, "S"))
	add("TryStrToFloat", Sig([]types.Type{s, f}, b).withVarNames(1, "value"))
	add("TryStrToInt", Sig([]types.Type{s, i, i}, b).withVarNames(2, "value"))
	add("TryStrToInt", Sig([]types.Type{s, i}, b).withVarNames(1, "value"))
	return routines
}()

func internalSyntaxRoutine(name string, argc int) *FunctionInfo {
	forms := internalSyntaxRoutines[ident.Normalize(name)]
	if len(forms) == 0 {
		return nil
	}
	for _, info := range forms {
		if info.Signature.AcceptsArgCount(argc) {
			return info
		}
	}
	return forms[0]
}
