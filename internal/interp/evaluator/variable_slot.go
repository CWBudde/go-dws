package evaluator

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// A variableSlot keeps the destination separate from the caller evaluating
// the right-hand side. Public unit access must never fall through to an
// enclosing scope when the unit has no declaration with this name.
type variableSlot struct {
	id     *ast.Identifier
	env    *runtime.Environment
	public bool
}

func (e *Evaluator) identifierSlot(id *ast.Identifier, ctx *ExecutionContext) variableSlot {
	if e.engineState != nil && e.engineState.SemanticInfo != nil {
		if unit := e.engineState.SemanticInfo.UnitStorage(id); unit != "" {
			if env := ctx.PublicUnitEnv(unit); env != nil {
				return variableSlot{id, env, true}
			}
		}
	}
	return variableSlot{id, ctx.Env(), false}
}

func (e *Evaluator) qualifiedSlot(unit string, id *ast.Identifier, ctx *ExecutionContext) variableSlot {
	if info := e.SemanticInfo(); info != nil {
		if owner := info.UnitStorage(id); owner != "" {
			unit = owner
		}
	}
	return variableSlot{id, ctx.PublicUnitEnv(unit), true}
}

// variableSlot also recognizes unannotated, single-name receivers for
// unchecked execution. Ordinary members keep their object evaluation path.
func (e *Evaluator) variableSlot(expr ast.Expression, ctx *ExecutionContext) (variableSlot, bool) {
	switch target := expr.(type) {
	case *ast.Identifier:
		return e.identifierSlot(target, ctx), true
	case *ast.MemberAccessExpression:
		if target.Member != nil && e.engineState != nil {
			if unit := e.unitReceiver(target.Object, ctx); unit != "" {
				return e.qualifiedSlot(unit, target.Member, ctx), true
			}
		}
	}
	return variableSlot{}, false
}

func (s variableSlot) get() (Value, bool) {
	if s.public {
		if s.env == nil {
			return nil, false
		}
		return s.env.GetLocal(s.id.Value)
	}
	return s.env.Get(s.id.Value)
}

func (s variableSlot) set(value Value) error {
	if s.public {
		if _, ok := s.get(); !ok {
			return fmt.Errorf("undefined unit variable: %s", s.id.Value)
		}
	}
	return s.env.Set(s.id.Value, value)
}

// A var argument denotes live storage. Multiple arguments can refer to
// the same slot and must observe one another's writes during the call.
func (e *Evaluator) variableReference(s variableSlot, ctx *ExecutionContext) (Value, error) {
	val, exists := s.get()
	if !exists {
		if s.public {
			return nil, fmt.Errorf("undefined unit variable: %s", s.id.Value)
		}
		if ref := e.implicitMemberReference(s.id.Value, ctx); ref != nil {
			return ref, nil
		}
	}
	if _, ok := val.(ReferenceAccessor); ok {
		return val, nil
	}
	return runtime.NewReferenceValue(s.id.Value, s.Dereference, s.set).FromVariable(s.env), nil
}

// Dereference reads the current contents of a captured variable.
func (s variableSlot) Dereference() (Value, error) {
	if value, found := s.get(); found {
		return value, nil
	}
	return nil, fmt.Errorf("variable %s not found", s.id.Value)
}

// Assign updates the same lexical slot through an ordinary or var binding.
func (s variableSlot) Assign(value Value) error { return s.set(value) }
