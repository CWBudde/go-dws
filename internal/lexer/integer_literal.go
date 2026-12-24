package lexer

import (
	"strconv"
	"strings"
)

// ParseIntegerLiteral decodes an INT token for both the parser and compiler directives.
func ParseIntegerLiteral(literal string) (int64, error) {
	var (
		value int64
		err   error
	)

	switch {
	case len(literal) > 0 && literal[0] == '$':
		// Hexadecimal with $ prefix (Pascal style)
		value, err = strconv.ParseInt(strings.ReplaceAll(literal[1:], "_", ""), 16, 64)
	case len(literal) > 1 && (literal[0:2] == "0x" || literal[0:2] == "0X"):
		// Hexadecimal with 0x/0X prefix
		value, err = strconv.ParseInt(strings.ReplaceAll(literal[2:], "_", ""), 16, 64)
	case strings.HasPrefix(literal, "%"), strings.HasPrefix(literal, "0b"), strings.HasPrefix(literal, "0B"):
		// DWScript interprets all 64 bits as a signed two's-complement value.
		start := 2
		if literal[0] == '%' {
			start = 1
		}
		var bits uint64
		bits, err = strconv.ParseUint(strings.ReplaceAll(literal[start:], "_", ""), 2, 64)
		value = int64(bits)
	default:
		value, err = strconv.ParseInt(strings.ReplaceAll(literal, "_", ""), 10, 64)
	}
	return value, err
}
