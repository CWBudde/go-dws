package evaluator

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"math/bits"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// bigIntegerBits operates on a private working copy. A var helper installs
// the result only after the operation has succeeded.
func bigIntegerBits(name string, n *big.Int, args []Value) (Value, error) {
	switch name {
	case "bigintegerbitlength":
		return &runtime.IntegerValue{Value: int64(n.BitLen())}, nil
	case "bigintegerpopcount":
		// MPIR counts a negative value's infinite sign extension as all
		// ones in an unsigned count, returned by DWScript as a signed Integer.
		if n.Sign() < 0 {
			return &runtime.IntegerValue{Value: -1}, nil
		}
		var count int64
		for _, word := range n.Bits() {
			count += int64(bits.OnesCount(uint(word)))
		}
		return &runtime.IntegerValue{Value: count}, nil
	}
	index, err := runtime.ToInteger(args[0])
	if err != nil || index < 0 {
		return nil, fmt.Errorf("invalid bit index %d", index)
	}
	if name == "bigintegertestbit" {
		// Avoid narrowing a far-away read to int on a 32-bit host.
		set := n.Sign() < 0
		if index < int64(n.BitLen()) {
			set = n.Bit(int(index)) != 0
		}
		return &runtime.BooleanValue{Value: set}, nil
	}
	// A write could otherwise trigger an unbounded allocation. Keep
	// bit lengths representable on both supported host architectures.
	if index >= math.MaxInt32 {
		return nil, fmt.Errorf("invalid bit index %d", index)
	}
	value, ok := unwrapVariant(args[1]).(*runtime.BooleanValue)
	if !ok {
		return nil, errors.New("expected a Boolean bit value")
	}
	var bit uint
	if value.Value {
		bit = 1
	}
	return runtime.NewBigInteger(n.SetBit(n, int(index), bit)), nil
}

// BigInteger blobs carry the unsigned magnitude in network byte order.
// An FF prefix is a negative sign. A leading FF in a positive magnitude
// needs a 00 escape. Zero has an empty payload.
func bigIntegerBlob(n *big.Int) Value {
	data := n.Bytes()
	if n.Sign() < 0 {
		data = append([]byte{0xff}, data...)
	} else if len(data) > 0 && data[0] == 0xff {
		data = append([]byte{0}, data...)
	}
	return runtime.BoxVariant(&runtime.StringValue{Value: runtime.BytesToDataString(data)})
}

func bigIntegerFromBlob(s string) Value {
	data := runtime.DataStringToBytes(s)
	negative := len(data) > 0 && data[0] == 0xff
	if negative {
		data = data[1:]
	}
	// SetBytes already ignores leading zeros, including a positive escape.
	n := new(big.Int).SetBytes(data)
	if negative {
		n.Neg(n)
	}
	return runtime.NewBigInteger(n)
}
