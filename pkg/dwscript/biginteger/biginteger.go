// Package biginteger provides opt-in arbitrary-precision integers for DWScript.
package biginteger

import (
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Register installs System.BigIntegers as an implicit unit. With an explicit
// policy, grant System.BigIntegers in [dwscript.Capabilities.HostUnits].
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{Name: units.BigIntegersName, Source: units.BigIntegersSource(), Implicit: true})
}
