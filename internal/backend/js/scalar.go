package js

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js/datelib"
	"github.com/cwbudde/go-dws/internal/backend/js/mathlib"
	"github.com/cwbudde/go-dws/internal/backend/js/stringlib"
	"github.com/cwbudde/go-dws/internal/backend/js/variantlib"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed runtime.js
var runtimeJS string

var binaryOps = map[ir.Op]string{
	ir.OpAdd: "+", ir.OpSub: "-", ir.OpMul: "*", ir.OpDiv: "/", ir.OpCheckedDiv: "/",
	ir.OpAnd: "&", ir.OpOr: "|", ir.OpXor: "^",
	ir.OpEq: "===", ir.OpNe: "!==", ir.OpLt: "<", ir.OpLe: "<=", ir.OpGt: ">", ir.OpGe: ">=",
}

var boolOps = map[ir.Op]string{ir.OpAnd: "&&", ir.OpOr: "||", ir.OpXor: "!=="}

// expression receives verified operands, already evaluated in instruction order.
// BigInt preserves precision but needs narrowing after potentially overflowing operations.
func expression(in *ir.Instr, args []string) (string, error) {
	if (in.Op < ir.OpAdd || in.Op > ir.OpConvert) && in.Op != ir.OpLen {
		return "", fmt.Errorf("%w: operation %s", backend.ErrUnsupported, in.Op)
	}
	from, to := in.Args[0].Type, in.Result.Type
	if !scalarOperands(in.Op, from, to) {
		return "", fmt.Errorf("%w: %s on non-scalar type or Variant comparison", backend.ErrUnsupported, in.Op)
	}
	if len(args) == 1 {
		return unaryExpression(in, args[0]), nil
	}
	x, y := args[0], args[1]
	if from == ir.Int {
		return integerExpression(in, x, y), nil
	}
	if in.Op == ir.OpCheckedDiv {
		y = checked("$divisor", y, in.Pos)
	}
	op := binaryOps[in.Op]
	if alt := boolOps[in.Op]; from == ir.Bool && alt != "" {
		op = alt
	}
	return x + " " + op + " " + y, nil
}

func scalarOperands(op ir.Op, from, to ir.Type) bool {
	if from == ir.Exception {
		return op == ir.OpEq || op == ir.OpNe
	}
	return from <= ir.Variant && to <= ir.Variant && (from != ir.Variant || op == ir.OpConvert)
}

func checked(helper, arg string, pos token.Position) string {
	return fmt.Sprintf("%s(%s, %d, %d)", helper, arg, pos.Line, pos.Column)
}

func integerExpression(in *ir.Instr, x, y string) string {
	switch in.Op {
	case ir.OpIntDiv:
		return "$i64(" + x + " / " + checked("$divisor", y, in.Pos) + ")"
	case ir.OpMod:
		return x + " % " + checked("$divisor", y, in.Pos)
	case ir.OpShl:
		return "$i64(" + x + " << " + checked("$shift", y, in.Pos) + ")"
	case ir.OpShr:
		return x + " >> " + checked("$shift", y, in.Pos)
	}
	expr := x + " " + binaryOps[in.Op] + " " + y
	switch in.Op {
	case ir.OpAdd, ir.OpSub, ir.OpMul:
		return "$i64(" + expr + ")"
	}
	return expr
}

func unaryExpression(in *ir.Instr, x string) string {
	switch in.Op {
	case ir.OpNeg:
		if in.Result.Type == ir.Int {
			return "$i64(-(" + x + "))"
		}
		return "-(" + x + ")"
	case ir.OpNot:
		if in.Result.Type == ir.Int {
			return "~" + x
		}
		return "!" + x
	case ir.OpLen:
		return "BigInt(" + x + ".length)"
	default: // OpConvert
		switch in.Result.Type {
		case ir.Int:
			return checked("$integer", x, in.Pos)
		case ir.Float:
			return checked("$float", x, in.Pos)
		case ir.String:
			return "$text(" + x + ")"
		case ir.Bool:
			return "$boolean(" + x + ")"
		default:
			return x // boxing a scalar as Variant preserves its JS type
		}
	}
}

// A builtin declaration is type-checked against its call sites by ir.Verify,
// but only the runtime knows which declarations it implements.
func builtin(fn *ir.Function, args []string, pos token.Position) (string, error) {
	name := ident.Normalize(fn.Name)
	switch name {
	case "print", "println":
		if fn.Return == ir.Void && scalarParams(fn) {
			return printCall(args, name == "println"), nil
		}
	case "copy", "string.copy":
		if signature(fn, ir.String, ir.String, ir.Int) || signature(fn, ir.String, ir.String, ir.Int, ir.Int) {
			return fmt.Sprintf("$copy(%t, %s)", name == "string.copy", strings.Join(args, ", ")), nil
		}
	case "currentstacktrace":
		if signature(fn, ir.String) {
			return fmt.Sprintf("$trace(%d, %d)", pos.Line, pos.Column), nil
		}
	case "pi":
		if signature(fn, ir.Float) {
			return "Math.PI", nil
		}
	case "floattostr":
		if signature(fn, ir.String, ir.Float, ir.Int) {
			return "$fixed(" + args[0] + ", " + args[1] + ")", nil
		}
	}
	if len(fn.Params) == 1 {
		key := unarySignature{name, fn.Params[0].Type, fn.Return}
		if code := unaryCall(key, args[0], pos); code != "" {
			return code, nil
		}
	}
	return libraryCall(fn, args, pos)
}

