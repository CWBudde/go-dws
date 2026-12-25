// Package genericname separates local specialization keys from DWScript type names.
package genericname

import (
	"strconv"
	"strings"
)

// Local gives a concrete local specialization a unique key in the program's
// shared type registries. A source identifier cannot contain the separator.
func Local(name string, id int) string {
	return name + "#" + strconv.Itoa(id)
}

// IsLocal recognizes a compiler-owned key, including runtime type metadata
// stored under a prefix and the same generated name.
func IsLocal(name string) bool {
	i := strings.LastIndex(name, ">#")
	return i >= 0 && i+2 < len(name) && strings.TrimLeft(name[i+2:], "0123456789") == ""
}

// Display removes private specialization suffixes from a script-visible
// type name, including any nested generic arguments.
func Display(name string) string {
	var result strings.Builder
	for {
		before, after, found := strings.Cut(name, ">#")
		if !found {
			if result.Len() == 0 {
				return name
			}
			result.WriteString(name)
			return result.String()
		}
		result.WriteString(before)
		result.WriteByte('>')
		name = strings.TrimLeft(after, "0123456789")
	}
}
