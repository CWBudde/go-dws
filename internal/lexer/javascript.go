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
	for i := 0; i < len(text); {
		start := i
		if next := jsTrivia(text, i); next != i {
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
		if ident.Equal(text[start:i], "end") && (start == 0 || text[start-1] != '.') {
			return start, true
		}
	}
	return len(text), false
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
		l.readChar()
	}
	return NewToken(ASM, l.input[start-3:end], pos)
}

func jsTrivia(text string, i int) int {
	switch ch := text[i]; ch {
	case '"', '\'', '`':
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
	}
	return i
}