func libraryCall(fn *ir.Function, args []string, pos token.Position) (string, error) {
	switch ident.Normalize(fn.Name) {
	case "variant.null":
		if signature(fn, ir.Variant) {
			return "null", nil
		}
	case "variant.nil", "variant.unassigned":
		if signature(fn, ir.Variant) {
			if ident.Equal(fn.Name, "variant.nil") {
				return "($nativeVariants ? $variantNil : undefined)", nil
			}
			return "($nativeVariants ? $explicitUnassigned : undefined)", nil
		}
	case "exception.create":
		if signature(fn, ir.Exception, ir.String, ir.String) {
			return fmt.Sprintf("new $ScriptError(%s, %d, %d, %s)", args[1], pos.Line, pos.Column, args[0]), nil
		}
	case "exception.is":
		if signature(fn, ir.Bool, ir.Exception, ir.String) {
			return "$exceptionIs(" + strings.Join(args, ", ") + ")", nil
		}
	}
	if code, ok := mathlib.Call(fn, args, pos); ok {
		return code, nil
	}
	if code, ok := stringlib.Call(fn, args, pos); ok {
		return code, nil
	}
	if code, ok := datelib.Call(fn, args, pos); ok {
		return code, nil
	}
	if code, ok := variantlib.Call(fn, args, pos); ok {
		return code, nil
	}
	return "", fmt.Errorf("%w: builtin %q with this signature", backend.ErrUnsupported, fn.Name)
}

func signature(fn *ir.Function, result ir.Type, params ...ir.Type) bool {
	if fn.Return != result || len(fn.Params) != len(params) {
		return false
	}
	for i, typ := range params {
		if fn.Params[i].Type != typ {
			return false
		}
	}
	return true
}

func scalarParams(fn *ir.Function) bool {
	for _, p := range fn.Params {
		if p.Type > ir.Variant {
			return false
		}
	}
	return true
}

func printCall(args []string, newline bool) string {
	parts := make([]string, 0, len(args)+1)
	for _, arg := range args {
		parts = append(parts, "$printText("+arg+")")
	}
	if newline {
		parts = append(parts, `"\n"`)
	}
	if len(parts) == 0 {
		return `$write("")`
	}
	return "$write(" + strings.Join(parts, " + ") + ")"
}

type unarySignature struct {
	name     string
	from, to ir.Type
}

var helpers = map[unarySignature]string{
	{"variant.truthy", ir.Variant, ir.Bool}: "$truthy",
	{"inttostr", ir.Int, ir.String}:         "$text",
	{"booltostr", ir.Bool, ir.String}:       "$text",
	{"floattostr", ir.Float, ir.String}:     "$text",
	{"string", ir.Variant, ir.String}:       "$text",
	{"string", ir.Bool, ir.String}:          "$text",
	{"string", ir.Int, ir.String}:           "$text",
	{"string", ir.Float, ir.String}:         "$text",
	{"string", ir.String, ir.String}:        "$text",
	{"ord", ir.Bool, ir.Int}:                "BigInt",
	{"round", ir.Float, ir.Int}:             "$round",
	{"trunc", ir.Float, ir.Int}:             "$trunc",
	{"isnan", ir.Float, ir.Bool}:            "Number.isNaN",
}

func unaryCall(sig unarySignature, x string, pos token.Position) string {
	switch sig {
	case unarySignature{"exception.raised", ir.Exception, ir.Exception}:
		return checked("$raised", x, pos)
	case unarySignature{"exception.stacktrace", ir.Exception, ir.String}:
		return "(" + x + "?.trace ?? \"\")"
	case unarySignature{"exception.message", ir.Exception, ir.String}:
		return "$message(" + x + ")"
	case unarySignature{"exception.classname", ir.Exception, ir.String}:
		return "(" + x + "?.className ?? \"Exception\")"
	case unarySignature{"sqrt", ir.Float, ir.Float}:
		return checked("$sqrt", x, pos)
	case unarySignature{"chr", ir.Int, ir.String}:
		return checked("$chr", x, pos)
	case unarySignature{"sqr", ir.Int, ir.Int}:
		return "$i64(" + x + " * " + x + ")"
	case unarySignature{"sqr", ir.Float, ir.Float}:
		return x + " * " + x
	case unarySignature{"ord", ir.Variant, ir.Int}:
		return checked("$variantOrdinal", x, pos)
	case unarySignature{"ord", ir.String, ir.Int}:
		return "BigInt(" + x + ".codePointAt(0) ?? 0)"
	}
	if helper := helpers[sig]; helper != "" {
		return helper + "(" + x + ")"
	}
	return ""
}
