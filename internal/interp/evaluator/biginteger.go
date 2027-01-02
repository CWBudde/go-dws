package evaluator

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/units"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// bigOperand always returns independent storage. Integer operands widen
// directly from int64, including on 32-bit hosts.
func bigOperand(v Value) (*big.Int, bool) {
	switch n := unwrapVariant(v).(type) {
	case *runtime.IntegerValue:
		return big.NewInt(n.Value), true
	case *runtime.BigIntegerValue:
		return n.BigInt(), true
	default:
		return nil, false
	}
}

func (e *Evaluator) evalBigIntegerOp(op string, left, right Value, node ast.Node, ctx *ExecutionContext) Value {
	x, xOK := bigOperand(left)
	y, yOK := bigOperand(right)
	if !xOK || !yOK {
		return e.newError(node, "invalid BigInteger operands for %s", op)
	}
	switch op {
	case "+":
		x.Add(x, y)
	case "-":
		x.Sub(x, y)
	case "*":
		x.Mul(x, y)
	case "div", "mod":
		if y.Sign() == 0 {
			return e.raiseNativeMethodError(errBigIntegerZeroDivisor, node, ctx)
		}
		// The upstream library uses mpz_tdiv_q and mpz_mod. Only the
		// quotient truncates toward zero. The residue is nonnegative.
		if op == "div" {
			x.Quo(x, y)
		} else {
			x.Mod(x, y)
		}
	case "=":
		return &runtime.BooleanValue{Value: x.Cmp(y) == 0}
	case "<>":
		return &runtime.BooleanValue{Value: x.Cmp(y) != 0}
	case "<":
		return &runtime.BooleanValue{Value: x.Cmp(y) < 0}
	case "<=":
		return &runtime.BooleanValue{Value: x.Cmp(y) <= 0}
	case ">":
		return &runtime.BooleanValue{Value: x.Cmp(y) > 0}
	case ">=":
		return &runtime.BooleanValue{Value: x.Cmp(y) >= 0}
	default:
		return e.newError(node, "invalid BigInteger operator %s", op)
	}
	return runtime.NewBigInteger(x)
}

func (e *Evaluator) castBigInteger(arg ast.Expression, ctx *ExecutionContext) Value {
	v := e.Eval(arg, ctx)
	if isError(v) || ctx.Exception() != nil {
		return v
	}
	return e.convertBigInteger(v, arg, ctx)
}

// Conversions from Variant use the same checked rules as explicit casts.
// The stored value must be a BigInteger before any arithmetic can use it.
func (e *Evaluator) convertBigInteger(v Value, node ast.Node, ctx *ExecutionContext) Value {
	if n, ok := bigOperand(v); ok {
		return runtime.NewBigInteger(n)
	}
	switch x := unwrapVariant(v).(type) {
	case *runtime.FloatValue:
		if !math.IsNaN(x.Value) && !math.IsInf(x.Value, 0) {
			n, _ := new(big.Float).SetFloat64(x.Value).Int(nil)
			return runtime.NewBigInteger(n)
		}
	case *runtime.StringValue:
		n, err := parseBigInteger(x.Value, 10)
		if err != nil {
			return e.raiseNativeMethodError(err, node, ctx)
		}
		return n
	}
	return e.raiseNativeException("Invalid conversion to BigInteger", node, ctx)
}

func (e *Evaluator) bigIntegerScalar(n *runtime.BigIntegerValue, target string, node ast.Node, ctx *ExecutionContext) Value {
	x := n.BigInt()
	if target == "integer" && x.IsInt64() {
		return &runtime.IntegerValue{Value: x.Int64()}
	}
	if target == "float" {
		// mpz_get_d drops low-order bits toward zero.
		f, _ := new(big.Float).SetPrec(53).SetMode(big.ToZero).SetInt(x).Float64()
		if !math.IsInf(f, 0) {
			return &runtime.FloatValue{Value: f}
		}
	}
	return e.raiseNativeMethodError(fmt.Errorf("BigInteger outside %s range", target), node, ctx)
}

// MPIR assigns A..Z to 10..35 and a..z to 36..61 for bases above 36.
// Go's math/big uses the opposite order. The translation is its own inverse.
func bigIntegerDigitOrder(s string, base int) string {
	if base <= 36 {
		return s
	}
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		if r >= 'a' && r <= 'z' {
			return r - ('a' - 'A')
		}
		return r
	}, s)
}

func parseBigInteger(s string, base int) (Value, error) {
	// The blob driver builds its first number from an empty digit sequence.
	if s == "" {
		return &runtime.BigIntegerValue{}, nil
	}
	// mpz_set_str ignores whitespace between digits, including in hex.
	s = strings.TrimSpace(s)
	if strings.ContainsAny(s, " \t\r\n\v\f") {
		s = strings.Join(strings.Fields(s), "")
	}
	n, ok := new(big.Int).SetString(bigIntegerDigitOrder(s, base), base)
	if !ok {
		return nil, fmt.Errorf("invalid BigInteger in base %d", base)
	}
	return runtime.NewBigInteger(n), nil
}

func (e *Evaluator) callBigInteger(fn *ast.FunctionDecl, args []Value, ctx *ExecutionContext) Value {
	if err := e.HostAccess().CheckHostUnit(units.BigIntegersName); err != nil {
		return e.newError(fn, "%s", err)
	}
	result, err := bigIntegerFunction(ident.Normalize(fn.Name.Value), args, ctx)
	if err != nil {
		return e.raiseNativeMethodError(err, fn, ctx)
	}
	return result
}

func bigIntegerText(name string, args []Value) (Value, error) {
	base := int64(16)
	if name == "bigintegertostring" || name == "stringtobiginteger" {
		baseArg, err := runtime.ToInteger(args[1])
		if err != nil || baseArg < 2 || baseArg > big.MaxBase {
			return nil, fmt.Errorf("invalid BigInteger base %d", baseArg)
		}
		base = baseArg
	}
	if name == "bigintegertostring" || name == "bigintegertohex" {
		n, ok := bigOperand(args[0])
		if !ok {
			return nil, errors.New("BigInteger expected")
		}
		return &runtime.StringValue{Value: bigIntegerDigitOrder(n.Text(int(base)), int(base))}, nil
	}
	s, ok := unwrapVariant(args[0]).(*runtime.StringValue)
	if !ok {
		return nil, errors.New("String expected")
	}
	if name == "blobfieldtobiginteger" {
		return bigIntegerFromBlob(s.Value), nil
	}
	return parseBigInteger(s.Value, int(base))
}

func bigIntegerFunction(name string, args []Value, ctx *ExecutionContext) (Value, error) {
	switch name {
	case "stringtobiginteger", "hextobiginteger", "blobfieldtobiginteger", "bigintegertostring", "bigintegertohex":
		return bigIntegerText(name, args)
	}
	n, ok := bigOperand(args[0])
	if !ok {
		return nil, errors.New("BigInteger expected")
	}
	switch name {
	case "randombiginteger":
		return randomBigInteger(n, ctx.BigIntegerRandom)
	case "bigintegermodinv", "bigintegermodpow":
		return modularBigInteger(n, args[1:])
	case "bigintegerisprime":
		return bigIntegerIsPrime(n, args[1])
	case "bigintegertoblobparameter":
		return bigIntegerBlob(n), nil
	case "bigintegerbitlength", "bigintegerpopcount", "bigintegertestbit", "bigintegerwithbit":
		return bigIntegerBits(name, n, args[1:])
	default:
		return nil, fmt.Errorf("unknown BigInteger routine %q", name)
	}
}
