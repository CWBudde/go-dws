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

// Math3DName identifies the optional vector arithmetic unit.
const Math3DName = "System.Math3D"

//go:embed vector.pas
var vectorSource string

// Math3DSource returns the complete, checked DWScript implementation.
func Math3DSource() string { return vectorSource }

// BindNumericConstructor describes the stateless field initializers supplied
// by the installed numeric units. Neither a source file nor a replacement
// routine with the same spelling is eligible for constant evaluation.
func (u *Unit) BindNumericConstructor() error {
	if !u.Host {
		return nil
	}
	switch {
	case ident.Equal(u.Name, Math3DName) && u.Source == vectorSource:
		return u.bindConstructor("Vector", "X", "Y", "Z", "W")
	case ident.Equal(u.Name, MathComplexName) && u.Source == complexSource:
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

// BigIntegersName identifies the opt-in arbitrary-precision integer unit.
const BigIntegersName = "System.BigIntegers"

//go:embed biginteger.pas
var bigIntegersSource string

// BigIntegersSource returns the declarations bound to numeric intrinsics.
func BigIntegersSource() string { return bigIntegersSource }

// IsBigIntegers requires the exact host declaration. File units and replacement
// sources cannot add the intrinsic scalar type or call its native routines.
func (u *Unit) IsBigIntegers() bool {
	return u != nil && u.Host && ident.Equal(u.Name, BigIntegersName) && u.Source == bigIntegersSource
}
