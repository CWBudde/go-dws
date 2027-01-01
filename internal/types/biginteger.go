package types

// BigIntegerType is the arbitrary-precision signed integer in the optional
// System.BigIntegers unit. It is intentionally outside ordinary numeric
// promotion, which only understands Integer and Float.
type BigIntegerType struct{}

// BigInteger is exported to a program only by the installed numeric unit.
var BigInteger = &BigIntegerType{}

// String returns the DWScript type name.
func (*BigIntegerType) String() string { return "BigInteger" }

// TypeKind distinguishes arbitrary-precision integers from Integer.
func (*BigIntegerType) TypeKind() string { return "BIG_INTEGER" }

// Equals accepts aliases of BigInteger.
func (*BigIntegerType) Equals(other Type) bool {
	_, ok := GetUnderlyingType(other).(*BigIntegerType)
	return ok
}
