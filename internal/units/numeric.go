package units

import (
	_ "embed"
	"fmt"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// MathComplexName identifies the optional complex arithmetic unit.
const MathComplexName = "System.MathComplex"

//go:embed complex.pas
var complexSource string

// MathComplexSource returns the complete, checked DWScript implementation.
func MathComplexSource() string { return complexSource }

// BindNumericConstructor describes the stateless field initializers supplied
// by the installed numeric units. Neither a source file nor a replacement
// routine with the same spelling is eligible for constant evaluation.
func (u *Unit) BindNumericConstructor() error {
	if !u.Host {
		return nil
	}
	if ident.Equal(u.Name, MathComplexName) && u.Source == complexSource {
		return u.bindConstructor("Complex", "Re", "Im")
	}
	return nil
}

func (u *Unit) bindConstructor(name string, fields ...string) error {
	if symbol, ok := u.Symbols.Resolve(name); ok {
		if fn, ok := symbol.Type.(*types.FunctionType); ok && len(fn.Parameters) == len(fields) {
			fn.ConstantFields = fields
			return nil
		}
	}
	return fmt.Errorf("missing numeric constructor %s.%s", u.Name, name)
}
