package builtins

import (
	"fmt"
	"math"
	"strings"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// FormatString checks DWScript arguments before passing them to fmt.Sprintf.
// Retain each original specifier for diagnostics, even if its precision changes.
func (e ValueServices) FormatString(format string, args []Value) (string, error) {
	pattern, specs := formatPattern(format)
	if len(specs) != len(args) {
		return "", fmt.Errorf("expects %d arguments for format string, got %d", len(specs), len(args))
	}
	values := make([]any, len(args))
	for i, arg := range args {
		spec := specs[i]
		v, ok := formatArgument(e.UnwrapVariant(arg), spec[len(spec)-1])
		if !ok {
			return "", fmt.Errorf("Format '%s' invalid or incompatible with argument", spec)
		}
		values[i] = v
	}
	return fmt.Sprintf(pattern, values...), nil
}

// Delphi uses two decimal places for %f without explicit precision.
func formatPattern(format string) (string, []string) {
	var pattern strings.Builder
	var specs []string
	for i := 0; i < len(format); {
		if format[i] != '%' {
			pattern.WriteByte(format[i])
			i++
			continue
		}
		start := i
		i++
		for i < len(format) && strings.ContainsRune("0123456789.+- #", rune(format[i])) {
			i++
		}
		if i == len(format) {
			pattern.WriteString(format[start:])
			break
		}
		verb := format[i]
		if strings.ContainsRune("sdfvxXo", rune(verb)) {
			specs = append(specs, format[start:i+1])
		}
		pattern.WriteString(format[start:i])
		if verb == 'f' && !strings.Contains(format[start:i], ".") {
			pattern.WriteString(".2")
		}
		pattern.WriteByte(verb)
		i++
	}
	return pattern.String(), specs
}

func formatArgument(value Value, verb byte) (any, bool) {
	switch v := value.(type) {
	case *runtime.IntegerValue:
		switch verb {
		case 's':
			return fmt.Sprintf("%d", v.Value), true
		case 'f':
			return float64(v.Value), true
		default:
			return v.Value, true
		}
	case *runtime.FloatValue:
		switch verb {
		case 'f', 'v':
			// Avoid a spurious negative zero for very small magnitudes.
			if math.Abs(v.Value) < 1e-12 {
				return float64(0), true
			}
			return v.Value, true
		case 's':
			return fmt.Sprintf("%f", v.Value), true
		}
	case *runtime.StringValue:
		return v.Value, verb == 's' || verb == 'v'
	case *runtime.BooleanValue:
		return v.Value, true
	}
	return nil, false
}
