package jsonvalue

import (
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"testing"
)

func FuzzJSONNumbers(f *testing.F) {
	for _, raw := range []string{
		"0", "-0", "-0.0", " \t1.2e+3\r\n", "9007199254740993",
		"9223372036854775807", "-9223372036854775808", "9223372036854775808", "-9223372036854775809",
		"5e-324", "-1e-400", "1.7976931348623157e308", "1e400", "-1e400",
		"", "+1", "01", "-", ".1", "1.", "1e+", "1 2", "1\x00",
	} {
		f.Add(raw)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		// Exclude other JSON values and structural punctuation. Invalid
		// number syntax must fail even when wrapped in an array.
		if len(raw) > 256 || strings.Trim(raw, "0123456789-+.eE \r\n\t\x00") != "" {
			return
		}
		valid := json.Valid([]byte(raw))
		number := json.Number(strings.Trim(raw, " \r\n\t"))
		for _, src := range []string{raw, "[" + raw + "]"} {
			checkJSONDocument(t, src, number, valid, src != raw)
		}

		quoted, err := json.Marshal(raw)
		if err != nil {
			t.Fatal(err)
		}
		if v, err := Parse(string(quoted)); err != nil || v.Kind() != KindString || v.str != raw {
			t.Fatalf("quoted %q: got %v, %v", raw, v, err)
		}
	})
}

func checkJSONNumber(t *testing.T, src string, n json.Number, v *Value, err error) {
	t.Helper()
	if i, intErr := n.Int64(); intErr == nil {
		if err != nil || v.Kind() != KindInt64 || v.i64 != i {
			t.Fatalf("%q: got %v, %v, want integer %d", src, v, err, i)
		}
		return
	}
	x, floatErr := n.Float64()
	if floatErr != nil {
		if !errors.Is(floatErr, strconv.ErrRange) || !errors.Is(err, strconv.ErrRange) || v != nil {
			t.Fatalf("%q: got %v, %v, want range error", src, v, err)
		}
		return
	}
	if err != nil || v.Kind() != KindNumber || math.Float64bits(v.num) != math.Float64bits(x) {
		t.Fatalf("%q: got %v, %v, want float %g", src, v, err, x)
	}
}

func checkJSONDocument(t *testing.T, src string, number json.Number, valid, array bool) {
	t.Helper()
	v, err := Parse(src)
	if !valid {
		if array && number == "" {
			if err != nil || v.Kind() != KindArray || v.ArrayLen() != 0 {
				t.Fatalf("expected empty array for %q, got %v, %v", src, v, err)
			}
		} else if err == nil || v != nil {
			t.Fatalf("accepted malformed number %q: %v, %v", src, v, err)
		}
		return
	}
	if err == nil && array {
		if v.Kind() != KindArray || v.ArrayLen() != 1 {
			t.Fatalf("expected one number for %q, got %v", src, v)
		}
		v = v.ArrayGet(0)
	}
	checkJSONNumber(t, src, number, v, err)
}
