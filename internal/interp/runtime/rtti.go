package runtime

import (
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// ScriptClass connects a checked declaration to its class and lexical
// environment in this execution. Constructors use that scope, not the
// caller's local variables or a later import of the same name.
type ScriptClass struct {
	Decl    *ast.ClassDecl
	Class   IClassInfo
	Env     *Environment
	Unit    string
	Members []ScriptMember
}

// ScriptMember describes an individual published declaration. Owner is the
// declaring class, even when the receiver is an instance of a subclass.
type ScriptMember struct {
	// Descriptor remains stable as later declaration blocks become visible.
	Descriptor *ObjectInstance
	Owner      IClassInfo
	Property   *types.PropertyInfo
	Method     *MethodMetadata
	// Keep the spelling of the prototype even after binding a separate body.
	Name  string
	Flags int64
	Slot  int64
}

// Type is the field or property type, or a method's return type.
func (m ScriptMember) Type() types.Type {
	if m.Method != nil {
		return m.Method.ReturnType
	}
	return m.Property.Type
}

// ScriptRTTI belongs to one run and is shared by its call frames. Only
// installed System.RTTI modules collect declarations. The private unit
// variable owns the actual attribute objects and releases them at teardown.
type ScriptRTTI struct {
	// ByType contains only checked script declarations from this run.
	ByType map[*types.ClassType]IClassInfo
	// Members binds only descriptors issued by RTTIRawAttributes in this run.
	Members map[*ObjectInstance]*ScriptMember
	ids     map[types.Type]int64
	Classes []ScriptClass
	// Tags contains the explicit constructor rows owned by the unit array.
	Tags []Value
	// Built counts declaration blocks in the last successful snapshot.
	Built int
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

// AcceptsHandler checks the parameter modes and result type, then verifies
// script class identities. Same-named private classes from different units
// are distinct even though ordinary type equality compares their spelling.
func (r *ScriptRTTI) AcceptsHandler(want, got *types.FunctionPointerType) bool {
	if got == nil || !want.Equals(got) {
		return false
	}
	sameClass := func(a, b types.Type) bool {
		left, isClass := types.GetUnderlyingType(a).(*types.ClassType)
		if !isClass {
			return true
		}
		right, ok := types.GetUnderlyingType(b).(*types.ClassType)
		return ok && r.ByType[left] == r.ByType[right]
	}
	for i, typ := range want.Parameters {
		if !sameClass(typ, got.Parameters[i]) {
			return false
		}
	}
	return sameClass(want.ReturnType, got.ReturnType)
}
