// Package mathcomplex provides DWScript complex numbers.
package mathcomplex

import (
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Register installs System.MathComplex as an implicit unit. With an explicit
// policy, grant System.MathComplex in [dwscript.Capabilities.HostUnits].
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{Name: units.MathComplexName, Source: units.MathComplexSource(), Implicit: true})
}
