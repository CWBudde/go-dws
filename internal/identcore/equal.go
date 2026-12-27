// Package ident implements the comparison shared by pkg/ident and
// compiler-generated programs that build in an isolated Go module.
package ident

import "strings"

// Equal reports whether two identifiers match under Unicode case folding.
func Equal(a, b string) bool { return strings.EqualFold(a, b) }
