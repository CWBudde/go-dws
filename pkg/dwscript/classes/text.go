package classes

import "strings"

// Both TStrings setters read a NUL-terminated string. CRLF counts as one
// separator and a trailing line break completes the last item.
func parseLines(text string) []string {
	text, _, _ = strings.Cut(text, "\x00")
	var lines []string
	for len(text) > 0 {
		i := strings.IndexAny(text, "\r\n")
		if i < 0 {
			return append(lines, text)
		}
		lines = append(lines, text[:i])
		if text[i] == '\r' && len(text) > i+1 && text[i+1] == '\n' {
			i++
		}
		text = text[i+1:]
	}
	return lines
}

func formatComma(items []string) string {
	if len(items) == 1 && items[0] == "" {
		return `""`
	}
	var b strings.Builder
	for i, s := range items {
		if i > 0 {
			b.WriteByte(',')
		}
		if strings.IndexFunc(s, func(r rune) bool { return r <= ' ' || r == ',' || r == '"' }) < 0 {
			b.WriteString(s)
			continue
		}
		b.WriteByte('"')
		b.WriteString(strings.ReplaceAll(s, `"`, `""`))
		b.WriteByte('"')
	}
	return b.String()
}

// DWScript's CommaText also separates unquoted fields on whitespace.
// A terminal comma adds an empty item, unlike trailing whitespace.
func parseComma(text string) []string {
	text, _, _ = strings.Cut(text, "\x00")
	var fields []string
	rest := skipSpaces(text)
	for rest != "" {
		var item string
		if rest[0] == '"' {
			item, rest = quotedField(rest[1:])
		} else {
			i := 0
			for i < len(rest) && rest[i] > ' ' && rest[i] != ',' {
				i++
			}
			item, rest = rest[:i], rest[i:]
		}
		fields = append(fields, item)
		rest = skipSpaces(rest)
		if strings.HasPrefix(rest, ",") {
			rest = rest[1:]
			if rest == "" {
				fields = append(fields, "")
			}
			rest = skipSpaces(rest)
		}
	}
	return fields
}

func skipSpaces(s string) string {
	for len(s) > 0 && s[0] <= ' ' {
		s = s[1:]
	}
	return s
}

func quotedField(s string) (string, string) {
	var b strings.Builder
	for {
		field, rest, found := strings.Cut(s, `"`)
		b.WriteString(field)
		if !found || !strings.HasPrefix(rest, `"`) {
			return b.String(), rest
		}
		b.WriteByte('"')
		s = rest[1:]
	}
}
