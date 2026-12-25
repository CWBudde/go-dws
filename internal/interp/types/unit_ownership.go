package types

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// RegisterNodeUnit records lexical ownership of a source tree. Empty unitName
// explicitly denotes the main module; absent nodes are generated or unregistered.
func (ts *TypeSystem) RegisterNodeUnit(root ast.Node, unitName string) {
	if ts == nil || root == nil {
		return
	}
	if ts.nodeUnits == nil {
		ts.nodeUnits = make(map[ast.Node]string)
	}
	unitName = ident.Normalize(unitName)
	ast.Inspect(root, func(node ast.Node) bool {
		if body, ok := node.(*ast.BlockStatement); ok && ts.unitMethodBodies[body] {
			return false // This specialization belongs to its template's unit.
		}
		if node != nil {
			ts.nodeUnits[node] = unitName
		}
		return true
	})
}

// NodeUnit returns the lexical unit of a source node and whether it was registered.
func (ts *TypeSystem) NodeUnit(node ast.Node) (string, bool) {
	if ts == nil {
		return "", false
	}
	unit, ok := ts.nodeUnits[node]
	return unit, ok
}

// RegisterNodeAlias gives a generated wrapper the lexical ownership of its
// source node without changing the ownership of reused children or contracts.
func (ts *TypeSystem) RegisterNodeAlias(node, source ast.Node) {
	if unit, ok := ts.NodeUnit(source); ok && node != nil {
		ts.nodeUnits[node] = unit
	}
}

// unitRoutines are the routines a unit had declared when a method was read.
type unitRoutines struct {
	unit       string
	candidates []*ast.FunctionDecl
}

// RegisterUnitMethod binds the body of a specialization to its lexical unit.
// A class with a caller-specific argument can be registered in another unit
// or the main program later. Unchecked execution also needs the routines
// visible here, before a caller can supply a conflicting global function.
func (ts *TypeSystem) RegisterUnitMethod(body *ast.BlockStatement, unit string) {
	if body == nil {
		return
	}
	if ts.unitMethodBodies == nil {
		ts.unitMethodBodies = make(map[*ast.BlockStatement]bool)
		ts.unitMethodRoutines = make(map[*ast.Identifier]unitRoutines)
	}
	ts.RegisterNodeUnit(body, unit)
	ts.unitMethodBodies[body] = true
	ast.Inspect(body, func(node ast.Node) bool {
		if id, ok := node.(*ast.Identifier); ok {
			if candidates := ts.LookupQualifiedFunction(unit, id.Value); len(candidates) != 0 {
				ts.unitMethodRoutines[id] = unitRoutines{unit: unit, candidates: candidates}
			}
		}
		return true
	})
}

// HasUnitMethodScope reports whether a method already has a lexical binding.
func (ts *TypeSystem) HasUnitMethodScope(body *ast.BlockStatement) bool {
	return ts.unitMethodBodies[body]
}

// UnitMethodRoutines returns the template unit's candidates at an unqualified reference.
func (ts *TypeSystem) UnitMethodRoutines(id *ast.Identifier) []*ast.FunctionDecl {
	routines := ts.unitMethodRoutines[id]
	for _, candidate := range routines.candidates {
		if candidate.Body == nil {
			// Only the header preceded the method. Its body is registered now.
			return ts.LookupQualifiedFunction(routines.unit, id.Value)
		}
	}
	return routines.candidates
}
