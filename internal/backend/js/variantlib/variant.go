// Package variantlib emits typed JavaScript calls for DWScript Variants.
package variantlib

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed runtime.js
var runtimeJS string

// Runtime selects DWScript Variant semantics or the upstream JS comparison
// profile once for the generated program.
func Runtime(native bool) string {
	return fmt.Sprintf("const $nativeVariants = %t;\n", native) + runtimeJS
}

type signature struct {
	name                  string
	result, first, second ir.Type
}

type helper struct {
	name, operator string
	positioned     bool
}

var helpers = signatures()

// Auto-boxing preserves the JS representation of every scalar type. Explicit
// signature keys also exclude user types, which require the module's layouts.
func signatures() map[signature]helper {
	const (
		variant = ir.Variant
		integer = ir.Int
		boolean = ir.Bool
		str     = ir.String
		float   = ir.Float
	)
	calls := map[signature]helper{
		{"variant.jsonparse", variant, str, 0}:          {name: "$variantJSON", positioned: true},
		{"variant.nativeparse", variant, str, 0}:        {name: "$nativeJSON", positioned: true},
		{"variant.lengthmember", variant, variant, str}: {name: "$lengthMember"},
		{"variant.index", variant, variant, integer}:    {name: "$variantIndex"},
		{"variant.index", variant, variant, str}:        {name: "$variantIndex"},
		{"variant.neg", variant, variant, 0}:            {name: "$variantNeg", positioned: true},
		{"variant.not", variant, variant, 0}:            {name: "$variantNot", positioned: true},
		{"variant.not", boolean, variant, 0}:            {name: "$variantLogicalNot"},
		{"variant.box", variant, variant, 0}:            {name: "$variantBox"},
		{"variant.result", variant, variant, 0}:         {name: "$variantResult"},
		{"variant.assign", variant, variant, variant}:   {name: "$variantAssign"},
		{"inttostr", str, variant, 0}:                   {name: "$variantIntText", positioned: true},
		{"inttostr", str, variant, integer}:             {name: "$variantIntText", positioned: true},
		{"floattostr", str, variant, 0}:                 {name: "$variantFloatText", positioned: true},
		{"floattostr", str, variant, integer}:           {name: "$variantFloatText", positioned: true},
		{"booltostr", str, variant, 0}:                  {name: "$variantBoolText"},
	}
	for _, t := range []ir.Type{variant, integer, float, boolean, str} {
		calls[signature{"varisnull", boolean, t, 0}] = helper{name: "$variantNull"}
		calls[signature{"varisempty", boolean, t, 0}] = helper{name: "$variantEmpty"}
		calls[signature{"varisclear", boolean, t, 0}] = helper{name: "$variantEmpty"}
		calls[signature{"defined", boolean, t, 0}] = helper{name: "$variantDefined"}
		calls[signature{"varisstr", boolean, t, 0}] = helper{name: "$variantString"}
		calls[signature{"varisarray", boolean, t, 0}] = helper{name: "$variantArray"}
		calls[signature{"varisnumeric", boolean, t, 0}] = helper{name: "$variantNumeric"}
		calls[signature{"vartype", integer, t, 0}] = helper{name: "$variantType"}
		calls[signature{"vartostr", str, t, 0}] = helper{name: "$variantText"}
		calls[signature{"vartoint", integer, t, 0}] = helper{name: "$variantInt", positioned: true}
		calls[signature{"vartointdef", integer, t, integer}] = helper{name: "$variantIntDef"}
		calls[signature{"vartofloat", float, t, 0}] = helper{name: "$variantFloat", positioned: true}
		calls[signature{"vartofloatdef", float, t, float}] = helper{name: "$strVarToFloatDef"}
		calls[signature{"varastype", variant, t, integer}] = helper{name: "$variantAsType", positioned: true}

		for _, op := range strings.Fields("add sub mul div checkeddiv intdiv mod and or xor shl shr") {
			entry := helper{name: "$variantBinary", operator: op, positioned: true}
			calls[signature{"variant." + op, variant, t, variant}] = entry
			calls[signature{"variant." + op, variant, variant, t}] = entry
		}
		for _, op := range strings.Fields("eq ne lt le gt ge strict") {
			entry := helper{name: "$variantCompare", operator: op, positioned: true}
			calls[signature{"variant." + op, boolean, t, variant}] = entry
			calls[signature{"variant." + op, boolean, variant, t}] = entry
		}
	}
	return calls
}

// Call emits an expression for a supported Variant builtin declaration.
// Only the fixed table supplies JavaScript names and operator tokens.
func Call(fn *ir.Function, args []string, pos token.Position) (string, bool) {
	if fn == nil || !fn.Builtin || len(fn.Params) != len(args) || len(args) < 1 || len(args) > 2 {
		return "", false
	}
	key := signature{name: ident.Normalize(fn.Name), result: fn.Return}
	for index, p := range fn.Params {
		if p == nil || p.Type == ir.Invalid {
			return "", false
		}
		if index == 0 {
			key.first = p.Type
		} else {
			key.second = p.Type
		}
	}
	h, ok := helpers[key]
	if !ok {
		return "", false
	}
	prefix := ""
	if h.operator != "" {
		prefix = fmt.Sprintf("%q, ", h.operator)
	}
	if h.positioned {
		prefix += fmt.Sprintf("%d, %d, ", pos.Line, pos.Column)
	}
	return h.name + "(" + prefix + arguments(fn, args, key.name) + ")", true
}

// Preserve the original value for operations that inspect more than the
// scalar payload. Equality distinguishes explicit Unassigned, while NOT
// and boxing distinguish an operator result from a stored Variant.
func arguments(fn *ir.Function, args []string, name string) string {
	unwrap := "$scalar"
	switch name {
	case "vartype", "variant.lengthmember", "variant.not", "variant.box", "variant.assign", "variant.eq", "variant.ne":
		return strings.Join(args, ", ")
	case "vartoint", "vartointdef", "vartofloat", "vartofloatdef", "varastype":
		// VarTo* conversions see the connector type. Explicit casts
		// such as Integer(JSON.Parse('2')) can read the numeric leaf.
		unwrap = "$variantPayload"
	}
	values := make([]string, len(args))
	for i, arg := range args {
		values[i] = arg
		if fn.Params[i].Type == ir.Variant {
			values[i] = unwrap + "(" + arg + ")"
		}
	}
	return strings.Join(values, ", ")
}
