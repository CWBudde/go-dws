package builtins

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

func TestSharedValueFormatting(t *testing.T) {
	var services ValueServices
	i := &runtime.IntegerValue{Value: 42}
	f := &runtime.FloatValue{Value: 1.5}
	s := &runtime.StringValue{Value: "x"}
	for _, tc := range []struct {
		format, want, fail string
		args               []Value
	}{
		{"%% %f %6f %.1f %s %d", "% 42.00   1.50 1.5 x 42", "", []Value{i, runtime.BoxVariant(f), f, s, i}},
		{"%s %s %X", "42 1.500000 2A", "", []Value{i, f, i}},
		{"%08d", "", "Format '%08d' invalid", []Value{s}},
		{"%f", "", "expects 1 arguments", nil},
	} {
		got, err := services.FormatString(tc.format, tc.args)
		if got != tc.want || (err != nil) != (tc.fail != "") || err != nil && !strings.Contains(err.Error(), tc.fail) {
			t.Errorf("%q: got %q, %v", tc.format, got, err)
		}
	}
}
