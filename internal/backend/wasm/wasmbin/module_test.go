package wasmbin

import (
	"bytes"
	"context"
	"math"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCode_Immediates(t *testing.T) {
	for _, tc := range []struct {
		want  []byte
		value int64
	}{
		{[]byte{0}, 0},
		{[]byte{0x3f}, 63},
		{[]byte{0xc0, 0}, 64},
		{[]byte{0x40}, -64},
		{[]byte{0xbf, 0x7f}, -65},
		{[]byte{0x9b, 0xf1, 0x59}, -624485},
		{[]byte{0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x80, 0x7f}, math.MinInt64},
		{[]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0}, math.MaxInt64},
	} {
		var got Code
		got.S(tc.value)
		if !bytes.Equal(got, tc.want) {
			t.Errorf("S(%d) = %x, want %x", tc.value, got, tc.want)
		}
	}
	var got Code
	got.U(127)
	got.U(128)
	got.U(math.MaxUint32)
	got.F(math.Float64frombits(0x7ff80000000000ab))
	want := []byte{127, 128, 1, 255, 255, 255, 255, 15, 0xab, 0, 0, 0, 0, 0, 0xf8, 0x7f}
	if !bytes.Equal(got, want) {
		t.Errorf("immediates = %x, want %x", got, want)
	}
	if Ref(64) != "\x63\xc0\x00" {
		t.Errorf("heap type index must be signed, got %x", Ref(64))
	}
}

func TestModule_Declaration(t *testing.T) {
	var m Module
	if b, err := m.Bytes(); err != nil || string(b) != "\x00asm\x01\x00\x00\x00" {
		t.Fatalf("empty module = %x, %v", b, err)
	}
	sig := m.Signature(nil, "")
	if sig != m.Signature([]Type{}, "") || sig == m.Signature(nil, I32) {
		t.Fatal("signature interning failed")
	}
	m.Import("noop", sig)
	f := m.Function(sig)
	if _, err := m.Bytes(); err == nil {
		t.Fatal("accepted missing function body")
	}
	m.Define(f, nil, nil)
	if _, err := m.Bytes(); err != nil {
		t.Fatalf("empty body: %v", err)
	}
}

func TestModule_InvalidDeclarations(t *testing.T) {
	for name, invalid := range map[string]func(*Module){
		"void global":       func(m *Module) { m.Global("") },
		"late import":       func(m *Module) { m.Import("late", 0) },
		"define import":     func(m *Module) { m.Define(0, nil, nil) },
		"define undeclared": func(m *Module) { m.Define(2, nil, nil) },
		"duplicate body":    func(m *Module) { m.Define(1, nil, nil) },
	} {
		t.Run(name, func(t *testing.T) {
			var m Module
			sig := m.Signature(nil, "")
			m.Import("noop", sig)
			m.Define(m.Function(sig), nil, nil)
			invalid(&m)
			if _, err := m.Bytes(); err == nil {
				t.Fatal("expected invalid declaration error")
			}
		})
	}
}

func TestModule_Node(t *testing.T) {
	var m Module
	// Exercise multi-byte type indices, vector counts, names and body sizes.
	for range 128 {
		m.Struct()
	}
	box := m.Struct(I64)
	m.ImportTag("failure", m.Signature([]Type{Extern}, ""))
	check := m.Import("check", m.Signature([]Type{I32, I64, F64, Extern}, ""))
	ref := m.Global(Ref(box))
	num := m.Global(I64)
	flt := m.Global(F64)
	obj := m.Global(Extern)
	flag := m.Global(I32)
	run := m.Function(m.Signature([]Type{Extern}, I64))
	read := m.Function(m.Signature([]Type{Ref(box)}, I64))
	m.Export(strings.Repeat("ü", 65), run)

	var readBody Code
	readBody.Op(LocalGet, 0, GC, StructGet)
	readBody.U(box)
	readBody.U(0)
	m.Define(read, nil, readBody)

	var body Code
	body.Op(GlobalGet)
	body.U(ref)
	body.Op(RefIsNull, GlobalSet)
	body.U(flag)
	for _, i := range []uint32{flag, num, flt, obj} {
		body.Op(GlobalGet)
		body.U(i)
	}
	body.Op(Call)
	body.U(check)
	body.Op(Try, Empty, LocalGet, 0, Throw, 0, Catch, 0, GlobalSet)
	body.U(obj)
	body.Op(End, I64Const, 0, GC, StructNew)
	body.U(box)
	body.Op(GlobalSet)
	body.U(ref)
	body.Op(GlobalGet)
	body.U(ref)
	body.Op(I64Const)
	body.S(math.MinInt64)
	body.Op(GC, StructSet)
	body.U(box)
	body.U(0)
	body.Op(GlobalGet)
	body.U(ref)
	body.Op(Call)
	body.U(read)
	body.Op(LocalSet)
	body.U(129)
	body.Op(I32Const, 0, LocalGet)
	body.U(129)
	body.Op(F64Const)
	body.F(-1.25)
	body.Op(GlobalGet)
	body.U(obj)
	body.Op(Call)
	body.U(check)
	for range 64 {
		body.Op(I32Const, 0, Drop)
	}
	body.Op(LocalGet)
	body.U(129)
	var locals []Type
	for range 128 {
		locals = append(locals, I32)
	}
	m.Define(run, append(locals, I64), body)

	b, err := m.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	if again, err := m.Bytes(); err != nil || !bytes.Equal(again, b) {
		t.Fatalf("unstable module: %v", err)
	}

	const script = `
const assert = require("node:assert/strict");
const mod = new WebAssembly.Module(require("node:fs").readFileSync(0));
const failure = new WebAssembly.Tag({parameters: ["externref"]});
const calls = [];
const host = {failure, check: (...args) => calls.push(args)};
const instance = new WebAssembly.Instance(mod, {host});
const object = {};
assert.equal(instance.exports["ü".repeat(65)](object), -(1n << 63n));
assert.deepEqual(calls, [[1, 0n, 0, null], [0, -(1n << 63n), -1.25, object]]);
assert.equal(calls[1][3], object);
`
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-e", script)
	cmd.Stdin = bytes.NewReader(b)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, output)
	}
}
