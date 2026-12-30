package lower

import (
	"fmt"
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Each condition belongs to its declaring routine. Inherited conditions
// retain the ancestor's receiver view, argument names and diagnostic name.
type routineContract struct {
	decl     *ast.FunctionDecl
	receiver *ir.Value
	vars     map[string]storage
	name     string
}

type contractState struct {
	postRegion *ir.Region
	snapshots  map[*ast.OldExpression]*ir.Value
	ensures    []routineContract
}

func (b *body) beginContracts(d *ast.FunctionDecl) {
	if b.browserRelease() {
		b.postScope, b.postRegion = b.cleanup, b.region
		return
	}
	var chain []routineContract
	if d.PreConditions != nil || d.PostConditions != nil {
		chain = append(chain, routineContract{decl: d, receiver: b.receiver, vars: maps.Clone(b.vars), name: b.fn.Name})
	}
	if b.method != nil {
		chain = b.ancestorContracts(chain, d)
	}
	// Entry conditions run from the root down. A failed requirement skips
	// both old-value capture and the routine body.
	for _, source := range slices.Backward(chain) {
		if pre := source.decl.PreConditions; pre != nil {
			b.emitConditions(source, "Pre", pre.Conditions)
		}
	}
	for _, source := range chain {
		if source.decl.PostConditions != nil {
			b.captureOld(source)
			b.ensures = append(b.ensures, source)
		}
	}
	// Keep managed snapshots alive until the last ensure has finished.
	b.postScope, b.postRegion = b.cleanup, b.region
}

func (b *body) ancestorContracts(chain []routineContract, d *ast.FunctionDecl) []routineContract {
	params := contractParameters(d, b.method)
	for t := b.definition(b.method.owner).Parent; t != ir.Invalid; t = b.definition(t).Parent {
		for _, m := range b.members[t] {
			if m.decl == nil || m.decl.IsClassMethod != d.IsClassMethod || !sameMethod(m, b.method) {
				continue
			}
			ancestor := b.contractImplementation(m)
			if ancestor.PreConditions == nil && ancestor.PostConditions == nil {
				continue
			}
			vars := maps.Clone(b.vars)
			// Resolve by position against the original parameter bindings. This
			// also works when the override swaps two of the formal names.
			formals := contractParameters(ancestor, m)
			if len(formals) != len(params) {
				b.unsupported(d, "inherited contract parameters")
				return chain
			}
			for i, p := range formals {
				vars[ident.Normalize(p.Name.Value)] = b.vars[ident.Normalize(params[i].Name.Value)]
			}
			x := b.convert(d, b.receiver, t)
			chain = append(chain, routineContract{decl: ancestor, receiver: x, vars: vars, name: m.fn.Name})
		}
	}
	return chain
}

// A shorthand implementation inherits its parameter names from its header.
func contractParameters(impl *ast.FunctionDecl, m *method) []*ast.Parameter {
	if len(impl.Parameters) == 0 {
		return m.decl.Parameters
	}
	return impl.Parameters
}

// A method header and its implementation share a single method descriptor.
// Only the implementation carries the require and ensure blocks.
func (b *body) contractImplementation(m *method) *ast.FunctionDecl {
	if m.decl.Body == nil {
		for d, owner := range b.owners {
			if owner == m && d.Body != nil {
				return d
			}
		}
	}
	return m.decl
}

func (b *body) contractScope(source routineContract) func() {
	vars, x := b.vars, b.receiver
	b.vars, b.receiver = source.vars, source.receiver
	return func() { b.vars, b.receiver = vars, x }
}

// Load by-reference operands before the body can modify their storage.
// Key snapshots by syntax node so unrelated ancestor scopes cannot collide.
func (b *body) captureOld(source routineContract) {
	defer b.contractScope(source)()
	values := make(map[string]*ir.Value)
	ast.Inspect(source.decl.PostConditions, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.LambdaExpression:
			return false
		case *ast.OldExpression:
			key := ident.Normalize(e.Identifier.Value)
			if values[key] == nil {
				v := b.identifier(e.Identifier)
				if b.managed(v.Type) {
					b.declare("$old."+key, v)
				}
				values[key] = v
			}
			if b.snapshots == nil {
				b.snapshots = make(map[*ast.OldExpression]*ir.Value)
			}
			b.snapshots[e] = values[key]
			return false
		}
		return b.err == nil
	})
}

func (b *body) oldValue(e *ast.OldExpression) *ir.Value {
	if v := b.snapshots[e]; v != nil {
		return v
	}
	return b.unsupported(e, "old outside postcondition")
}

func (b *body) endContracts(v *ir.Value) *ir.Value {
	if len(b.ensures) == 0 || b.err != nil {
		return v
	}
	// The function's own except blocks cannot catch an ensure failure.
	// Early exits reach this point after running their finally clauses.
	if b.region != b.postRegion {
		region := b.region
		defer func() { b.region = region }()
		b.region = b.postRegion
		check := b.fn.AddBlock("ensure")
		b.emit.Jump(check)
		b.enter(check)
	}
	if v != nil && b.result != nil {
		b.emit.Effect(ir.OpStore, b.result, v)
	}
	for _, source := range b.ensures {
		b.emitConditions(source, "Post", source.decl.PostConditions.Conditions)
	}
	return v
}

func (b *body) emitConditions(source routineContract, phase string, conditions []*ast.Condition) {
	defer b.contractScope(source)()
	for _, c := range conditions {
		test := b.condition(c.Test)
		if b.err != nil {
			return
		}
		pass, fail := b.fn.AddBlock("contract.pass"), b.fn.AddBlock("contract.fail")
		b.emit.Branch(test, pass, fail)
		b.enter(fail)
		// Custom messages may have side effects. Evaluate only on failure.
		pos := c.Pos()
		prefix := fmt.Sprintf("%s-condition failed in %s [line: %d, column: %d], ", phase, source.name, pos.Line, pos.Column)
		done := b.temporaries()
		var message *ir.Value
		if c.Message != nil {
			text := b.assignedValue(c.Message, ir.String)
			message = b.emit.Emit(ir.OpAdd, ir.String, b.emit.Const(ir.String, prefix), text)
		} else {
			message = b.emit.Const(ir.String, prefix+contractText(c.Test))
		}
		// Contract failures carry their location in the message. There is
		// no source-level constructor to add to the exception call stack.
		args := []*ir.Value{b.emit.Const(ir.String, "Exception"), message}
		ex := b.emit.Call(b.intrinsic("exception.create", ir.Exception, args), args...)
		b.emit.Throw(ex)
		done()
		b.enter(pass)
	}
}

// BinaryExpression.String adds synthetic parentheses at each node.
// Keep only grouping written explicitly by the program.
func contractText(e ast.Expression) string {
	switch x := e.(type) {
	case *ast.BinaryExpression:
		return contractText(x.Left) + " " + x.Operator + " " + contractText(x.Right)
	case *ast.GroupedExpression:
		return "(" + contractText(x.Expression) + ")"
	}
	return e.String()
}
