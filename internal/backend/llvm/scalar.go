package llvm

import (
	"math"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/llir/llvm/ir/constant"
	"github.com/llir/llvm/ir/enum"
	"github.com/llir/llvm/ir/types"
	"github.com/llir/llvm/ir/value"
)

var integerPredicates = map[ir.Op]enum.IPred{
	ir.OpEq: enum.IPredEQ, ir.OpNe: enum.IPredNE, ir.OpLt: enum.IPredSLT, ir.OpLe: enum.IPredSLE, ir.OpGt: enum.IPredSGT, ir.OpGe: enum.IPredSGE,
}

var realPredicates = map[ir.Op]enum.FPred{
	ir.OpEq: enum.FPredOEQ, ir.OpNe: enum.FPredUNE, ir.OpLt: enum.FPredOLT, ir.OpLe: enum.FPredOLE, ir.OpGt: enum.FPredOGT, ir.OpGe: enum.FPredOGE,
}

func (b *body) constant(in *ir.Instr) value.Value {
	switch v := in.Literal.(type) {
	case bool:
		return constant.NewBool(v)
	case int64:
		return word(v)
	case float64:
		// llir's decimal formatter need not round trip NaNs or negative zero.
		return constant.NewBitCast(word(int64(math.Float64bits(v))), types.Double)
	case string:
		return b.call("DWSText", id(b.slots[in.Result]), b.blob(v), word(int64(len(v))))
	default:
		return word(0)
	}
}

func (b *body) scalar(in *ir.Instr) value.Value {
	arg := in.Args[0]
	x := b.values[arg]
	if in.Op == ir.OpConvert {
		return b.convert(in, x)
	}
	if in.Op == ir.OpNeg {
		if arg.Type == ir.Float {
			return b.block.NewFNeg(x)
		}
		return b.block.NewSub(word(0), x)
	}
	if in.Op == ir.OpNot {
		if arg.Type == ir.Bool {
			return b.block.NewXor(x, constant.NewBool(true))
		}
		return b.block.NewXor(x, word(-1))
	}
	y := b.values[in.Args[1]]
	if arg.Type == ir.Float {
		return b.floating(in, x, y)
	}
	if b.layout.Types[arg.Type].Kind.Reference() {
		return b.reference(in, x, y)
	}
	return b.integer(in, x, y)
}

func (b *body) convert(in *ir.Instr, x value.Value) value.Value {
	from, to := in.Args[0].Type, in.Result.Type
	switch {
	case from == ir.Int && to == ir.Bool:
		return b.block.NewICmp(enum.IPredNE, x, word(0))
	case from == ir.Bool && to == ir.Int:
		return b.block.NewZExt(x, types.I64)
	case from == ir.Int && to == ir.Float:
		return b.block.NewSIToFP(x, types.Double)
	case from == ir.Int && b.layout.Types[to].Kind == rt.Enum, to == ir.Int && b.layout.Types[from].Kind == rt.Enum:
		return x
	}
	b.site(in)
	out := b.call("DWSConvert", id(b.slots[in.Result]), typeID(from), typeID(to), pack(b.block, x))
	b.check()
	return unpack(b.block, out, to)
}

func (b *body) reference(in *ir.Instr, x, y value.Value) value.Value {
	if in.Op == ir.OpAdd {
		b.site(in)
		result := b.call("DWSConcat", id(b.slots[in.Result]), x, y)
		b.check()
		return result
	}
	if in.Args[0].Type == ir.String {
		return b.block.NewICmp(integerPredicates[in.Op], b.call("DWSTextCompare", x, y), word(0))
	}
	eq := b.call("DWSEqual", typeID(in.Args[0].Type), x, y)
	pred := enum.IPredNE
	if in.Op == ir.OpNe {
		pred = enum.IPredEQ
	}
	return b.block.NewICmp(pred, eq, index(0))
}

func (b *body) floating(in *ir.Instr, x, y value.Value) value.Value {
	switch in.Op {
	case ir.OpAdd:
		return b.block.NewFAdd(x, y)
	case ir.OpSub:
		return b.block.NewFSub(x, y)
	case ir.OpMul:
		return b.block.NewFMul(x, y)
	case ir.OpCheckedDiv:
		b.faultIf(in, b.block.NewFCmp(enum.FPredOEQ, y, constant.NewFloat(types.Double, 0)), 1)
	case ir.OpDiv:
	default:
		return b.block.NewFCmp(realPredicates[in.Op], x, y)
	}
	return b.block.NewFDiv(x, y)
}

func (b *body) integer(in *ir.Instr, x, y value.Value) value.Value {
	switch in.Op {
	case ir.OpAdd:
		return b.block.NewAdd(x, y)
	case ir.OpSub:
		return b.block.NewSub(x, y)
	case ir.OpMul:
		return b.block.NewMul(x, y)
	case ir.OpAnd:
		return b.block.NewAnd(x, y)
	case ir.OpOr:
		return b.block.NewOr(x, y)
	case ir.OpXor:
		return b.block.NewXor(x, y)
	case ir.OpIntDiv, ir.OpMod:
		return b.quotient(in, x, y)
	case ir.OpShl, ir.OpShr:
		return b.shift(in, x, y)
	default:
		return b.block.NewICmp(integerPredicates[in.Op], x, y)
	}
}

func (b *body) faultIf(in *ir.Instr, cond value.Value, code int) {
	fault, next := b.out.NewBlock(""), b.out.NewBlock("")
	b.block.NewCondBr(cond, fault, next)
	b.block = fault
	b.site(in)
	b.call("DWSFault", index(code))
	b.block.NewBr(b.handler)
	b.block = next
}

// Both sdiv and srem are undefined for MinInt64 / -1. Avoid evaluating
// either with that divisor and use wrapping subtraction for the quotient.
func (b *body) quotient(in *ir.Instr, x, y value.Value) value.Value {
	b.faultIf(in, b.block.NewICmp(enum.IPredEQ, y, word(0)), 1)
	neg := b.block.NewICmp(enum.IPredEQ, y, word(-1))
	divisor := b.block.NewSelect(neg, word(1), y)
	if in.Op == ir.OpMod {
		return b.block.NewSRem(x, divisor)
	}
	return b.block.NewSelect(neg, b.block.NewSub(word(0), x), b.block.NewSDiv(x, divisor))
}

func (b *body) shift(in *ir.Instr, x, y value.Value) value.Value {
	b.faultIf(in, b.block.NewICmp(enum.IPredSLT, y, word(0)), 2)
	wide := b.block.NewICmp(enum.IPredSGE, y, word(64))
	count := b.block.NewSelect(wide, word(63), y)
	if in.Op == ir.OpShr {
		return b.block.NewAShr(x, count)
	}
	return b.block.NewSelect(wide, word(0), b.block.NewShl(x, count))
}
