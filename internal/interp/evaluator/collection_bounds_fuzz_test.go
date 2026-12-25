package evaluator

import (
	"fmt"
	"math"
	"testing"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
)

// FuzzCollectionBounds passes full-width indices directly to the collection
// operations. Only the indices vary, so neither input sizes nor the reference
// calculations depend on a potentially enormous count.
func FuzzCollectionBounds(f *testing.F) {
	// Include the public TestEngine_SliceBounds cases and both sides of
	// the signed and unsigned 32-bit boundaries.
	for _, pair := range [][2]int64{
		{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {2, 3}, {4, 1},
		{-2, -1}, {-1, 2}, {0, -1}, {1, -1}, {1, math.MinInt64},
		{2, math.MaxInt64}, {1, math.MaxInt64}, {-1, math.MaxInt64},
		{math.MinInt64, 1}, {math.MinInt64, 3}, {math.MaxInt64, 1},
		{math.MaxInt32, 1}, {math.MaxInt32 + 1, 1}, {math.MinInt32, 1}, {math.MinInt32 - 1, 1},
		{math.MaxUint32, 1}, {1 << 32, 1}, {1<<32 + 1, 1}, {1, 1 << 32},
	} {
		f.Add(pair[0], pair[1])
	}

	f.Fuzz(func(t *testing.T, start, count int64) {
		e := createTestEvaluator()
		ctx := e.builtinContext(createTestContext())
		args := []Value{&runtime.IntegerValue{Value: start}, &runtime.IntegerValue{Value: count}}

		checkStringBounds(t, ctx, start, count)

		// Slice takes an exclusive end instead of a count.
		for _, low := range []int{-2, 2} {
			values := []int64{10, 20}
			src := boundsArray(types.NewStaticArrayType(types.INTEGER, low, low+1), values)
			var want []int64
			for i, v := range values {
				pos := int64(low + i)
				if start <= pos && pos < count {
					want = append(want, v)
				}
			}
			got := builtins.Slice(ctx, []Value{src, args[0], args[1]})
			checkBoundsArray(t, "Slice", got, want)
			checkBoundsArray(t, "Slice source", src, values)
		}

		for _, values := range [][]int64{nil, {10, 20}, {10, 20, 30, 40}} {
			checkDynamicBounds(t, e, values, start, count)
		}
	})
}

func checkStringBounds(t *testing.T, ctx *builtinContext, start, count int64) {
	t.Helper()
	args := []Value{&runtime.IntegerValue{Value: start}, &runtime.IntegerValue{Value: count}}
	for _, s := range []string{"", "abcd", "aé日🚀"} {
		src := &runtime.StringValue{Value: s}
		var want []rune
		for i, r := range []rune(s) {
			pos := int64(i + 1)
			if pos >= start && int64(len(want)) < count {
				want = append(want, r)
			}
		}
		method := ctx.evalStringCopy(src, args, nil)
		if got, ok := method.(*runtime.StringValue); !ok || got.Value != string(want) {
			t.Fatalf("%q.Copy(%d, %d) = %v, want %q", s, start, count, method, string(want))
		}
		// Only the method clamps starts below one to the first character.
		if start < 1 {
			want = nil
		}
		global := builtins.Copy(ctx, []Value{src, args[0], args[1]})
		if got, ok := global.(*runtime.StringValue); !ok || got.Value != string(want) {
			t.Fatalf("Copy(%q, %d, %d) = %v, want %q", s, start, count, global, string(want))
		}
	}
}

func boundsArray(typ *types.ArrayType, values []int64) *runtime.ArrayValue {
	arr := &runtime.ArrayValue{ArrayType: typ}
	for _, v := range values {
		arr.Elements = append(arr.Elements, &runtime.IntegerValue{Value: v})
	}
	return arr
}

func checkBoundsArray(t *testing.T, operation string, got Value, want []int64) {
	t.Helper()
	arr, ok := got.(*runtime.ArrayValue)
	if !ok || len(arr.Elements) != len(want) {
		t.Fatalf("%s = %v, want %v", operation, got, want)
	}
	for i, v := range want {
		if elem, ok := arr.Elements[i].(*runtime.IntegerValue); !ok || elem.Value != v {
			t.Fatalf("%s = %v, want %v", operation, got, want)
		}
	}
}

func checkDynamicBounds(t *testing.T, e *Evaluator, values []int64, start, count int64) {
	t.Helper()
	ctx := createTestContext()
	src := boundsArray(types.NewDynamicArrayType(types.INTEGER), values)
	args := []Value{&runtime.IntegerValue{Value: start}, &runtime.IntegerValue{Value: count}}

	// Select items one at a time without ever forming start+count.
	var selected, remaining []int64
	for i, v := range values {
		if start >= 0 && int64(i) >= start && int64(len(selected)) < count {
			selected = append(selected, v)
		} else {
			remaining = append(remaining, v)
		}
	}

	copied := e.evalArrayCopyMethod(src, args, nil, ctx)
	checkBoundsArray(t, "Array.Copy source", src, values)
	deleted := e.evalArrayDelete(src, args, nil)
	checkBoundsArray(t, "Array.Delete source", src, remaining)

	if start >= 0 && start < int64(len(values)) && count >= 0 {
		checkBoundsArray(t, "Array.Copy", copied, selected)
		if _, ok := deleted.(*runtime.NilValue); !ok || ctx.Exception() != nil {
			t.Fatalf("unexpected Delete result %v or Copy exception %v", deleted, ctx.Exception())
		}
		return
	}

	// Copy raises a catchable exception, while Delete returns an error.
	copyErr, deleteErr := boundsErrors(start, count, len(values))
	exc, ok := ctx.Exception().(*runtime.ExceptionValue)
	if !ok || exc.Message != copyErr+" [line: 0, column: 0]" {
		t.Fatalf("Array.Copy exception = %v, want %q", ctx.Exception(), copyErr)
	}
	if err, ok := deleted.(*runtime.ErrorValue); !ok || err.Message != deleteErr {
		t.Fatalf("Array.Delete = %v, want %q", deleted, deleteErr)
	}
}

func boundsErrors(start, count int64, size int) (string, string) {
	if start >= 0 && start < int64(size) {
		return fmt.Sprintf("Positive count expected (got %d)", count),
			fmt.Sprintf("Array.Delete count must be non-negative, got %d", count)
	}
	bound := "Upper"
	if start < 0 {
		bound = "Lower"
	}
	return fmt.Sprintf("%s bound exceeded! Index %d", bound, start),
		fmt.Sprintf("Array.Delete index %d out of bounds (0..%d)", start, size-1)
}
