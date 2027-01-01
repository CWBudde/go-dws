package codedom

import (
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/errors"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Outline is a concrete syntax tree with the messages from its parse.
// Both text layouts traverse the same nodes in source order.
type Outline struct {
	root     *node
	messages []diagnostic
}

// Parse reads one Pascal source without resolving names or loading files.
func Parse(code string) *Outline {
	s := parseSource(code)
	r := newReader(s)
	root := &node{label: "Main"}
	root.add(r.main())
	root.children = append(root.before, root.children...)
	root.before = nil
	root.children = append(root.children, r.tail...)
	return &Outline{root: root, messages: s.messages}
}

// Verbose returns one line per node with three spaces per level.
func (o *Outline) Verbose() string { return o.render(false) }

// Compact returns the comma-separated outline with decimal depth prefixes.
func (o *Outline) Compact() string { return o.render(true) }

// ErrorsOnly returns the parser and lexer messages without any tree text.
// The empty string means the source was accepted.
func (o *Outline) ErrorsOnly() string {
	var b strings.Builder
	for _, m := range o.messages {
		b.WriteString(errors.FormatDWScriptError(m.text, m.pos.Line, m.pos.Column))
		b.WriteByte('\n')
	}
	return b.String()
}

func (o *Outline) render(compact bool) string {
	var b strings.Builder
	b.WriteString(o.ErrorsOnly())
	o.root.walk(0, func(depth int, text string) {
		if compact {
			if depth != 0 {
				b.WriteByte(',')
				b.WriteString(strconv.Itoa(depth))
			}
			writeCompactText(&b, text)
		} else {
			b.WriteString(strings.Repeat("   ", depth))
			b.WriteString(text)
			b.WriteByte('\n')
		}
	})
	return b.String()
}

// UCodeDOMTests compacts physical lines. A newline inside a token (for
// example a block comment) starts a line with its own indentation.
func writeCompactText(b *strings.Builder, text string) {
	for {
		i := strings.IndexAny(text, "\r\n")
		if i < 0 {
			b.WriteString(text)
			return
		}
		b.WriteString(text[:i])
		if text[i] == '\r' && i+1 < len(text) && text[i+1] == '\n' {
			i++
		}
		b.WriteByte(',')
		text = text[i+1:]
		rest := strings.TrimLeftFunc(text, func(r rune) bool { return r <= ' ' && r != '\r' && r != '\n' })
		if spaces := len(text) - len(rest); spaces > 1 {
			b.WriteString(strconv.Itoa(spaces / 3))
		}
		text = rest
	}
}

type node struct {
	label            string
	token            *piece
	before, children []*node
}

func (n *node) walk(depth int, emit func(int, string)) {
	emit(depth, n.label)
	for _, child := range n.children {
		child.walk(depth+1, emit)
	}
}

func group(label string, children ...*node) *node {
	n := &node{label: label}
	n.add(children...)
	return n
}

// A standalone comment before the first child precedes the whole group.
// Between children it belongs to their narrowest enclosing node.
func (n *node) add(children ...*node) {
	for _, child := range children {
		if child == nil {
			continue
		}
		if n.token == nil && len(n.children) == 0 {
			n.before = child.before
		} else {
			n.children = append(n.children, child.before...)
		}
		child.before = nil
		n.children = append(n.children, child)
	}
}

func leaf(p *piece) *node {
	text := p.text
	if p.kind == token.COMMENT && p.lineFeed {
		text = strings.TrimRightFunc(text, func(r rune) bool { return r <= ' ' })
	}
	kind := p.caption()
	label := "Token " + kind
	if kind != text {
		label += " <<" + text + ">>"
	}
	if p.preLine {
		label += " [PL]"
	}
	if p.lineFeed {
		label += " [LF]"
	}
	return &node{label: label, token: p}
}

func (p piece) caption() string {
	switch p.kind {
	case token.IDENT:
		// The compiler treats calling conventions as contextual identifiers.
		switch word := ident.Normalize(p.text); word {
		case "register", "pascal", "cdecl", "safecall", "stdcall", "fastcall", "reference":
			return word
		}
		return "name"
	case token.STEP, token.SELF, token.NULL, token.UNASSIGNED, token.EXPLICIT:
		return "name"
	case token.INT:
		return "Integer Literal"
	case token.FLOAT:
		return "Float Literal"
	case token.STRING, token.CHAR:
		return "UnicodeString Literal"
	case token.COMMENT:
		return "comment"
	case token.SWITCH:
		return "switch"
	case token.TRUE:
		return "True"
	case token.FALSE:
		return "False"
	}
	if p.kind.IsKeyword() {
		return ident.Normalize(p.text)
	}
	return p.text
}
