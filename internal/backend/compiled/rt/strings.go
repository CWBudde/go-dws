package rt

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// An expansion count is a signed script integer. Bound allocations before
// multiplying by a count or by the two bytes of a UTF-16 code unit.
const maxStringUnits = 1 << 24

// The binder checks the exact arity and kinds. These accessors also supply
// the defaults for optional trailing text and integer arguments.
type textArgs []any

func (a textArgs) text(i int) Text {
	if i >= len(a) {
		return ""
	}
	v := as[Text](a[i])
	return v
}

func (a textArgs) number(i int, fallback int64) int64 {
	if i >= len(a) {
		return fallback
	}
	n := as[int64](a[i])
	return n
}

type textOp func(*Runtime, textArgs) any

var textCalls = textLibrary()

// bindText resolves each overload once, before the first script call.
// Signatures involving arrays and projected addresses also need element checks.
func (l *Layout) bindText(f *Function) Builtin {
	if f == nil || len(f.Params) == 0 {
		return nil
	}
	if call := textCalls.bind(l, f); call != nil {
		return call
	}
	return l.bindTextAggregate(f)
}

func textLibrary() serviceTable {
	t := make(serviceTable)
	add := func(names string, op textOp, result Kind, params ...Kind) {
		t.add(names, func(r *Runtime, args []any) any { return op(r, args) }, result, params...)
	}
	optional := func(names string, op textOp, result Kind, params ...Kind) {
		t.optional(names, func(r *Runtime, args []any) any { return op(r, args) }, result, params...)
	}

	add("chr", textChr, String, Integer)
	add("ord", textOrd, Integer, String)
	add("string.index", textIndex, String, String, Integer)
	add("string.set", textIndex, String, String, Integer, String)
	add("string.delete", textDelete, String, String, Integer, Integer)
	add("string.insert", textInsert, String, String, String, Integer)
	add("string.setlength", textSetLength, String, String, Integer)
	optional("copy midstr substr", textCopy, String, String, Integer, Integer)
	optional("string.copy", textMethodCopy, String, String, Integer, Integer)
	add("substring", textSubstring, String, String, Integer, Integer)
	add("charat", textCharAt, String, String, Integer)
	add("leftstr", textLeft, String, String, Integer)
	add("leftstr", textLeft, String, Variant, Integer)
	add("rightstr", textRight, String, String, Integer)
	add("strdeleteleft deleteleft trimleft", textDeleteLeft, String, String, Integer)
	add("strdeleteright deleteright trimright", textDeleteRight, String, String, Integer)
	add("trim", textTrimCount, String, String, Integer, Integer)
	for _, name := range []string{"trim", "trimleft", "trimright"} {
		add(name, textTrim(name), String, String)
	}
	for _, name := range []string{"padleft", "padright"} {
		optional(name, textPad(name), String, String, Integer, String)
	}
	add("stringofstring dupestring", textRepeat, String, String, Integer)
	add("stringofchar", textRepeatChar, String, String, Integer)
	optional("quotedstr", textQuote, String, String, String)
	add("reversestring", textReverse, String, String)
	optional("strreplace stringreplace", textReplace, String, String, String, String, Integer)

	add("strbeginswith", textBeginsWith, Boolean, String, String)
	add("strendswith", textEndsWith, Boolean, String, String)
	add("strcontains", textContains, Boolean, String, String)
	add("strmatches", textMatches, Boolean, String, String)
	optional("strfind", textFind, Integer, String, String, Integer)
	add("pos", textPos, Integer, String, String)
	add("pos posex", textPos, Integer, String, String, Integer)
	add("revpos", textRevPos, Integer, String, String)
	add("isdelimiter", textIsDelimiter, Boolean, String, String, Integer)
	add("lastdelimiter", textLastDelimiter, Integer, String, String)
	optional("finddelimiter", textFindDelimiter, Integer, String, String, Integer)
	for _, name := range []string{"strbefore", "strbeforelast", "strafter", "strafterlast"} {
		add(name, textPart(name), String, String, String)
	}
	add("strbetween", textBetween, String, String, String, String)

	for _, name := range []string{"uppercase", "ansiuppercase", "asciiuppercase", "lowercase", "ansilowercase", "asciilowercase"} {
		add(name, textCase(name), String, String)
	}
	add("strisascii", textIsASCII, Boolean, String)
	add("stripaccents", textStripAccents, String, String)
	optional("normalizestring normalize", textNormalize, String, String, String)
	add("sametext", textSame, Boolean, String, String)
	add("comparestr ansicomparestr", textCompare, Integer, String, String)
	add("comparetext ansicomparetext", textCompareFold, Integer, String, String)
	add("comparelocalestr", textCompareLocale, Integer, String, String)
	optional("comparelocalestr", textCompareLocale, Integer, String, String, String, Boolean)
	for _, name := range []string{"strtohtml", "strtohtmlattribute", "strtocsstext", "strtojson"} {
		add(name, textEscape(name), String, String)
	}
	optional("strtoxml", textEscape("strtoxml"), String, String, Integer)

	add("inttostr", textIntToStr, String, Integer, Integer)
	for _, name := range []string{"inttohex", "inttobin"} {
		optional(name, textRadix(name), String, Integer, Integer)
	}
	add("bytesizetostr", textByteSize, String, Integer)
	optional("strtoint", textToInt, Integer, String, Integer)
	optional("strtointdef", textToIntDef, Integer, String, Integer, Integer)
	add("hextoint", textHexToInt, Integer, String)
	add("strtofloat", textToFloat, Float, String)
	add("strtofloatdef", textToFloat, Float, String, Float)
	add("strtobool", textToBool, Boolean, String)
	add("strtobooldef", textToBool, Boolean, String, Boolean)
	add("vartofloatdef", textVarToFloatDef, Float, Variant, Float)
	return t
}

