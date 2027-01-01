package inifiles

import (
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// Both sections and keys retain the order and spelling of the first
// insertion. Updating a value does not move it to the end of the file.
type ordered[T any] struct {
	values map[string]T
	names  []string
}

func (o *ordered[T]) get(name string) (T, bool) {
	v, ok := o.values[ident.Normalize(name)]
	return v, ok
}

func (o *ordered[T]) set(name string, value T) {
	if o.values == nil {
		o.values = make(map[string]T)
	}
	key := ident.Normalize(name)
	if _, ok := o.values[key]; !ok {
		o.names = append(o.names, name)
	}
	o.values[key] = value
}

func (o *ordered[T]) remove(name string) {
	key := ident.Normalize(name)
	if _, ok := o.values[key]; !ok {
		return
	}
	delete(o.values, key)
	o.names = slices.DeleteFunc(o.names, func(n string) bool { return ident.Normalize(n) == key })
}

type section = ordered[string]
type document struct{ ordered[*section] }

func (d *document) ensure(name string) *section {
	s, ok := d.get(name)
	if !ok {
		s = new(section)
		d.set(name, s)
	}
	return s
}

func parse(content string) *document {
	d := new(document)
	var current *section
	// TIniFile.CreateInMemory obtains its lines from TStringList.Text.
	// Empty lines have no effect, including the LF half of a CRLF pair.
	content, _, _ = strings.Cut(content, "\x00")
	for raw := range strings.SplitSeq(strings.ReplaceAll(content, "\r", "\n"), "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "" || line[0] == ';':
			continue
		case line[0] == '[' && line[len(line)-1] == ']':
			current = d.ensure(strings.TrimSpace(line[1 : len(line)-1]))
		case current != nil:
			if name, value, ok := strings.Cut(line, "="); ok {
				current.set(strings.TrimSpace(name), strings.TrimSpace(value))
			}
		}
	}
	return d
}

func (d *document) text() string {
	var b strings.Builder
	for _, name := range d.names {
		b.WriteByte('[')
		b.WriteString(name)
		b.WriteString("]\r\n")
		s, _ := d.get(name)
		for _, key := range s.names {
			v, _ := s.get(key)
			b.WriteString(key)
			b.WriteByte('=')
			b.WriteString(v)
			b.WriteString("\r\n")
		}
		b.WriteString("\r\n")
	}
	return b.String()
}
