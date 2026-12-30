package lexer

import (
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// WithFilterScript enables single-token JavaScript asm regions. In
// particular, JS braces cannot introduce DWScript compiler directives.
func WithFilterScript(enabled bool) LexerOption {
	return func(l *Lexer) { l.filterScript = enabled }
}

// ScanJavaScript returns the byte offset of the closing end keyword in
// the text after asm. A callback receives each unquoted @name or @obj.key
// reference. Both the template scanner and the parser use this grammar.
func ScanJavaScript(text string, binding func(start, end int)) (int, bool) {
	var templates jsTemplates
	for i := 0; i < len(text); {
		start := i
		if next := templates.skip(text, i); next != i {
			i = next
			continue
		}
		if text[i] == '@' {
			i = jsWord(text, i+1)
			for i < len(text) && text[i] == '.' {
				next := jsWord(text, i+1)
				if next == i+1 {
					break
				}
				i = next
			}
			if binding != nil {
				binding(start, i)
			}
			continue
		}
		i = jsWord(text, i)
		if i == start {
			i++
			continue
		}
		if len(templates) == 0 && jsEnd(text, start, i) {
			return start, true
		}
	}
	return len(text), false
}

// Each open template interpolation keeps its own object/block brace depth.
// Only the embedded expressions can bind DWScript variables. Keeping this
// stack explicitly avoids recursion for deeply nested template literals.
type jsTemplates []int

func (t *jsTemplates) skip(text string, i int) int {
	top := len(*t) - 1
	switch text[i] {
	case '`':
		return t.literal(text, i+1)
	case '{':
		if top >= 0 {
			(*t)[top]++
		}
		return i + 1
	case '}':
		if top >= 0 {
			if (*t)[top] == 0 {
				*t = (*t)[:top]
				return t.literal(text, i+1)
			}
			(*t)[top]--
		}
		return i + 1
	}
	return jsTrivia(text, i)
}

func (t *jsTemplates) literal(text string, i int) int {
	for ; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '`':
			return i + 1
		case '$':
			if i+1 < len(text) && text[i+1] == '{' {
				*t = append(*t, 0)
				return i + 2
			}
		}
	}
	return len(text)
}

func jsEnd(text string, start, end int) bool {
	if !ident.Equal(text[start:end], "end") {
		return false
	}
	// Member names and object keys are part of JavaScript.
	before := strings.TrimRight(text[:start], " \r\n\t")
	after := strings.TrimLeft(text[end:], " \r\n\t")
	return !strings.HasSuffix(before, ".") && !strings.HasPrefix(after, ":")
}

func jsWord(text string, i int) int {
	for i < len(text) {
		r, n := utf8.DecodeRuneInString(text[i:])
		if !isLetter(r) && !isDigit(r) && r != '$' {
			break
		}
		i += n
	}
	return i
}

func (l *Lexer) javascript(pos Position) Token {
	start := l.position
	n, closed := ScanJavaScript(l.input[start:], nil)
	if closed {
		n += 3
	}
	end := start + n
	for l.position < end && l.position < len(l.input) {
		if l.ch == '\n' {
			l.line++
			l.column = 0
		}
		l.readChar()
	}
	return NewToken(ASM, l.input[start-3:end], pos)
}

func jsTrivia(text string, i int) int {
	switch ch := text[i]; ch {
	case '"', '\'':
		i++
		for i < len(text) {
			c := text[i]
			i++
			if c == '\\' && i < len(text) {
				i++
				continue
			}
			if c == ch {
				break
			}
		}
		return i
	case '/':
		if strings.HasPrefix(text[i:], "//") {
			n := strings.IndexByte(text[i:], '\n')
			if n < 0 {
				return len(text)
			}
			return i + n
		}
		if strings.HasPrefix(text[i:], "/*") {
			n := strings.Index(text[i+2:], "*/")
			if n < 0 {
				return len(text)
			}
			return i + n + 4
		}
		return jsPattern(text, i)
	}
	return i
}

// A slash can be either division or the start of a regular expression.
// In expression-start positions skip escaped slashes and character classes.
func jsPattern(text string, start int) int {
	left := strings.TrimRight(text[:start], " \t\r\n")
	if left != "" && !strings.ContainsRune("=([{,:;!?&|+-*%^~<>", rune(left[len(left)-1])) && !strings.HasSuffix(left, "return") {
		return start
	}
	group := false
	for i := start + 1; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '[':
			group = true
		case ']':
			group = false
		case '\n', '\r':
			return start
		case '/':
			if !group {
				return i + 1
			}
		}
	}
	return start
}
