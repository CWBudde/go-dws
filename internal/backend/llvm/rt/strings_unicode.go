package rt

import (
	"cmp"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf16"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	"golang.org/x/text/unicode/norm"
)

// Unicode libraries take UTF-8. Yield the valid spans on either side of
// each lone surrogate separately, leaving the original unit in place.
func (s Text) unicodeSpans(yield func(span Text, valid bool) bool) {
	start := 0
	for i := 0; i < len(s); {
		ch, n := s[i:].firstRune()
		if utf16.IsSurrogate(ch) {
			if start < i && !yield(s[start:i], true) {
				return
			}
			if !yield(s[i:i+n], false) {
				return
			}
			start = i + n
		}
		i += n
	}
	if start < len(s) {
		yield(s[start:], true)
	}
}

func (s Text) transform(fn func(string) string) Text {
	var b strings.Builder
	for span, valid := range s.unicodeSpans {
		if valid {
			value := TextOf(fn(span.String()))
			if len(span) == len(s) {
				return value
			}
			span = value
		}
		b.WriteString(string(span))
	}
	return Text(b.String())
}

func textCase(name string) textOp {
	convert := unicode.ToLower
	if strings.HasSuffix(name, "uppercase") {
		convert = unicode.ToUpper
	}
	ascii := strings.HasPrefix(name, "ascii")
	mapRune := func(ch rune) rune {
		if ascii && ch > unicode.MaxASCII {
			return ch
		}
		return convert(ch)
	}
	return func(_ *Runtime, a textArgs) any {
		return a.text(0).transform(func(s string) string { return strings.Map(mapRune, s) })
	}
}

func textIsASCII(_ *Runtime, a textArgs) any {
	s := a.text(0)
	for i := 0; i < len(s); i += 2 {
		if s[i] != 0 || s[i+1] > unicode.MaxASCII {
			return false
		}
	}
	return true
}

func textStripAccents(_ *Runtime, a textArgs) any {
	return a.text(0).transform(func(s string) string {
		plain := strings.Map(func(ch rune) rune {
			if unicode.Is(unicode.Mn, ch) {
				return -1
			}
			return ch
		}, norm.NFD.String(s))
		return norm.NFC.String(plain)
	})
}

func textNormalize(r *Runtime, a textArgs) any {
	form := norm.NFC
	switch strings.ToUpper(a.text(1).String()) {
	case "NFD":
		form = norm.NFD
	case "NFKC":
		form = norm.NFKC
	case "NFKD":
		form = norm.NFKD
	}
	var b textBuilder
	for span, valid := range a.text(0).unicodeSpans {
		if valid {
			b.addNormalized(span.String(), form)
		} else {
			b.add(span)
		}
		if b.overflow {
			break
		}
	}
	return b.result(r)
}

// One character can decompose into many units. Limit expansion while
// normalizing, cutting only between complete normalization segments.
func (b *textBuilder) addNormalized(s string, form norm.Form) {
	var iter norm.Iter
	iter.InitString(form, s)
	var chunk strings.Builder
	for !iter.Done() && !b.overflow {
		chunk.Write(iter.Next())
		if chunk.Len() >= 4096 || iter.Done() {
			b.add(TextOf(chunk.String()))
			chunk.Reset()
		}
	}
}

func textSame(_ *Runtime, a textArgs) any {
	return a.text(0).transform(foldText) == a.text(1).transform(foldText)
}

func foldText(s string) string { return strings.Map(unicode.ToLower, s) }

func textCompare(_ *Runtime, a textArgs) any {
	return int64(cmp.Compare(a.text(0), a.text(1)))
}

func textCompareFold(_ *Runtime, a textArgs) any {
	return int64(cmp.Compare(a.text(0).transform(foldText), a.text(1).transform(foldText)))
}

func textCompareLocale(_ *Runtime, a textArgs) any {
	tag, err := language.Parse(a.text(2).String())
	if err != nil {
		tag = language.English
	}
	// The native French collation orders accents from the end of the
	// word. Request backwards secondary weights through the BCP 47 tag.
	if base, _ := tag.Base(); base.String() == "fr" {
		if french, err := tag.SetTypeForKey("kb", "true"); err == nil {
			tag = french
		}
	}
	var options []collate.Option
	if len(a) < 4 || a[3] != true {
		options = []collate.Option{collate.IgnoreCase}
	}
	c := collate.New(tag, options...)
	return int64(c.CompareString(a.text(0).String(), a.text(1).String()))
}

func textEscape(name string) textOp {
	return func(r *Runtime, a textArgs) any {
		var b textBuilder
		s := a.text(0)
		if name == "strtojson" {
			b.add("\x00\"")
		}
		for len(s) > 0 && !b.overflow {
			ch, n := s.firstRune()
			if name == "strtoxml" && xmlControl(ch) {
				if !b.xmlControl(ch, a.number(1, 0)) {
					r.Fail(fmt.Sprintf("Unsupported character #%d", ch))
					return nil
				}
			} else if out := escapedText(name, ch); out != "" {
				b.add(TextOf(out))
			} else {
				b.add(s[:n])
			}
			s = s[n:]
		}
		if name == "strtojson" {
			b.add("\x00\"")
		}
		return b.result(r)
	}
}

func xmlControl(ch rune) bool {
	return ch > 0 && ch < ' ' && ch != '\r' && ch != '\n' && ch != '\t'
}

func (b *textBuilder) xmlControl(ch rune, mode int64) bool {
	switch mode {
	case 0:
	case 1:
		b.add(TextOf(fmt.Sprintf("&#%d;", ch)))
	default:
		return false
	}
	return true
}

func escapedText(name string, ch rune) string {
	switch name {
	case "strtohtml", "strtoxml":
		return markupEntity(ch, name == "strtoxml")
	case "strtojson":
		return jsonEscape(ch)
	}
	if ch > 255 || ch >= 'A' && ch <= 'Z' || ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9' {
		return ""
	}
	if name == "strtocsstext" {
		return "\\" + string(ch)
	}
	return fmt.Sprintf("&#%d;", ch)
}

func markupEntity(ch rune, xml bool) string {
	switch ch {
	case '&':
		return "&amp;"
	case '<':
		return "&lt;"
	case '>':
		return "&gt;"
	case '"':
		return "&quot;"
	case '\'':
		if xml {
			return "&apos;"
		}
		return "&#39;"
	case '\u00a0':
		if !xml {
			return "&nbsp;"
		}
	}
	return ""
}

func shortJSONEscape(ch rune) string {
	switch ch {
	case '\\', '"':
		return "\\" + string(ch)
	case '\r':
		return `\r`
	case '\n':
		return `\n`
	case '\b':
		return `\b`
	case '\f':
		return `\f`
	case '\t':
		return `\t`
	}
	return ""
}

func jsonEscape(ch rune) string {
	if esc := shortJSONEscape(ch); esc != "" {
		return esc
	}
	if ch < ' ' || utf16.IsSurrogate(ch) {
		return fmt.Sprintf(`\u%04x`, ch)
	}
	return ""
}
