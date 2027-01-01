package ast

import "github.com/cwbudde/go-dws/internal/types"

// HelperReceiver describes an argument shift when the initial member and
// the selected overload give the receiver different roles.
type HelperReceiver uint8

const (
	// HelperReceiverDefault keeps the selected declaration's usual receiver.
	HelperReceiverDefault HelperReceiver = iota
	// HelperWrittenSelf takes Self from the first written argument.
	HelperWrittenSelf
	// HelperFirstArgument passes the receiver to a regular first parameter.
	HelperFirstArgument
	// HelperClassArgument passes the receiver's runtime class instead.
	HelperClassArgument
)

// OverloadBinding identifies one checked call. Signature describes the arguments
// as checked, independently of the expression's result type. Declaration is the
// source implementation when available. Owner is the declaring class, record or
// helper (nil for free routines). Method identifies a class or record member,
// including the virtual slot that may be overridden on a dynamic receiver.
// Builtin marks an intrinsic that won against a same-named script overload.
type OverloadBinding struct {
	Owner       types.Type
	Signature   *types.FunctionType
	Declaration *FunctionDecl
	// UnitOperator keeps checked operators out of the run-wide registry.
	// Its binding names the selected unit routine or helper method.
	UnitOperator *OperatorDecl
	Method       *types.MethodInfo
	// HelperIndex is the selected slot in the declaring helper's overload set.
	HelperIndex    int
	HelperReceiver HelperReceiver
	Builtin        bool
	// Reference captures the selected routine without calling it.
	Reference bool
}

type overloadDeclaration struct {
	owner types.Type
	decl  *FunctionDecl
}

// SetOverloadDeclaration connects a checked signature to its source declaration.
// A forward's implementation may become available after its first call.
func (si *SemanticInfo) SetOverloadDeclaration(signature *types.FunctionType, owner types.Type, decl *FunctionDecl) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.overloadDeclarations == nil {
		si.overloadDeclarations = make(map[*types.FunctionType]*overloadDeclaration)
	}
	target := si.overloadDeclarations[signature]
	if target == nil {
		target = &overloadDeclaration{}
		si.overloadDeclarations[signature] = target
	}
	target.owner, target.decl = owner, decl
}

// LinkOverloadDeclaration shares a declaration across signature views, such as
// an inherited constructor returning the derived class.
func (si *SemanticInfo) LinkOverloadDeclaration(view, original *types.FunctionType) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if target := si.overloadDeclarations[original]; target != nil {
		si.overloadDeclarations[view] = target
	}
}

// Call checking sometimes rewrites a member access as a temporary call. Key by
// its original name token. A call through another call has a separate identity.
func overloadKey(node Node) Node {
	switch n := node.(type) {
	case *AddressOfExpression:
		if n != nil && n.Operator != nil {
			return overloadKey(n.Operator)
		}
	case *CallExpression:
		if n != nil {
			return overloadCallee(n)
		}
	case *MethodCallExpression:
		if n != nil && n.Method != nil {
			return n.Method
		}
	case *MemberAccessExpression:
		if n != nil && n.Member != nil {
			return n.Member
		}
	case *InheritedExpression:
		if n != nil && n.Method != nil {
			return n.Method
		}
	}
	return node
}

func overloadCallee(call *CallExpression) Node {
	switch callee := call.Function.(type) {
	case *Identifier:
		if callee != nil {
			return callee
		}
	case *MemberAccessExpression:
		if callee != nil && callee.Member != nil {
			return callee.Member
		}
	case *OldExpression:
		if callee != nil && callee.Identifier != nil {
			return callee.Identifier
		}
	}
	return call
}

// SetOverload records the result of static overload selection for one call.
func (si *SemanticInfo) SetOverload(node Node, binding OverloadBinding) {
	si.mu.Lock()
	defer si.mu.Unlock()
	if si.overloads == nil {
		si.overloads = make(map[Node]OverloadBinding)
	}
	si.overloads[overloadKey(node)] = binding
}

// GetOverload returns the selected target for a call or its callee identifier.
// The returned signature and declaration are read-only after analysis.
func (si *SemanticInfo) GetOverload(node Node) (OverloadBinding, bool) {
	si.mu.RLock()
	defer si.mu.RUnlock()
	binding, ok := si.overloads[overloadKey(node)]
	if target := si.overloadDeclarations[binding.Signature]; target != nil && binding.Declaration == nil {
		binding.Declaration = target.decl
		binding.Owner = target.owner
	}
	binding.Declaration = si.unitImplementation(binding.Declaration)
	return binding, ok
}
