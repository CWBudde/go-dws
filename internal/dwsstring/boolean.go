package dwsstring

import (
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// ToBoolean applies DWScript's String→Boolean cast (StringToBoolean in
// dwsUtils.pas). "true", "yes", "t" and "y" are True in any case, and so is a
// run of digits that contains a nonzero one. Signs, fractions, exponents and
// surrounding spaces are not recognized: '-3', '0.5' and ' 1' are all False.
func ToBoolean(s string) bool {
	if ident.Equal(s, "true") || ident.Equal(s, "t") || ident.Equal(s, "y") || ident.Equal(s, "yes") {
		return true
	}
	return strings.Trim(s, "0123456789") == "" && strings.Trim(s, "0") != ""
}
