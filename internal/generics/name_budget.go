package generics

import (
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/token"
)

// nameBudget bounds the type arguments copied into one cloned declaration.
// A template can repeat a parameter, so copying a structured argument for each
// use could multiply its size before the resulting name is ever checked.
type nameBudget struct {
	// exceededAt is the parameter use that no longer fit, once left is negative.
	exceededAt token.Position
	left       int
}

// allows charges the copy of arg that replaces the parameter use at pos. Plain
// names are free, because all their copies share one string.
func (b *nameBudget) allows(arg ast.TypeExpression, pos token.Position) bool {
	if b == nil {
		return true
	}
	if named, ok := arg.(*ast.TypeAnnotation); ok && len(named.TypeArgs) == 0 && named.InlineType == nil {
		return true
	}
	if b.left < 0 {
		return false
	}
	if b.left = chargeNames(arg, b.left); b.left < 0 {
		b.exceededAt = pos
		return false
	}
	return true
}

// chargeNames subtracts the bytes of all names in expr from left. It stops soon
// after the result turns negative, so the cost stays within the budget however
// large expr is. Punctuation and keywords are free. They add only a small
// constant for each name.
func chargeNames(expr ast.TypeExpression, left int) int {
	if expr == nil || left < 0 {
		return left
	}
	ast.Inspect(expr, func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.TypeAnnotation:
			left -= len(n.Name)
		case *ast.Identifier:
			left -= len(n.Value)
		}
		return left >= 0
	})
	return left
}
