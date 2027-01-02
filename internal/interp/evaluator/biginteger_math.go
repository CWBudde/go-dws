package evaluator

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"math/big"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// modularBigInteger accepts either (modulus) for ModInv or
// (exponent, modulus) for ModPow. Zero must never enter math/big.Exp,
// which would treat it as a request for unbounded exponentiation.
func modularBigInteger(n *big.Int, args []Value) (Value, error) {
	modulus, ok := bigOperand(args[len(args)-1])
	if !ok {
		return nil, errors.New("expected a BigInteger modulus")
	}
	if modulus.Sign() == 0 {
		return nil, errBigIntegerZeroDivisor
	}
	modulus.Abs(modulus)
	if len(args) == 1 {
		inverse := new(big.Int).ModInverse(n, modulus)
		// ModInv indicates a nonexistent inverse with zero in DWScript.
		if inverse == nil {
			return &runtime.BigIntegerValue{}, nil
		}
		return runtime.NewBigInteger(inverse), nil
	}
	exponent, ok := bigOperand(args[0])
	if !ok {
		return nil, errors.New("expected an integer exponent")
	}
	// Reduce a negative base before Exp. In Go 1.24 a negative odd
	// exponent can otherwise apply the sign again after inversion.
	if n.Sign() < 0 {
		n.Mod(n, modulus)
	}
	result := new(big.Int).Exp(n, exponent, modulus)
	if result == nil {
		return nil, errors.New("no modular inverse for negative exponent")
	}
	return runtime.NewBigInteger(result), nil
}

// Keep the script's division diagnostic consistent across arithmetic helpers.
var errBigIntegerZeroDivisor = errors.New("Division by zero") //nolint:staticcheck // DWScript message.

func bigIntegerIsPrime(n *big.Int, prob Value) (Value, error) {
	rounds, err := runtime.ToInteger(prob)
	// Bound the caller-controlled iteration count before converting to int.
	const maxRounds = 256
	if err != nil || rounds < 0 || rounds > maxRounds {
		return nil, fmt.Errorf("invalid primality check count %d (expected 0..%d)", rounds, maxRounds)
	}
	return &runtime.BooleanValue{Value: n.ProbablyPrime(int(rounds))}, nil
}

// RandomBigInteger uses an independent, uniformly sampled interval. The
// original library returns zero for empty and singleton ranges.
func randomBigInteger(limit *big.Int, source io.Reader) (Value, error) {
	if limit.Cmp(big.NewInt(1)) <= 0 {
		return &runtime.BigIntegerValue{}, nil
	}
	if source == nil {
		return nil, errors.New("missing BigInteger random source")
	}
	n, err := rand.Int(source, limit)
	if err != nil {
		return nil, fmt.Errorf("drawing BigInteger: %w", err)
	}
	return runtime.NewBigInteger(n), nil
}
