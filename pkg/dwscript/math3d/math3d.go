// Package math3d provides DWScript vector arithmetic.
package math3d

import (
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Register installs System.Math3D as an implicit unit. With an explicit
// policy, grant System.Math3D in [dwscript.Capabilities.HostUnits].
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{Name: units.Math3DName, Source: units.Math3DSource(), Implicit: true})
}
