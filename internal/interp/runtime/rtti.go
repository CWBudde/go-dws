package runtime

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ScriptClass connects a checked declaration to its class and lexical
// environment in this execution. Constructors use that scope, not the
// caller's local variables or a later import of the same name.
type ScriptClass struct {
	Decl  *ast.ClassDecl
	Class IClassInfo
	Env   *Environment
	Unit  string
}

// ScriptRTTI belongs to one run and is shared by its call frames. Only
// installed System.RTTI modules collect declarations. The private unit
// variable owns the actual attribute objects and releases them at teardown.
type ScriptRTTI struct {
	Classes []ScriptClass
	ids     map[types.Type]int64
}

// TypeID uses nominal type identity even when two units use the same name.
// Zero is the empty type, including the result of a procedure.
func (r *ScriptRTTI) TypeID(typ types.Type) int64 {
	if typ == nil || typ == types.VOID {
		return 0
	}
	if id := r.ids[typ]; id != 0 {
		return id
	}
	if r.ids == nil {
		r.ids = make(map[types.Type]int64)
	}
	id := int64(len(r.ids)) + 1
	r.ids[typ] = id
	return id
}
