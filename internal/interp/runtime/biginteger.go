package runtime

import "math/big"

// BigIntegerValue owns an immutable integer. Its zero value represents 0.
// Never copy a big.Int struct by value or lend out its backing words.
type BigIntegerValue struct {
	n big.Int
}

// NewBigInteger takes a snapshot of n. The caller retains its own copy.
func NewBigInteger(n *big.Int) *BigIntegerValue {
	v := new(BigIntegerValue)
	v.n.Set(n)
	return v
}

// BigInt returns a separate working value, safe as an arithmetic receiver.
func (v *BigIntegerValue) BigInt() *big.Int { return new(big.Int).Set(&v.n) }

// Copy preserves value semantics in aggregates and parameter passing.
func (v *BigIntegerValue) Copy() Value { return NewBigInteger(&v.n) }

// Type returns the run-time type label.
func (*BigIntegerValue) Type() string { return "BIGINTEGER" }

// String formats the full decimal expansion.
func (v *BigIntegerValue) String() string { return v.n.String() }

// ValueKind identifies this representation without relying on type names.
func (*BigIntegerValue) ValueKind() ValueKind { return KindBigInteger }
