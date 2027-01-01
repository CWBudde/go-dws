package js

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/backend/js/stringlib"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// inlineMagic expands selected dwsJSRTL magic signatures. SSA already
// materialized all argument expressions, conversions and loads in order.
// Reusing a local or a literal cannot repeat the source expression.
func inlineMagic(fn *ir.Function, args []string, pos token.Position) string {
	if len(fn.Params) != 1 {
		return ""
	}
	x := args[0]
	switch (unarySignature{ident.Normalize(fn.Name), fn.Params[0].Type, fn.Return}) {
	case unarySignature{"odd", ir.Int, ir.Bool}:
		return "((" + x + " & 1n) !== 0n)"
	case unarySignature{"abs", ir.Int, ir.Int}:
		return "(" + x + " < 0n ? $i64(-(" + x + ")) : " + x + ")"
	case unarySignature{"floor", ir.Float, ir.Int}:
		return "$trunc(Math.floor(" + x + "))"
	case unarySignature{"ceil", ir.Float, ir.Int}:
		return "$trunc(Math.ceil(" + x + "))"
	case unarySignature{"hextoint", ir.String, ir.Int}:
		// Thirteen hex digits fit in 52 bits. Only use parseInt when
		// the entire string is a digit sequence it can represent exactly.
		// Keep the checked parser for signs, prefixes, wider integers and
		// errors, including the original call position.
		if fallback, ok := stringlib.Call(fn, args, pos); ok {
			return fmt.Sprintf("(/^[0-9a-fA-F]{1,13}$/.test(%s) ? BigInt(parseInt(%s, 16)) : %s)", x, x, fallback)
		}
	}
	return ""
}
