package evaluator

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
)

// Real scripts in internal/interp exercise assignment through the evaluator.
// TestIndexedPropertyWrite, TestMultiIndexPropertyWrite and TestDefaultPropertyWrite
// verify setter dispatch. TestIndexedPropertyReadOnlyError,
// TestIndexedPropertyWriteFieldBackedError, TestIndexedPropertyAssignmentErrors
// and TestIndexedPropertyAssignmentTypeErrors cover invalid writes.

// TestCollectIndices verifies that multi-index expressions are collected correctly
func TestCollectIndices(t *testing.T) {
	tests := []struct {
		expr        *ast.IndexExpression
		name        string
		wantIndices int
	}{
		{
			name: "single index",
			expr: &ast.IndexExpression{
				Left:  &ast.Identifier{Value: "arr"},
				Index: &ast.IntegerLiteral{Value: 1},
			},
			wantIndices: 1,
		},
		{
			name: "double index",
			expr: &ast.IndexExpression{
				Left: &ast.IndexExpression{
					Left:  &ast.Identifier{Value: "arr"},
					Index: &ast.IntegerLiteral{Value: 1},
				},
				Index: &ast.IntegerLiteral{Value: 2},
			},
			wantIndices: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			base, indices := CollectIndices(tt.expr)

			if base == nil {
				t.Fatal("expected base, got nil")
			}

			if len(indices) != tt.wantIndices {
				t.Errorf("CollectIndices() got %d indices, want %d", len(indices), tt.wantIndices)
			}
		})
	}
}