func textChr(r *Runtime, a textArgs) any {
	n := a.number(0, 0)
	switch {
	case n < 0 || n > utf8.MaxRune:
		r.Fail(fmt.Sprintf("Invalid codepoint: %d", n))
		return nil
	case n <= 0xffff:
		// A lone surrogate is a valid unit even though it cannot pass
		// through a UTF-8 conversion.
		return Text([]byte{byte(n >> 8), byte(n)})
	default:
		return TextOf(string(rune(n)))
	}
}

func textOrd(_ *Runtime, a textArgs) any { return a.text(0).Ord() }

func textIndex(r *Runtime, a textArgs) any {
	var value Text
	var err error
	if len(a) == 2 {
		value, err = a.text(0).Unit(a.number(1, 0))
	} else {
		value, err = a.text(0).WithUnit(a.number(1, 0), a.text(2))
	}
	if err != nil {
		r.Fail(err.Error())
		return nil
	}
	return value
}

func textCopy(_ *Runtime, a textArgs) any {
	s := a.text(0)
	return s.Copy(a.number(1, 0), a.number(2, s.Len()))
}

func textMethodCopy(_ *Runtime, a textArgs) any {
	s := a.text(0)
	return s.Copy(max(1, a.number(1, 0)), a.number(2, s.Len()))
}

func textSubstring(_ *Runtime, a textArgs) any {
	start, end := max(1, a.number(1, 0)), a.number(2, 0)
	if end <= start {
		return Text("")
	}
	return a.text(0).Copy(start, end-start)
}

func textCharAt(_ *Runtime, a textArgs) any { return a.text(0).Copy(a.number(1, 0), 1) }

func textLeft(r *Runtime, a textArgs) any {
	s, _ := r.textPrefix(r.StringValue(a[0]), max(0, a.number(1, 0)))
	return s
}

// textPrefix measures the same units for cutting and padding. A negative
// precision means the full string. Walk pairs without allocating a rune slice.
func (r *Runtime) textPrefix(s Text, precision int64) (Text, int) {
	if !r.CodePointFields {
		if precision >= 0 {
			s = s.Copy(1, precision)
		}
		return s, len(s) / 2
	}
	offset, count := 0, 0
	for offset < len(s) && (precision < 0 || int64(count) < precision) {
		_, size := s[offset:].firstRune()
		offset += size
		count++
	}
	return s[:offset], count
}

