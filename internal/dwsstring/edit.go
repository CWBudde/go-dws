package dwsstring

import "strings"

// Delete removes up to count characters from the one-based position pos.
// Clamp before adding so the end index cannot overflow.
func Delete(s string, pos, count int64) string {
	if pos < 1 || count <= 0 || pos > int64(len(s)) {
		return s
	}
	runes := []rune(s)
	size := int64(len(runes))
	start := pos - 1
	if start >= size {
		return s
	}
	end := start + min(count, size-start)
	return string(runes[:start]) + string(runes[end:])
}

// Insert inserts source before the one-based character pos of target.
// Out-of-range positions select the nearer end.
func Insert(source, target string, pos int64) string {
	runes := []rune(target)
	i := min(max(pos, 1)-1, int64(len(runes)))
	return string(runes[:i]) + source + string(runes[i:])
}

// SetLength truncates or pads with spaces to a previously checked length.
func SetLength(s string, n int) string {
	runes := []rune(s)
	switch {
	case n <= 0:
		return ""
	case n < len(runes):
		return string(runes[:n])
	default:
		return s + strings.Repeat(" ", n-len(runes))
	}
}

// Replace changes a single character at a one-based position.
func Replace(s string, index int64, replacement rune) (string, bool) {
	if index < 1 || index > int64(len(s)) {
		return "", false
	}
	runes := []rune(s)
	if index > int64(len(runes)) {
		return "", false
	}
	runes[index-1] = replacement
	return string(runes), true
}
