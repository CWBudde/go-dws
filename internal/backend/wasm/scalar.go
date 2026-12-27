package wasm

import (
	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/ir"
)

// Wasm numeric opcodes indexed by the operand type, since comparisons
// always produce i32. Integer division, shifts and ordering are signed.
var scalarOps = map[ir.Type]map[ir.Op]byte{
	ir.Int: {
		ir.OpAdd: 0x7c, ir.OpSub: 0x7d, ir.OpMul: 0x7e, ir.OpIntDiv: 0x7f, ir.OpMod: 0x81,
		ir.OpAnd: 0x83, ir.OpOr: 0x84, ir.OpXor: 0x85, ir.OpShl: 0x86, ir.OpShr: 0x87,
		ir.OpEq: 0x51, ir.OpNe: 0x52, ir.OpLt: 0x53, ir.OpGt: 0x55, ir.OpLe: 0x57, ir.OpGe: 0x59,
	},
	ir.Float: {
		ir.OpNeg: 0x9a, ir.OpAdd: 0xa0, ir.OpSub: 0xa1, ir.OpMul: 0xa2, ir.OpDiv: 0xa3, ir.OpCheckedDiv: 0xa3,
		ir.OpEq: 0x61, ir.OpNe: 0x62, ir.OpLt: 0x63, ir.OpGt: 0x64, ir.OpLe: 0x65, ir.OpGe: 0x66,
	},
	ir.Bool: {
		ir.OpNot: 0x45, ir.OpEq: 0x46, ir.OpNe: 0x47,
		ir.OpAnd: 0x71, ir.OpOr: 0x72, ir.OpXor: 0x73,
	},
}

// arithmetic leaves one value on the stack for a verified native operation.
// Returning false leaves the code untouched so the caller can try a host import.
func arithmetic(code *bin.Code, in *ir.Instr, get func(*ir.Value), check func(string)) bool {
	if in.Op < ir.OpAdd || in.Op > ir.OpConvert {
		return false
	}
	x := in.Args[0]
	if in.Op == ir.OpConvert {
		return convertScalar(code, x, in.Result.Type, get)
	}
	if x.Type == ir.Int && (in.Op == ir.OpNeg || in.Op == ir.OpNot) {
		// -x = 0 - x, ~x = -1 xor x. Both wrap at 64 bits.
		code.Op(bin.I64Const)
		if in.Op == ir.OpNeg {
			code.S(0)
			get(x)
			code.Op(scalarOps[ir.Int][ir.OpSub])
		} else {
			code.S(-1)
			get(x)
			code.Op(scalarOps[ir.Int][ir.OpXor])
		}
		return true
	}
	opcode, ok := scalarOps[x.Type][in.Op]
	if !ok {
		return false
	}
	switch in.Op {
	case ir.OpIntDiv, ir.OpShl, ir.OpShr:
		guardedInteger(code, in, get, check, opcode)
	default:
		for _, arg := range in.Args {
			get(arg)
		}
		if in.Op == ir.OpMod || in.Op == ir.OpCheckedDiv {
			check("$divisor")
		}
		code.Op(opcode)
	}
	return true
}

// guardedInteger tests the checked count or divisor once. The normal branch
// can reload both original SSA operands because they are immutable locals.
func guardedInteger(code *bin.Code, in *ir.Instr, get func(*ir.Value), check func(string), opcode byte) {
	x, y := in.Args[0], in.Args[1]
	ops := scalarOps[ir.Int]
	get(y)
	if in.Op == ir.OpIntDiv {
		// i64.div_s traps on MinInt64 / -1. Negation wraps as required.
		check("$divisor")
		code.Op(bin.I64Const)
		code.S(-1)
		code.Op(ops[ir.OpEq], bin.If, bin.I64[0], bin.I64Const)
		code.S(0)
		get(x)
		code.Op(ops[ir.OpSub])
	} else {
		// Wasm masks the count to six bits. A wide shift must instead
		// produce zero (left) or copies of the sign bit (right).
		check("$shift")
		code.Op(bin.I64Const)
		code.S(64)
		code.Op(ops[ir.OpGe], bin.If, bin.I64[0])
		if in.Op == ir.OpShl {
			code.Op(bin.I64Const)
			code.S(0)
		} else {
			get(x)
			code.Op(bin.I64Const)
			code.S(63)
			code.Op(ops[ir.OpShr])
		}
	}
	code.Op(bin.Else)
	get(x)
	get(y)
	code.Op(opcode, bin.End)
}

func convertScalar(code *bin.Code, x *ir.Value, to ir.Type, get func(*ir.Value)) bool {
	switch {
	case x.Type == ir.Int && to == ir.Bool:
		get(x)
		code.Op(0x50, 0x45) // i64.eqz, i32.eqz
	case x.Type == ir.Int && to == ir.Float:
		get(x)
		code.Op(0xb9) // f64.convert_i64_s
	case x.Type == ir.Bool && to == ir.Int:
		get(x)
		code.Op(0xad) // i64.extend_i32_u
	default:
		// Float to Integer uses the host's ties-to-even and overflow rules.
		return false
	}
	return true
}
