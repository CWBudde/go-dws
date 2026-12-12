package semantic

import (
	"fmt"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Like CheckGenericParameters, compare names in declaration order. Even an
// invalid name consumes its slot, allowing the method to bind by position.
func (a *Analyzer) checkGenericMethodHeader(check *ast.GenericMethodCheck) {
	fn := check.Header
	params := check.Parameters
	for i, name := range fn.ClassTypeParams {
		if i >= len(fn.ClassTypeParamPositions) {
			break
		}
		pos := fn.ClassTypeParamPositions[i]
		if i >= len(params) {
			a.addStructuredError(NewGenericError(pos, `">" expected`))
			break
		}
		if !ident.Equal(name, params[i]) {
			a.addStructuredError(NewGenericError(pos, fmt.Sprintf("%s expected but %s found", params[i], name)))
		} else {
			a.addCaseMismatchHint(name, params[i], pos)
		}
	}
	if len(fn.ClassTypeParams) < len(params) {
		a.addStructuredError(NewGenericError(fn.ClassTypeParamEnd, "Name expected"))
	}
	if check.Duplicate {
		a.addStructuredError(NewGenericError(fn.HeaderEndPos, errMethodAlreadyExists(fn.Name.Value).Error()))
	}
}
