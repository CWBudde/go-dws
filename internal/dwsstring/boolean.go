package dwsstring

import (
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// ToBoolean applies DWScript's String→Boolean variant cast: recognized
// "true"-ish spellings and non-zero numbers are True, anything else is False.
func ToBoolean(s string) bool {
	s = strings.TrimSpace(s)
	if ident.Equal(s, "true") || ident.Equal(s, "t") || ident.Equal(s, "y") || ident.Equal(s, "yes") {
		return true
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		return f != 0
	}
	return false
}
