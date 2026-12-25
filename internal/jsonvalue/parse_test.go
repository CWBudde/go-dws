package jsonvalue

import (
	"errors"
	"math"
	"strconv"
	"testing"
)

func TestJSONNumberRange(t *testing.T) {
	for _, tt := range []struct {
		want  *Value
		input string
	}{
		{NewInt64(math.MaxInt64), "9223372036854775807"},
		{NewInt64(math.MinInt64), "-9223372036854775808"},
		{NewNumber(1 << 63), "9223372036854775808"},
		{NewNumber(-1 << 63), "-9223372036854775809"},
		{NewNumber(1e308), "1e308"},
		{NewNumber(-0.0125), "-1.25e-2"},
		{NewString("1e400"), `"1e400"`},
	} {
		got, err := Parse(tt.input)
		if err != nil {
			t.Errorf("Parse(%q): %v", tt.input, err)
			continue
		}
		if got.Kind() != tt.want.Kind() || Stringify(got) != Stringify(tt.want) {
			t.Errorf("Parse(%q) = %s %s, want %s %s", tt.input, got.Kind(), Stringify(got), tt.want.Kind(), Stringify(tt.want))
		}
	}

	for _, input := range []string{"1e400", "[1e400]", `{"outer":[0,{"inner":-1e400}]}`} {
		got, err := Parse(input)
		if got != nil || !errors.Is(err, strconv.ErrRange) {
			t.Errorf("Parse(%q) = %s, %v, want nil and a range error", input, Stringify(got), err)
		}
	}
}
