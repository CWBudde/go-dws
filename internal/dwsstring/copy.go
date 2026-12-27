// Package dwsstring implements scalar DWScript operations on Go strings.
package dwsstring

// Copy returns up to count characters from a one-based index. Callers
// implement their own invalid-index policy before passing the start.
func Copy(s string, start, count int64) string {
	if start < 1 || count <= 0 || start > int64(len(s)) {
		return ""
	}
	runes := []rune(s)
	size := int64(len(runes))
	if start > size {
		return ""
	}
	index := start - 1
	return string(runes[index : index+min(count, size-index)])
}
