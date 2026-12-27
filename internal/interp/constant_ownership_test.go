package interp

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// An index operand holds its container for the statement. Taking the first
// reference visits every element, so a declared constant must already own its
// storage or each read of a lookup table costs its whole length.
func TestDeclaredConstantsOwnElements(t *testing.T) {
	for name, source := range map[string]string{
		"global":    "const A: array[0..2] of Integer = [1, 2, 3]; A",
		"class":     "type T = class const A: array[0..2] of Integer = [1, 2, 3]; end; T.A",
		"inherited": "type T = class const A: array[0..2] of Integer = [1, 2, 3]; end; type TC = class(T) end; TC.A",
		"record":    "type T = record const A: array[0..2] of Integer = [1, 2, 3]; end; T.A",
		"helper":    "type T = helper for Integer const A: array[0..2] of Integer = [1, 2, 3]; end; Integer.A",
	} {
		t.Run(name, func(t *testing.T) {
			value := testEval(source)
			array, ok := value.(*runtime.ArrayValue)
			if !ok {
				t.Fatalf("constant evaluated to %T: %v", value, value)
			}
			if !array.OwnsElements() {
				t.Fatal("constant array does not own its elements")
			}
		})
	}
}
