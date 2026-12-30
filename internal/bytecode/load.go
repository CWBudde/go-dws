package bytecode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

// ReadProgram reads one complete DWC file, rejecting oversized input even
// when the reader cannot report a length.
func ReadProgram(r io.Reader) (*Program, error) {
	var header [len(artifactHeader)]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return nil, fmt.Errorf("read bytecode header: %w", err)
	}
	if err := checkHeader(header[:]); err != nil {
		return nil, err
	}
	data := bytes.NewBuffer(header[:])
	if _, err := data.ReadFrom(io.LimitReader(r, int64(maxArtifactBytes-len(header)+1))); err != nil {
		return nil, fmt.Errorf("read bytecode: %w", err)
	}
	return Load(data.Bytes())
}

// Load relinks DWC 2.0 without source or an interpreter. Reconstruct the
// typed control-flow graph transiently so fresh compilation and loading share
// one verifier, one signature binder and one set of dispatch checks.
func Load(data []byte) (*Program, error) {
	if err := checkHeader(data); err != nil {
		return nil, err
	}
	d := decoder{data: data, at: len(artifactHeader), remaining: maxTableEntries}
	m := d.module()
	if d.err != nil {
		return nil, d.err
	}
	if d.at != len(data) {
		return nil, fmt.Errorf("bytecode: %d trailing bytes", len(data)-d.at)
	}
	p, err := Compile(m)
	if err != nil {
		// A persisted declaration that cannot be linked invalidates the
		// artifact. Do not classify it as a source coverage limitation.
		return nil, fmt.Errorf("invalid bytecode program: %v", err)
	}
	return p, nil
}

func checkHeader(data []byte) error {
	switch {
	case len(data) > maxArtifactBytes:
		return fmt.Errorf("bytecode: artifact exceeds %d bytes", maxArtifactBytes)
	case len(data) < len(artifactHeader):
		return fmt.Errorf("bytecode header: %w", io.ErrUnexpectedEOF)
	case string(data[:4]) != artifactMagic:
		return errors.New("invalid bytecode magic")
	case string(data[:7]) != artifactHeader[:7]:
		return fmt.Errorf("unsupported bytecode version %d.%d.%d (expected 2.0.0), recompile from source", data[4], data[5], data[6])
	case data[7] != 0:
		return fmt.Errorf("unsupported bytecode flags %#x", data[7])
	}
	return nil
}

// Counts are checked against both the remaining input and one shared
// allocation budget before any table is made. The first fault is sticky.
type decoder struct {
	err           error
	data          []byte
	at, remaining int
}

func (d *decoder) fail(format string, args ...any) {
	if d.err == nil {
		d.err = fmt.Errorf("bytecode at offset %d: %s", d.at, fmt.Sprintf(format, args...))
	}
}

func (d *decoder) read(n int) []byte {
	if d.err != nil {
		return nil
	}
	if n < 0 || n > len(d.data)-d.at {
		d.err = fmt.Errorf("bytecode at offset %d: %w", d.at, io.ErrUnexpectedEOF)
		return nil
	}
	d.at += n
	return d.data[d.at-n : d.at]
}
func (d *decoder) u8() byte {
	if buf := d.read(1); buf != nil {
		return buf[0]
	}
	return 0
}
func (d *decoder) u32() uint32 {
	if buf := d.read(4); buf != nil {
		return binary.LittleEndian.Uint32(buf)
	}
	return 0
}
func (d *decoder) u64() uint64 {
	if buf := d.read(8); buf != nil {
		return binary.LittleEndian.Uint64(buf)
	}
	return 0
}
func (d *decoder) number() int {
	n := d.u32()
	if n > math.MaxInt32 {
		d.fail("out-of-range integer %d", n)
		return 0
	}
	return int(n)
}
func (d *decoder) count(what string, minBytes int) int {
	return d.limited(what, minBytes, maxTableEntries)
}
func (d *decoder) limited(what string, minBytes, limit int) int {
	n := d.number()
	if n > limit || n > d.remaining || n > (len(d.data)-d.at)/minBytes {
		d.fail("invalid %s count %d", what, n)
		return 0
	}
	d.remaining -= n
	return n
}
func (d *decoder) label() string {
	n := d.number()
	if n > maxLabelBytes {
		d.fail("label exceeds %d bytes", maxLabelBytes)
		return ""
	}
	return string(d.read(n))
}
func (d *decoder) text() string { return string(d.read(d.number())) }
func (d *decoder) boolean() bool {
	v := d.u8()
	if v > 1 {
		d.fail("invalid boolean %d", v)
	}
	return v == 1
}
func (d *decoder) pos() token.Position {
	return token.Position{Line: d.number(), Column: d.number()}
}

func ref[T any](d *decoder, items []*T, id uint32, what string) *T {
	if id == 0 {
		return nil
	}
	if uint64(id) > uint64(len(items)) {
		d.fail("invalid %s index %d", what, id)
		return nil
	}
	return items[id-1]
}

func (d *decoder) module() *ir.Module {
	m := &ir.Module{}
	m.Functions = make([]*ir.Function, d.limited("function", 29, maxDeclarations))
	for i := range m.Functions {
		m.Functions[i] = &ir.Function{}
	}
	m.Types = make([]ir.TypeDef, d.limited("type", 61, maxDeclarations))
	for i := range m.Types {
		d.typedef(m, i)
		if d.err != nil {
			return nil
		}
	}
	m.Globals = make([]*ir.Global, d.count("global", 4))
	for i := range m.Globals {
		m.Globals[i] = &ir.Global{Type: ir.Type(d.u32())}
	}
	for _, f := range m.Functions {
		r := routineDecoder{decoder: d, module: m, fn: f}
		r.function()
		if d.err != nil {
			return nil
		}
	}
	return m
}

func (d *decoder) typedef(m *ir.Module, i int) {
	t := &m.Types[i]
	t.Kind = ir.TypeKind(d.u8())
	t.Name = d.label()
	t.Elem = ir.Type(d.u32())
	t.Key = ir.Type(d.u32())
	t.Parent = ir.Type(d.u32())
	t.Return = ir.Type(d.u32())
	t.Destructor = ref(d, m.Functions, d.u32(), "destructor")
	t.Low, t.Len = int64(d.u64()), int64(d.u64())
	t.Params = make([]ir.Type, d.limited("type parameter", 4, maxOperands))
	for j := range t.Params {
		t.Params[j] = ir.Type(d.u32())
	}
	t.Fields = make([]ir.Field, d.count("field", 8))
	for j := range t.Fields {
		t.Fields[j] = ir.Field{Name: d.label(), Type: ir.Type(d.u32())}
	}
	t.Members = make([]ir.EnumMember, d.count("member", 12))
	for j := range t.Members {
		t.Members[j] = ir.EnumMember{Name: d.label(), Ordinal: int64(d.u64())}
	}
	class := ir.Type(i) + ir.FirstUser
	for range d.count("interface", 5) {
		m.Interfaces = append(m.Interfaces, ir.Implementation{Class: class, Interface: ir.Type(d.u32()), Indirect: d.boolean()})
	}
	for range d.count("method", 12) {
		method := ir.Method{Class: class, Signature: ref(d, m.Functions, d.u32(), "signature"), Slot: d.number(), Target: ref(d, m.Functions, d.u32(), "target")}
		m.Dispatch = append(m.Dispatch, method)
	}
}
