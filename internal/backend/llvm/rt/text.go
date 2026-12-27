package rt

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Text stores immutable UTF-16 units in big-endian order. Go string comparison
// gives DWScript ordinal order, and concatenation preserves lone surrogates.
// Use TextOf to import UTF-8. The zero value is the empty string.
type Text string

// TextOf converts a UTF-8 Go string to DWScript text.
func TextOf(s string) Text {
	var b strings.Builder
	b.Grow(2 * len(s))
	var pair [2]uint16
	for _, r := range s {
		for _, u := range utf16.AppendRune(pair[:0], r) {
			b.WriteByte(byte(u >> 8))
			b.WriteByte(byte(u))
		}
	}
	return Text(b.String())
}

// String converts text to UTF-8, replacing unpaired surrogates with U+FFFD.
func (t Text) String() string {
	var b strings.Builder
	b.Grow(len(t) / 2)
	for len(t) >= 2 {
		r, size := t.firstRune()
		b.WriteRune(r)
		t = t[size:]
	}
	return b.String()
}

// Len returns the number of UTF-16 code units.
func (t Text) Len() int64 { return int64(len(t) / 2) }

// Ord returns the first code point, the value of an unpaired surrogate, or
// zero for empty text.
func (t Text) Ord() int64 {
	if len(t) < 2 {
		return 0
	}
	r, _ := t.firstRune()
	return int64(r)
}

// firstRune reads nonempty text without losing an unpaired surrogate.
func (t Text) firstRune() (rune, int) {
	first := rune(t[0])<<8 | rune(t[1])
	if utf16.IsSurrogate(first) && len(t) >= 4 {
		second := rune(t[2])<<8 | rune(t[3])
		if r := utf16.DecodeRune(first, second); r != utf8.RuneError {
			return r, 4
		}
	}
	return first, 2
}

func (t Text) byteOffset(index int64) (int, error) {
	if index < 1 || index > t.Len() {
		bound := "Upper"
		if index < 1 {
			bound = "Lower"
		}
		return 0, fmt.Errorf("%s bound exceeded! Index %d", bound, index)
	}
	return 2 * int(index-1), nil
}

// Unit returns the UTF-16 code unit at a one-based index.
func (t Text) Unit(index int64) (Text, error) {
	i, err := t.byteOffset(index)
	if err != nil {
		return "", err
	}
	return t[i : i+2], nil
}

// WithUnit replaces the unit at a one-based index with the first unit of value.
func (t Text) WithUnit(index int64, value Text) (Text, error) {
	i, err := t.byteOffset(index)
	if err != nil {
		return "", err
	}
	if value.Len() == 0 {
		return "", errors.New("cannot assign empty string to string index")
	}
	return t[:i] + value[:2] + t[i+2:], nil
}

// Copy returns up to count units from one-based start, or empty text for
// an invalid start or a nonpositive count.
func (t Text) Copy(start, count int64) Text {
	if start < 1 || start > t.Len() || count <= 0 {
		return ""
	}
	i := start - 1
	count = min(count, t.Len()-i)
	return t[2*i : 2*(i+count)]
}

// Pos searches from one-based start, returning a one-based unit index or
// zero if start is invalid, needle is empty or no match exists.
func (t Text) Pos(needle Text, start int64) int64 {
	if start < 1 || start > t.Len() || needle == "" {
		return 0
	}
	i := 2 * int(start-1)
	for {
		match := strings.Index(string(t[i:]), string(needle))
		if match < 0 {
			return 0
		}
		i += match
		if i%2 == 0 {
			return int64(i/2 + 1)
		}
		// A byte match can straddle code units. Retry at the next unit.
		i++
	}
}
