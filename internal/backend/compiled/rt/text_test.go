package rt

import (
	"math"
	"testing"
)

func TestText_Encoding(t *testing.T) {
	for _, tc := range []struct {
		input      string
		units, ord int64
	}{
		{"", 0, 0},
		{"\x00A\x00", 3, 0},
		{"é漢e\u0301", 4, 'é'},
		{"😀!", 3, '😀'},
		{"\U0010ffff", 2, 0x10ffff},
	} {
		s := TextOf(tc.input)
		if s.String() != tc.input || s.Len() != tc.units || s.Ord() != tc.ord {
			t.Errorf("%q round trip = %q, Len = %d, Ord = %d", tc.input, s, s.Len(), s.Ord())
		}
	}
	// A supplementary character starts with a high surrogate below U+E000.
	if TextOf("ÿ") >= TextOf("Ā") || TextOf("😀") >= TextOf("\ue000") || TextOf("x") >= TextOf("x\x00") {
		t.Fatal("comparison does not follow UTF-16 unit order")
	}
}

func TestText_SurrogateUnits(t *testing.T) {
	s := TextOf("A😀B")
	high, err := s.Unit(2)
	if err != nil {
		t.Fatal(err)
	}
	low, err := s.Unit(3)
	if err != nil {
		t.Fatal(err)
	}
	if high.Ord() != 0xd83d || low.Ord() != 0xde00 || high.String() != "\ufffd" || low.String() != "\ufffd" {
		t.Fatalf("surrogate units = %#x and %#x", high.Ord(), low.Ord())
	}
	if high+low != TextOf("😀") || s.Copy(2, 1) != high || s.Pos(low, 1) != 3 {
		t.Fatal("indexed, copied and concatenated units disagree")
	}
}

func TestText_WithUnit(t *testing.T) {
	s := TextOf("A😀B")
	high, low := s.Copy(2, 1), s.Copy(3, 1)
	broken, err := s.WithUnit(3, TextOf("xy"))
	if err != nil || broken.String() != "A\ufffdxB" || broken.Copy(2, 2).Ord() != high.Ord() {
		t.Fatalf("replace low surrogate = %q, %v", broken, err)
	}
	restored, err := broken.WithUnit(3, low)
	if err != nil || restored != s || s.String() != "A😀B" {
		t.Fatalf("restore low surrogate = %q, %v", restored, err)
	}
	changed, err := s.WithUnit(1, TextOf("😀"))
	if err != nil || changed != high+s.Copy(2, 3) {
		t.Fatalf("replace with first unit = %q, %v", changed, err)
	}
}

func TestText_IndexFaults(t *testing.T) {
	for _, tc := range []struct {
		input, fault string
		index        int64
	}{
		{"x", "Lower bound exceeded! Index -9223372036854775808", math.MinInt64},
		{"x", "Lower bound exceeded! Index 0", 0},
		{"", "Upper bound exceeded! Index 1", 1},
		{"😀", "Upper bound exceeded! Index 3", 3},
		{"x", "Upper bound exceeded! Index 9223372036854775807", math.MaxInt64},
	} {
		s := TextOf(tc.input)
		if _, err := s.Unit(tc.index); err == nil || err.Error() != tc.fault {
			t.Errorf("Unit(%d) error = %v, want %q", tc.index, err, tc.fault)
		}
		if _, err := s.WithUnit(tc.index, ""); err == nil || err.Error() != tc.fault {
			t.Errorf("WithUnit(%d) error = %v, want %q", tc.index, err, tc.fault)
		}
	}
	if _, err := TextOf("x").WithUnit(1, ""); err == nil || err.Error() != "cannot assign empty string to string index" {
		t.Errorf("empty replacement error = %v", err)
	}
}

func TestText_Copy(t *testing.T) {
	s := TextOf("A😀\x00B")
	for _, tc := range []struct {
		want         string
		start, count int64
	}{
		{"A", 1, 1},
		{"😀", 2, 2},
		{"\x00B", 4, math.MaxInt64},
		{"B", 5, 1},
		{"", 6, 1},
		{"", 0, 2},
		{"", 1, 0},
		{"", 1, math.MinInt64},
		{"", math.MinInt64, 1},
		{"", math.MaxInt64, 1},
	} {
		if got := s.Copy(tc.start, tc.count); got != TextOf(tc.want) {
			t.Errorf("Copy(%d, %d) = %q, want %q", tc.start, tc.count, got, tc.want)
		}
	}
}

func TestText_Pos(t *testing.T) {
	for _, tc := range []struct {
		input, needle string
		start, want   int64
	}{
		{"banana", "na", 1, 3},
		{"banana", "na", 4, 5},
		{"😀\x00b", "\x00b", 1, 3},
		{"A😀", "😀", 3, 0},
		{"", "a", 1, 0},
		{"a", "", 1, 0},
		{"a", "a", 0, 0},
		{"a", "a", math.MinInt64, 0},
		{"a", "a", math.MaxInt64, 0},
		// 41 41 starts between units. Only the second case also has an aligned match.
		{"\u0141\u4100", "\u4141", 1, 0},
		{"\u0141\u4141", "\u4141", 1, 2},
	} {
		if got := TextOf(tc.input).Pos(TextOf(tc.needle), tc.start); got != tc.want {
			t.Errorf("%q.Pos(%q, %d) = %d, want %d", tc.input, tc.needle, tc.start, got, tc.want)
		}
	}
}
