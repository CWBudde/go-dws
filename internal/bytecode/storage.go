package bytecode

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// A handle transports a compiled address or aggregate through a typed
// register. Scalar registers keep the evaluator's concrete runtime values.
type handle struct{ payload any }

func (h *handle) Type() string   { return "REFERENCE" }
func (h *handle) String() string { return "<reference>" }

func wrap(v any) runtime.Value {
	switch x := v.(type) {
	case rt.Text:
		return &runtime.StringValue{Value: x.String()}
	case nil, int64, float64, bool:
		return literal(x)
	default:
		return &handle{payload: x}
	}
}

func raw(v runtime.Value) any {
	switch x := v.(type) {
	case *runtime.IntegerValue:
		return x.Value
	case *runtime.FloatValue:
		return x.Value
	case *runtime.BooleanValue:
		return x.Value
	case *runtime.StringValue:
		return rt.TextOf(x.Value)
	case *runtime.NullValue:
		return rt.Null{}
	case *runtime.VariantValue:
		return raw(x.Value)
	case *handle:
		return x.payload
	default:
		return nil
	}
}

func (m *machine) address(v runtime.Value) *rt.Cell {
	c, ok := raw(v).(*rt.Cell)
	if !ok {
		m.err = fmt.Errorf("bytecode: expected an address, got %T", v)
	}
	return c
}
