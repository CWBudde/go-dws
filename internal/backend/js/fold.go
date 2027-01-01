package js

import "github.com/cwbudde/go-dws/internal/ir"

// Substitute only scalar operations known to complete without throwing.
// Never fold a load, a call or a write. In particular a checked operation
// must still run at its original position even if nothing reads the result.
func (e *emitter) fold(in *ir.Instr) *ir.Instr {
	var value any
	switch in.Op {
	case ir.OpConst:
		e.constants[in.Result] = in.Literal
	case ir.OpNeg:
		switch n := e.constants[in.Args[0]].(type) {
		case int64:
			value = -n
		case float64:
			value = -n
		}
	case ir.OpShl, ir.OpShr:
		value = foldShift(in.Op, e.constants[in.Args[0]], e.constants[in.Args[1]])
	case ir.OpAdd, ir.OpSub, ir.OpMul:
		a, b := e.constants[in.Args[0]], e.constants[in.Args[1]]
		switch in.Result.Type {
		case ir.Int:
			value = foldNumbers[int64](in.Op, a, b)
		case ir.Float:
			value = foldNumbers[float64](in.Op, a, b)
		}
	}
	if value == nil {
		return in
	}
	e.constants[in.Result] = value
	return &ir.Instr{Op: ir.OpConst, Literal: value, Result: in.Result, Pos: in.Pos}
}

func foldShift(op ir.Op, left, right any) any {
	x, ok := left.(int64)
	n, known := right.(int64)
	if !ok || !known || n < 0 {
		return nil
	}
	// At 64 bits and beyond only zeros or sign-extension bits remain.
	// Keep the full count even when compiling on a 32-bit host.
	if op == ir.OpShr {
		return x >> n
	}
	return x << n
}

func foldNumbers[T int64 | float64](op ir.Op, left, right any) any {
	x, ok := left.(T)
	y, both := right.(T)
	if !ok || !both {
		return nil
	}
	switch op {
	case ir.OpAdd:
		return x + y
	case ir.OpSub:
		return x - y
	case ir.OpMul:
		return x * y
	default:
		return nil
	}
}
