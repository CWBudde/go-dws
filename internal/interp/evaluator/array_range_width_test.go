package evaluator

import (
	"math"
	"testing"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestExpandArrayRangeElement_IntegerWidth(t *testing.T) {
	for _, tt := range []struct {
		name        string
		first, last int64
	}{
		{"ascending across MaxInt32", math.MaxInt32, math.MaxInt32 + 1},
		{"descending across MaxInt32", math.MaxInt32 + 1, math.MaxInt32},
		{"ending at MaxInt64", math.MaxInt64 - 1, math.MaxInt64},
		{"ending at MinInt64", math.MinInt64 + 1, math.MinInt64},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expr := &ast.RangeExpression{
				Start:    &ast.IntegerLiteral{Value: tt.first},
				RangeEnd: &ast.IntegerLiteral{Value: tt.last},
			}
			got, errVal := createTestEvaluator().expandArrayRangeElement(expr, createTestContext())
			if errVal != nil {
				t.Fatalf("unexpected range error: %v", errVal)
			}
			if len(got) != 2 {
				t.Fatalf("got %d elements, want 2", len(got))
			}
			for i, want := range []int64{tt.first, tt.last} {
				v, ok := got[i].(*runtime.IntegerValue)
				if !ok || v.Value != want {
					t.Errorf("element %d = %v, want Integer %d", i, got[i], want)
				}
			}
		})
	}
}

func TestExpandArrayRangeElement_TooLarge(t *testing.T) {
	for _, tt := range []struct {
		name        string
		first, last int64
	}{
		{"one past limit", 0, 1025},
		{"full span", math.MinInt64, math.MaxInt64},
		{"descending full span", math.MaxInt64, math.MinInt64},
	} {
		t.Run(tt.name, func(t *testing.T) {
			expr := &ast.RangeExpression{
				Start:    &ast.IntegerLiteral{Value: tt.first},
				RangeEnd: &ast.IntegerLiteral{Value: tt.last},
			}
			got, errVal := createTestEvaluator().expandArrayRangeElement(expr, createTestContext())
			if err, ok := errVal.(*runtime.ErrorValue); !ok || err.Message != "Range is too large" || got != nil {
				t.Fatalf("got %d elements and error %v, want only Range is too large", len(got), errVal)
			}
		})
	}
}
