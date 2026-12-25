package rt

import (
	"fmt"
	"strings"
)

func (l *Layout) bindTextFormat(f *Function) Builtin {
	if len(f.Params) < 2 || l.TypeKind(f.Return) != String || l.TypeKind(f.Params[0]) != String {
		return nil
	}
	if f.Name == "format" {
		if !l.signature(f, String, String, ArrayKind) {
			return nil
		}
		switch l.TypeKind(l.Types[f.Params[1]].Elem) {
		case String, Boolean, Integer, Float, Variant:
			return textFormatArray
		default:
			return nil
		}
	}
	for _, t := range f.Params[1:] {
		switch l.TypeKind(t) {
		case String, Boolean, Integer, Float, Variant, Enum, Class, Interface, ArrayKind:
		default:
			return nil
		}
	}
	return textFormatValues
}

// Format takes a whole open array. In format.values every operand,
// including an array, occupies just one position in the argument list.
func textFormatArray(r *Runtime, args []any) any {
	cells := textCells(args[1])
	return r.formatText(textArgs(args).text(0), len(cells), func(i int) any { return cells[i].Value })
}

func textFormatValues(r *Runtime, args []any) any {
	return r.formatText(textArgs(args).text(0), len(args)-1, func(i int) any { return args[i+1] })
}

func (r *Runtime) formatError(spec string) any {
	msg := "Format invalid or incompatible with argument"
	if spec != "" {
		msg = fmt.Sprintf("Format '%s' invalid or incompatible with argument", spec)
	}
	r.Raise(&Exception{Class: "EDelphi", Message: msg, Position: r.At})
	return nil
}

func (r *Runtime) formatText(s Text, count int, at func(int) any) any {
	const percent Text = "\x00%"
	var b textBuilder
	index := 0
	for !b.overflow {
		pos := s.Pos(percent, 1)
		if pos == 0 {
			b.add(s)
			break
		}
		offset := 2 * (pos - 1)
		b.add(s[:offset])
		s = s[offset:]
		if len(s) >= 4 && s[2:4] == percent {
			b.add(percent)
			s = s[4:]
			continue
		}
		spec, ok := parseTextField(s)
		if !ok || index >= count {
			return r.formatError("")
		}
		value, ok := spec.render(r, variantPayload(at(index)))
		if r.Failed() {
			return nil
		}
		if !ok {
			return r.formatError(spec.raw)
		}
		b.add(value)
		index++
		s = s[2*len(spec.raw):]
	}
	if !b.overflow && index != count {
		return r.formatError("")
	}
	return b.result(r)
}

type textField struct {
	raw              string
	width, precision int
	verb             byte
	left             bool
}

func (s Text) asciiAt(index int) byte {
	i := 2 * index
	if i >= len(s) || s[i] != 0 {
		return 0
	}
	return s[i+1]
}

// Cap width and precision before calling fmt, which would otherwise
// accept large allocation requests from an untrusted format string.
func (s Text) fieldNumber(i int) (int, int) {
	n := 0
	for {
		c := s.asciiAt(i)
		if c < '0' || c > '9' {
			return n, i
		}
		n = n*10 + int(c-'0')
		if n > 1_000_000 {
			return -1, i
		}
		i++
	}
}

func parseTextField(s Text) (textField, bool) {
	f := textField{precision: -1}
	i := 1
	for strings.IndexByte("+- #", s.asciiAt(i)) >= 0 {
		f.left = f.left || s.asciiAt(i) == '-'
		i++
	}
	f.width, i = s.fieldNumber(i)
	if f.width < 0 {
		return f, false
	}
	if s.asciiAt(i) == '.' {
		start := i + 1
		f.precision, i = s.fieldNumber(start)
		if i == start || f.precision < 0 {
			return f, false
		}
	}
	f.verb = s.asciiAt(i)
	if strings.IndexByte("sdfvxXo", f.verb) < 0 {
		return f, false
	}
	f.raw = s[:2*(i+1)].String()
	return f, true
}

func (f textField) render(r *Runtime, value any) (Text, bool) {
	switch f.verb {
	case 's', 'v':
		if a, ok := value.(*Array); ok {
			return f.renderString(r.joinText(a, "\x00,")), true
		}
		return f.renderString(r.StringValue(value)), true
	case 'f':
		if !numeric(value) {
			return "", false
		}
		spec := f.raw
		if f.precision < 0 {
			spec = spec[:len(spec)-1] + ".2f"
		}
		result := fmt.Sprintf(spec, r.NumberValue(value))
		// Delphi suppresses the minus sign when a fixed-precision field
		// rounds to zero. Reformat to retain any requested width or padding.
		if strings.Contains(result, "-") && strings.Trim(result, "-0. ") == "" {
			result = fmt.Sprintf(spec, 0.0)
		}
		return TextOf(result), true
	default:
		n, ok := value.(int64)
		if !ok {
			return "", false
		}
		return TextOf(fmt.Sprintf(f.raw, n)), true
	}
}

// Unlike fmt's string verbs, both width and precision count UTF-16 units.
func (f textField) renderString(s Text) Text {
	if f.precision >= 0 {
		s = s.Copy(1, int64(f.precision))
	}
	fill := Text(strings.Repeat("\x00 ", max(0, f.width-len(s)/2)))
	if f.left {
		return s + fill
	}
	return fill + s
}
