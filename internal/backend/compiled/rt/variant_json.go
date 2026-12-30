package rt

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Decode tokens in source order. Decoding through map[string]any would
// lose object member order, duplicate positions and integer precision.
type nativeJSONReader struct {
	decoder   *json.Decoder
	remaining int
}

func variantNativeParse(r *Runtime, args []any) any {
	source := strings.TrimSpace(r.StringValue(args[0]).String())
	if source == "" {
		return nil
	}
	d := json.NewDecoder(strings.NewReader(source))
	d.UseNumber()
	reader := nativeJSONReader{decoder: d, remaining: MaxElements}
	value, err := reader.read(0)
	if err != nil {
		r.Fail("JSON parse error: " + err.Error())
		return nil
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		r.Fail("JSON parse error: trailing input")
		return nil
	}
	return value
}

func (p *nativeJSONReader) read(depth int) (*jsonValue, error) {
	if p.remaining == 0 {
		return nil, errors.New("too many JSON values")
	}
	p.remaining--
	token, err := p.decoder.Token()
	if err != nil {
		return nil, err
	}
	switch x := token.(type) {
	case nil:
		return &jsonValue{leaf: Null{}}, nil
	case string:
		return &jsonValue{leaf: TextOf(x)}, nil
	case bool:
		return &jsonValue{leaf: x}, nil
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return &jsonValue{leaf: i}, nil
		}
		n, err := x.Float64()
		if err != nil {
			return nil, errors.New("JSON number out of range")
		}
		return &jsonValue{leaf: n}, nil
	case json.Delim:
		if depth >= 1024 {
			return nil, errors.New("too many nested JSON containers")
		}
		return p.container(x, depth+1)
	default:
		return nil, fmt.Errorf("unexpected JSON token %v", x)
	}
}

func (p *nativeJSONReader) container(open json.Delim, depth int) (*jsonValue, error) {
	v := &jsonValue{array: open == '['}
	seen := make(map[string]int)
	for p.decoder.More() {
		if !v.array {
			key, err := p.decoder.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, errors.New("expected a JSON object key")
			}
			seen[name] = len(v.keys)
			v.keys = append(v.keys, name)
		}
		item, err := p.read(depth)
		if err != nil {
			return nil, err
		}
		v.items = append(v.items, item)
	}
	// Decoder.Token checks a closing delimiter against the opening one.
	if _, err := p.decoder.Token(); err != nil {
		return nil, err
	}
	if len(seen) != len(v.keys) {
		v.keepLast(seen)
	}
	return v, nil
}

// Repeated names keep the value and position of their final occurrence.
// Compact once so a long sequence of repeated keys stays linear.
func (v *jsonValue) keepLast(last map[string]int) {
	n := 0
	for i, key := range v.keys {
		if last[key] == i {
			v.keys[n], v.items[n] = key, v.items[i]
			n++
		}
	}
	v.keys = slices.Delete(v.keys, n, len(v.keys))
	v.items = slices.Delete(v.items, n, len(v.items))
}

func variantIndex(r *Runtime, args []any) any {
	switch x := unboxInline(args[0]).(type) {
	case *jsonValue:
		if x != nil {
			return x.index(args[1])
		}
	case *Array:
		// JSON connector misses yield Unassigned. Boxed script arrays keep
		// their declared bounds and the normal checked subscript errors.
		if n, ok := args[1].(int64); ok && x != nil {
			if offset := r.arrayOffset(n, x.Low, len(x.Cells), r.At); offset >= 0 {
				return boxInline(x.Cells[offset].Value)
			}
		}
	}
	return nil
}

func (v *jsonValue) index(key any) any {
	switch k := key.(type) {
	case int64:
		if k >= 0 && k < int64(len(v.items)) {
			return v.items[k]
		}
	case Text:
		// JSON property names are case-sensitive data, not identifiers.
		if i := slices.Index(v.keys, k.String()); i >= 0 {
			return v.items[i]
		}
	}
	return nil
}

func variantLengthMember(r *Runtime, args []any) any {
	value := unboxInline(args[0])
	switch x := scalar(value).(type) {
	case Text:
		var n int64
		for len(x) > 0 {
			_, size := x.firstRune()
			n++
			x = x[size:]
		}
		if _, ok := value.(*jsonValue); ok {
			return &jsonValue{leaf: n}
		}
		return n
	case *jsonValue:
		if x.array {
			return &jsonValue{leaf: int64(len(x.items))}
		}
	case *Array:
		if x != nil {
			return int64(len(x.Cells))
		}
	}
	return variantIndex(r, args)
}

// Only comparisons convert a container to a scalar. Indexing and length
// queries still require the original ordered container.
func (r *Runtime) comparisonScalar(value any) any {
	v := scalar(value)
	if container, ok := v.(*jsonValue); ok {
		return r.jsonText(container)
	}
	return v
}

// A scalar read through a connector prints as a script value, except that
// JSON null retains its spelling. Containers use compact, ordered JSON.
func (r *Runtime) jsonText(j *jsonValue) Text {
	if j == nil {
		return ""
	}
	if _, ok := j.leaf.(Null); ok {
		return TextOf("null")
	}
	if j.leaf != nil {
		return r.StringValue(j.leaf)
	}
	var b textBuilder
	b.jsonContainer(j)
	if b.overflow {
		r.Fail("Invalid string length")
		return ""
	}
	return Text(b.buf.String())
}

func (b *textBuilder) jsonContainer(j *jsonValue) {
	open, closeText := Text("\x00{"), Text("\x00}")
	if j.array {
		open, closeText = "\x00[", "\x00]"
	}
	b.add(open)
	for i, item := range j.items {
		if b.overflow {
			return
		}
		if i > 0 {
			b.add("\x00,")
		}
		if !j.array {
			b.jsonString(TextOf(j.keys[i]))
			b.add("\x00:")
		}
		b.jsonItem(scalar(item))
	}
	b.add(closeText)
}

func (b *textBuilder) jsonItem(value any) {
	switch x := value.(type) {
	case *jsonValue:
		b.jsonContainer(x)
	case Null:
		b.add(TextOf("null"))
	case Text:
		b.jsonString(x)
	case int64:
		b.add(TextOf(strconv.FormatInt(x, 10)))
	case float64:
		// The native writer preserves integral doubles in the signed 64-bit
		// range. The upper bound must exclude 2^63.
		if x >= math.MinInt64 && x < 1<<63 && math.Trunc(x) == x {
			b.add(TextOf(strconv.FormatInt(int64(x), 10)))
		} else {
			b.add(TextOf(realText(x)))
		}
	case bool:
		b.add(TextOf(strconv.FormatBool(x)))
	}
}

func (b *textBuilder) jsonString(s Text) {
	b.add("\x00\"")
	// DWScript JSON escapes every unit from U+0100 onwards, so a
	// supplementary character produces two uppercase surrogate escapes.
	for len(s) >= 2 && !b.overflow {
		ch, _ := s[:2].firstRune()
		switch esc := shortJSONEscape(ch); {
		case esc != "":
			b.add(TextOf(esc))
		case ch == '/':
			b.add(TextOf(`\/`))
		case ch < ' ' || ch >= 0x100:
			b.add(TextOf(fmt.Sprintf(`\u%04X`, ch)))
		default:
			b.add(s[:2])
		}
		s = s[2:]
	}
	b.add("\x00\"")
}
