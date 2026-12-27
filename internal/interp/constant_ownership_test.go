package interp

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
)

// An index operand holds its container for the statement. Taking the first
// reference visits every element, so a declared constant must already own its
// storage or each read of a lookup table costs its whole length.
func TestDeclaredConstantsOwnElements(t *testing.T) {
	for name, source := range map[string]string{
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

type outputHook func()

func (hook outputHook) Write(p []byte) (int, error) {
	hook()
	return len(p), nil
}

// A global constant is released when the program ends, so inspect it while
// the program writes its output.
func TestGlobalConstantOwnsElements(t *testing.T) {
	program := parser.New(lexer.New("const A: array[0..2] of Integer = [1, 2, 3]; PrintLn(A[1]);")).ParseProgram()
	var interp *Interpreter
	checked := false
	interp = New(outputHook(func() {
		value, _ := interp.ctx.Env().Get("A")
		array, ok := value.(*runtime.ArrayValue)
		if !ok {
			t.Errorf("constant is %T", value)
			return
		}
		if !array.OwnsElements() {
			t.Error("constant array does not own its elements")
		}
		checked = true
	}))
	if value := interp.Eval(program); isError(value) {
		t.Fatal(value)
	}
	if !checked {
		t.Fatal("constant was never inspected")
	}
}
