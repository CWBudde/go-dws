package units

import (
	_ "embed"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// RTTIName is the opt-in evaluator unit for script metadata.
const RTTIName = "System.RTTI"

//go:embed rtti.pas
var rttiSource string

// RTTISource returns the checked declarations implemented by the evaluator.
func RTTISource() string { return rttiSource }

// IsScriptRTTI identifies the exact builtin module. A script file or a
// different registered unit with matching function names has no intrinsics.
func (u *Unit) IsScriptRTTI() bool {
	return u != nil && u.Host && ident.Equal(u.Name, RTTIName) && u.Source == rttiSource
}