func textRight(_ *Runtime, a textArgs) any {
	s := a.text(0)
	n := min(s.Len(), max(0, a.number(1, 0)))
	return s[len(s)-2*int(n):]
}

func trimUnits(s Text, left, right int64) Text {
	start := min(s.Len(), max(0, left))
	end := max(start, s.Len()-max(0, right))
	return s[2*start : 2*end]
}

func textDeleteLeft(_ *Runtime, a textArgs) any  { return trimUnits(a.text(0), a.number(1, 0), 0) }
func textDeleteRight(_ *Runtime, a textArgs) any { return trimUnits(a.text(0), 0, a.number(1, 0)) }
func textTrimCount(_ *Runtime, a textArgs) any {
	return trimUnits(a.text(0), a.number(1, 0), a.number(2, 0))
}

func textTrim(name string) textOp {
	return func(_ *Runtime, a textArgs) any {
		s := a.text(0)
		if name != "trimright" {
			for len(s) > 0 && s[0] == 0 && s[1] <= ' ' {
				s = s[2:]
			}
		}
		if name != "trimleft" {
			for len(s) > 0 && s[len(s)-2] == 0 && s[len(s)-1] <= ' ' {
				s = s[:len(s)-2]
			}
		}
		return s
	}
}

func textDelete(_ *Runtime, a textArgs) any {
	s, start, n := a.text(0), a.number(1, 0), a.number(2, 0)
	if start < 1 || start > s.Len() || n <= 0 {
		return s
	}
	i := start - 1
	return s[:2*i] + s[2*(i+min(n, s.Len()-i)):]
}

func textInsert(r *Runtime, a textArgs) any {
	src, dst := a.text(0), a.text(1)
	if src.Len() > maxStringUnits-dst.Len() {
		r.Fail("Invalid string length")
		return nil
	}
	i := min(max(1, a.number(2, 0))-1, dst.Len())
	return dst[:2*i] + src + dst[2*i:]
}

func firstTextUnit(s Text, fallback byte) Text {
	if len(s) >= 2 {
		return s[:2]
	}
	return Text([]byte{0, fallback})
}

func textSetLength(r *Runtime, a textArgs) any {
	s, n := a.text(0), a.number(1, 0)
	if n <= s.Len() {
		return s.Copy(1, n)
	}
	return padUnits(r, s, n, "\x00 ", false)
}

func padUnits(r *Runtime, s Text, n int64, pad Text, left bool) any {
	if n <= s.Len() {
		return s
	}
	if n > maxStringUnits {
		r.Fail("Invalid string length")
		return nil
	}
	fill := Text(strings.Repeat(string(pad), int(n-s.Len())))
	if left {
		return fill + s
	}
	return s + fill
}

func textPad(name string) textOp {
	return func(r *Runtime, a textArgs) any {
		return padUnits(r, a.text(0), a.number(1, 0), firstTextUnit(a.text(2), ' '), name == "padleft")
	}
}

func repeatUnits(r *Runtime, s Text, n int64) any {
	if n <= 0 || s == "" {
		return Text("")
	}
	if n > maxStringUnits/s.Len() {
		r.Fail("Invalid string length")
		return nil
	}
	return Text(strings.Repeat(string(s), int(n)))
}

func textRepeat(r *Runtime, a textArgs) any {
	return repeatUnits(r, a.text(0), a.number(1, 0))
}

func textRepeatChar(r *Runtime, a textArgs) any {
	return repeatUnits(r, firstTextUnit(a.text(0), ' '), a.number(1, 0))
}

func textReverse(_ *Runtime, a textArgs) any {
	s := a.text(0)
	var b strings.Builder
	b.Grow(len(s))
	for i := len(s); i > 0; i -= 2 {
		b.WriteString(string(s[i-2 : i]))
	}
	return Text(b.String())
}
