package rt

import (
	"iter"
	"strings"
)

// Text stores big-endian pairs. Prefixes and suffixes are aligned by
// construction, but an interior byte match can straddle two code units.
func textBeginsWith(_ *Runtime, a textArgs) any {
	prefix := a.text(1)
	return prefix != "" && strings.HasPrefix(string(a.text(0)), string(prefix))
}

func textEndsWith(_ *Runtime, a textArgs) any {
	suffix := a.text(1)
	return suffix != "" && strings.HasSuffix(string(a.text(0)), string(suffix))
}

func textContains(_ *Runtime, a textArgs) any {
	return a.text(1) == "" || a.text(0).Pos(a.text(1), 1) > 0
}

func textFind(_ *Runtime, a textArgs) any {
	return a.text(0).Pos(a.text(1), a.number(2, 1))
}

func textPos(_ *Runtime, a textArgs) any {
	needle, s := a.text(0), a.text(1)
	if len(a) == 2 && needle == "" && s != "" {
		return int64(1)
	}
	return s.Pos(needle, a.number(2, 1))
}

func (s Text) lastPos(needle Text) int64 {
	for needle != "" && len(s) >= len(needle) {
		i := strings.LastIndex(string(s), string(needle))
		if i < 0 {
			break
		}
		if i%2 == 0 {
			return int64(i/2 + 1)
		}
		s = s[:i-1+len(needle)]
	}
	return 0
}

func textRevPos(_ *Runtime, a textArgs) any { return a.text(1).lastPos(a.text(0)) }

func (s Text) partition(sep Text, last bool) (Text, Text) {
	var pos int64
	if last {
		pos = s.lastPos(sep)
	} else {
		pos = s.Pos(sep, 1)
	}
	if pos == 0 {
		return s, ""
	}
	i := 2 * (pos - 1)
	return s[:i], s[i+int64(len(sep)):]
}

func textPart(name string) textOp {
	last, after := strings.HasSuffix(name, "last"), strings.HasPrefix(name, "strafter")
	return func(_ *Runtime, a textArgs) any {
		before, rest := a.text(0).partition(a.text(1), last)
		if after {
			return rest
		}
		return before
	}
}

func textBetween(_ *Runtime, a textArgs) any {
	_, tail := a.text(0).partition(a.text(1), false)
	middle, _ := tail.partition(a.text(2), false)
	return middle
}

func textIsDelimiter(_ *Runtime, a textArgs) any {
	return a.text(0).Pos(a.text(1).Copy(a.number(2, 0), 1), 1) > 0
}

func textLastDelimiter(_ *Runtime, a textArgs) any {
	delims, s := a.text(0), a.text(1)
	for i := s.Len(); i > 0; i-- {
		if delims.Pos(s.Copy(i, 1), 1) > 0 {
			return i
		}
	}
	return int64(0)
}

func textFindDelimiter(_ *Runtime, a textArgs) any {
	delims, s := a.text(0), a.text(1)
	for i := a.number(2, 1); i >= 1 && i <= s.Len(); i++ {
		if delims.Pos(s.Copy(i, 1), 1) > 0 {
			return i
		}
	}
	return int64(-1)
}

// Only '*' and '?' are wildcards. On mismatch extend the match of the
// last star by one UTF-16 unit, without recursing on script input.
func textMatches(_ *Runtime, a textArgs) any {
	s, mask := a.text(0), a.text(1)
	i, j, star, retry := 0, 0, -1, 0
	for i < len(s) {
		switch {
		case j < len(mask) && mask[j:j+2] == "\x00*":
			star, retry = j, i
			j += 2
		case j < len(mask) && (mask[j:j+2] == "\x00?" || mask[j:j+2] == s[i:i+2]):
			i += 2
			j += 2
		case star >= 0:
			retry += 2
			i, j = retry, star+2
		default:
			return false
		}
	}
	for j < len(mask) && mask[j:j+2] == "\x00*" {
		j += 2
	}
	return j == len(mask)
}

// A bounded builder also covers expansions whose size depends on the
// contents of a script, such as a repeated replacement or format field.
type textBuilder struct {
	buf      strings.Builder
	overflow bool
}

func (b *textBuilder) add(s Text) {
	if b.overflow || len(s) > 2*maxStringUnits-b.buf.Len() {
		b.overflow = true
		return
	}
	b.buf.WriteString(string(s))
}

func (b *textBuilder) result(r *Runtime) any {
	if b.overflow {
		r.Fail("Invalid string length")
		return nil
	}
	return Text(b.buf.String())
}

