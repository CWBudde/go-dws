package ident

import _ "embed"

// Source is the exact comparison implementation compiled into native archives.
//
//go:embed equal.go
var Source string
