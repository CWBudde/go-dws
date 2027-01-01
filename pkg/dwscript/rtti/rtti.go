// Package rtti installs run-time type information for checked DWScript classes.
// It does not inspect Go values or install Delphi RTTI.
package rtti

import (
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// Register makes System.RTTI available implicitly. With an explicit policy
// grant "System.RTTI" in [dwscript.Capabilities.HostUnits] on the running engine.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{Name: units.RTTIName, Source: units.RTTISource(), Implicit: true})
}