func (b *textBuilder) replace(s, old, value Text, count int64) {
	for old != "" && (count > 0 || count == -1) && !b.overflow {
		pos := s.Pos(old, 1)
		if pos == 0 {
			break
		}
		i := 2 * (pos - 1)
		b.add(s[:i])
		b.add(value)
		s = s[i+int64(len(old)):]
		if count > 0 {
			count--
		}
	}
	b.add(s)
}

func textReplace(r *Runtime, a textArgs) any {
	var b textBuilder
	b.replace(a.text(0), a.text(1), a.text(2), a.number(3, -1))
	return b.result(r)
}

func textQuote(r *Runtime, a textArgs) any {
	q := firstTextUnit(a.text(1), '\'')
	var b textBuilder
	b.add(q)
	b.replace(a.text(0), q, q+q, -1)
	b.add(q)
	return b.result(r)
}

func (l *Layout) bindTextAggregate(f *Function) Builtin {
	switch f.Name {
	case "trystrtoint", "trystrtofloat":
		return l.bindTextParse(f)
	case "format", "format.values":
		return l.bindTextFormat(f)
	case "string.characters", "strsplit":
		return l.bindTextSplit(f)
	case "strjoin":
		if l.signature(f, String, ArrayKind, String) && l.kind(l.Types[f.Params[0]].Elem, String) {
			return textJoin
		}
	case "strreplacemacros":
		if l.textMacrosSignature(f) {
			return textMacros
		}
	}
	return nil
}

func (l *Layout) textMacrosSignature(f *Function) bool {
	return (l.signature(f, String, String, ArrayKind) || l.signature(f, String, String, ArrayKind, String) ||
		l.signature(f, String, String, ArrayKind, String, String)) && l.kind(l.Types[f.Params[1]].Elem, String)
}

func (l *Layout) bindTextSplit(f *Function) Builtin {
	chars := f.Name == "string.characters"
	if chars && !l.signature(f, ArrayKind, String) || !chars && !l.signature(f, ArrayKind, String, String) {
		return nil
	}
	t := f.Return
	if l.Types[t].Len != -1 || !l.kind(l.Types[t].Elem, String) {
		return nil
	}
	return func(r *Runtime, args []any) any {
		a := textArgs(args)
		parts := splitUnits(a.text(0), a.text(1), chars)
		var n int64
		for range parts {
			n++
			if n > MaxElements {
				r.Fail("Array length too large")
				return nil
			}
		}
		result := r.NewArray(t, n)
		if result == nil {
			return nil
		}
		i := 0
		for part := range parts {
			result.Cells[i].Value = part
			i++
		}
		return result
	}
}

// An empty delimiter splits at every unit. A for-in loop iterates Unicode
// characters instead, keeping a valid surrogate pair together.
func splitUnits(input, sep Text, chars bool) iter.Seq[Text] {
	return func(yield func(Text) bool) {
		s := input
		if sep == "" {
			for len(s) > 0 {
				n := 2
				if chars {
					_, n = s.firstRune()
				}
				if !yield(s[:n]) {
					return
				}
				s = s[n:]
			}
			return
		}
		for {
			pos := s.Pos(sep, 1)
			if pos == 0 {
				yield(s)
				return
			}
			i := 2 * (pos - 1)
			if !yield(s[:i]) {
				return
			}
			s = s[i+int64(len(sep)):]
		}
	}
}

func textCells(v any) []Cell {
	array := as[*Array](v)
	if array == nil {
		return nil
	}
	return array.Cells
}

func (r *Runtime) joinText(values any, sep Text) Text {
	var b textBuilder
	for i, cell := range textCells(values) {
		if i > 0 {
			b.add(sep)
		}
		b.add(r.StringValue(cell.Value))
		if b.overflow {
			r.Fail("Invalid string length")
			return ""
		}
	}
	return Text(b.buf.String())
}

func textJoin(r *Runtime, args []any) any {
	s := r.joinText(args[0], textArgs(args).text(1))
	if r.Failed() {
		return nil
	}
	return s
}

func textMacros(r *Runtime, args []any) any {
	a := textArgs(args)
	s, open, closeText := a.text(0), a.text(2), a.text(3)
	if open == "" || closeText == "" {
		closeText = open
	}
	cells := textCells(args[1])
	for i := 0; i+1 < len(cells); i += 2 {
		key := r.StringValue(cells[i].Value)
		if len(open)+len(key)+len(closeText) > len(s) {
			continue
		}
		old := open + key + closeText
		if s.Pos(old, 1) == 0 {
			continue
		}
		var b textBuilder
		b.replace(s, old, r.StringValue(cells[i+1].Value), -1)
		if b.overflow {
			r.Fail("Invalid string length")
			return nil
		}
		s = Text(b.buf.String())
	}
	return s
}
