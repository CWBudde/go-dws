package runtime

import (
	"math/big"
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
)

func TestBigIntegerValue(t *testing.T) {
	n := new(big.Int).Lsh(big.NewInt(1), 100)
	v := NewBigInteger(n)
	n.SetInt64(8)
	c := CopyValue(v).(*BigIntegerValue)
	if c == v || c.String() != "1267650600228229401496703205376" || KindOf(c) != KindBigInteger || LanguageType(c) != types.BigInteger {
		t.Fatalf("copy: %v (%v, %v)", c, KindOf(c), LanguageType(c))
	}
	c.BigInt().SetInt64(3)
	if c.String() != v.String() || c.BigInt().BitLen() != 101 {
		t.Fatalf("aliased: %v, %v", c, v)
	}
	var zero BigIntegerValue
	if zero.String() != "0" {
		t.Fatalf("zero: %v", zero)
	}
}
