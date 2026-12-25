package datetime

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func TestSignature(t *testing.T) {
	const i, f, s = ir.Int, ir.Float, ir.String
	for _, tc := range []struct {
		name   string
		params []ir.Type
		result ir.Type
	}{
		{"now", nil, f},
		{"DateTimeToISO8601", []ir.Type{f}, s},
		{"datetimetoiso8601", []ir.Type{f, s}, s},
		{"incday", []ir.Type{f}, f},
		{"incday", []ir.Type{f, i}, f},
		{"encodedatetime", []ir.Type{i, i, i, i, i, i, i, i}, f},
		{"strtodatetimedef", []ir.Type{s, f, i}, f},
		{"parsedatetime", []ir.Type{s, s}, f},
		{"sleep", []ir.Type{i}, ir.Void},
	} {
		got, params, ok := Signature(tc.name, len(tc.params))
		if !ok || got != tc.result || !slices.Equal(params, tc.params) {
			t.Errorf("%s: got (%v, %v, %t)", tc.name, got, params, ok)
		}
		if len(params) > 0 {
			params[0] = ir.Void
			_, again, _ := Signature(tc.name, len(tc.params))
			if !slices.Equal(again, tc.params) {
				t.Errorf("%s returned shared parameter storage", tc.name)
			}
		}
	}
	for _, tc := range []struct {
		name  string
		arity int
	}{
		{"encodedate", 2}, {"encodedate", 5}, {"now", 1}, {"now", -1}, {"unknown", 0}, {"decodedate", 4}, {"incyear", 3},
	} {
		if _, _, ok := Signature(tc.name, tc.arity); ok {
			t.Errorf("accepted %s/%d", tc.name, tc.arity)
		}
	}
}
