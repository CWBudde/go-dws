package evaluator

import (
	"math"
	"strconv"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// describeUncheckedProperty runs at declaration time, before any receiver
// can hide the accessor or a caller can shadow the directive's constants.
func (e *Evaluator) describeUncheckedProperty(class runtime.IClassInfo, p *types.PropertyInfo, decl *ast.PropertyDecl, constants map[string]Value, ctx *ExecutionContext) Value {
	p.ReadOwner, p.WriteOwner = class.GetName(), class.GetName()
	if p.ReadKind != types.PropAccessExpression && p.ReadSpec != "" {
		kind, owner, storage, shared := uncheckedAccessor(class, p.ReadSpec)
		p.ReadKind, p.ReadOwner, p.ReadStorage, p.ClassReader = kind, owner, storage, shared
	}
	if p.WriteKind != types.PropAccessExpression && p.WriteSpec != "" {
		kind, owner, _, shared := uncheckedAccessor(class, p.WriteSpec)
		p.WriteKind, p.WriteOwner, p.ClassWriter = kind, owner, shared
	}
	if decl.IndexValue != nil {
		value := e.uncheckedIndexConstant(decl.IndexValue, constants, ctx)
		if isError(value) {
			return value
		}
		p.IndexExpr, p.IndexValue = propertyLiteral(decl.IndexValue.Pos(), value)
		if p.IndexExpr == nil {
			return e.newError(decl.IndexValue, "property '%s' has unsupported index directive", p.Name)
		}
		p.HasIndexValue = true
		p.IndexValueType = runtime.LanguageType(value)
	}
	return nil
}

// Search one level at a time. A descendant method may have the same name
// as an inaccessible field or a restarted virtual chain in a base class.
func uncheckedAccessor(class runtime.IClassInfo, name string) (types.PropAccessKind, string, types.PropertyStorageKind, bool) {
	key := ident.Normalize(name)
	for current := class; current != nil; current = current.GetParent() {
		metadata := current.GetMetadata()
		if metadata == nil {
			continue
		}
		owner := current.GetName()
		if metadata.Fields[key] != nil {
			return types.PropAccessField, owner, types.PropStorageField, false
		}
		for field := range metadata.ClassVars {
			if ident.Equal(field, name) {
				return types.PropAccessField, owner, types.PropStorageClassVar, true
			}
		}
		for field := range metadata.Constants {
			if ident.Equal(field, name) {
				return types.PropAccessField, owner, types.PropStorageConstant, true
			}
		}
		if metadata.Methods[key] != nil {
			return types.PropAccessMethod, owner, types.PropStorageNone, false
		}
		if metadata.ClassMethods[key] != nil {
			return types.PropAccessMethod, owner, types.PropStorageNone, true
		}
	}
	return types.PropAccessNone, class.GetName(), types.PropStorageNone, false
}

// Index directives must be constants even in an unchecked program. Resolve
// names from storage and evaluate only operations on literal operands. Never
// call script code to probe a directive.
func (e *Evaluator) uncheckedIndexConstant(expr ast.Expression, constants map[string]Value, ctx *ExecutionContext) Value {
	literal := func(operand ast.Expression) ast.Expression {
		value := e.uncheckedIndexConstant(operand, constants, ctx)
		result, _ := propertyLiteral(operand.Pos(), value)
		return result
	}
	switch v := expr.(type) {
	case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.BooleanLiteral, *ast.StringLiteral, *ast.CharLiteral:
		return e.Eval(v, ctx)
	case *ast.GroupedExpression:
		return e.uncheckedIndexConstant(v.Expression, constants, ctx)
	case *ast.Identifier:
		for name, value := range constants {
			if ident.Equal(v.Value, name) {
				return value
			}
		}
		value, _ := ctx.Env().Get(v.Value)
		return value
	case *ast.BinaryExpression:
		folded := *v
		folded.Left, folded.Right = literal(v.Left), literal(v.Right)
		if folded.Left != nil && folded.Right != nil {
			return e.Eval(&folded, ctx)
		}
	case *ast.UnaryExpression:
		folded := *v
		folded.Right = literal(v.Right)
		if folded.Right != nil {
			return e.Eval(&folded, ctx)
		}
	case *ast.CallExpression:
		return indexOrdinalLimit(v)
	}
	return nil
}

func indexOrdinalLimit(v *ast.CallExpression) Value {
	fn, ok := v.Function.(*ast.Identifier)
	if ok && len(v.Arguments) == 1 {
		if id, ok := v.Arguments[0].(*ast.Identifier); ok && ident.Equal(id.Value, "Integer") {
			switch ident.Normalize(fn.Value) {
			case "high":
				return &runtime.IntegerValue{Value: math.MaxInt64}
			case "low":
				return &runtime.IntegerValue{Value: math.MinInt64}
			}
		}
	}
	return nil
}

func propertyLiteral(pos token.Position, value Value) (ast.Expression, any) {
	base := func(kind token.TokenType, text string) ast.BaseNode {
		return ast.BaseNode{Token: token.NewToken(kind, text, pos)}
	}
	switch v := value.(type) {
	case *runtime.IntegerValue:
		return &ast.IntegerLiteral{BaseNode: base(token.INT, strconv.FormatInt(v.Value, 10)), Value: v.Value}, v.Value
	case *runtime.FloatValue:
		return &ast.FloatLiteral{BaseNode: base(token.FLOAT, strconv.FormatFloat(v.Value, 'g', -1, 64)), Value: v.Value}, v.Value
	case *runtime.BooleanValue:
		kind := token.FALSE
		if v.Value {
			kind = token.TRUE
		}
		return &ast.BooleanLiteral{BaseNode: base(kind, strconv.FormatBool(v.Value)), Value: v.Value}, v.Value
	case *runtime.StringValue:
		return &ast.StringLiteral{BaseNode: base(token.STRING, v.Value), Value: v.Value}, v.Value
	}
	return nil, nil
}
