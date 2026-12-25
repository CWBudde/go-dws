// Package wasmbin encodes the subset of the WebAssembly binary format used
// by the DWScript emitter, including GC structs and imported exception tags.
package wasmbin

import (
	"encoding/binary"
	"math"
)

// Code holds encoded instructions and their immediates.
type Code []byte

// Op appends opcode bytes, including any fixed single-byte operands.
func (c *Code) Op(b ...byte) { *c = append(*c, b...) }

// U appends an unsigned LEB128 immediate.
func (c *Code) U(v uint32) { *c = binary.AppendUvarint(*c, uint64(v)) }

// S appends a signed LEB128 immediate. The final byte has six value bits
// and one sign bit.
func (c *Code) S(v int64) {
	for v < -64 || v > 63 {
		c.Op(byte(v) | 0x80)
		v >>= 7
	}
	c.Op(byte(v) & 0x7f)
}

// F appends the little-endian IEEE 754 bits of a double.
func (c *Code) F(v float64) { *c = binary.LittleEndian.AppendUint64(*c, math.Float64bits(v)) }

// Type contains the complete binary encoding of a WebAssembly value type.
type Type string

// Numeric value types and nullable host references.
const (
	I32    Type = "\x7f"
	I64    Type = "\x7e"
	F64    Type = "\x7c"
	Extern Type = "\x6f" // externref
)

// Ref returns the nullable reference type for a concrete type index.
// WebAssembly encodes heap types as signed 33-bit integers.
func Ref(index uint32) Type {
	c := Code{0x63} // ref null
	c.S(int64(index))
	return Type(c)
}

// Control instructions. Try and Catch use the legacy exception-handling
// encoding supported by Node.js.
const (
	Unreachable = 0x00
	Block       = 0x02
	Loop        = 0x03
	If          = 0x04
	Else        = 0x05
	Try         = 0x06
	Catch       = 0x07
	Throw       = 0x08
	End         = 0x0b
	Br          = 0x0c
	Return      = 0x0f
	Call        = 0x10
	CallRef     = 0x14
	Empty       = 0x40 // Block type with no parameters or results.
)

// Stack, variable, literal and reference instructions.
const (
	Drop      = 0x1a
	LocalGet  = 0x20
	LocalSet  = 0x21
	GlobalGet = 0x23
	GlobalSet = 0x24
	I32Const  = 0x41
	I64Const  = 0x42
	F64Const  = 0x44
	RefNull   = 0xd0
	RefIsNull = 0xd1
)

// GC is the prefix byte for the following struct subopcodes.
const (
	GC        = 0xfb
	StructNew = 0x00
	StructGet = 0x02
	StructSet = 0x05
)
