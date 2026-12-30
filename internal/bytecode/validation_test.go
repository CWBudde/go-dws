package bytecode

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/ir"
)

const validateSource = `procedure Hidden(n: Integer);
begin
 try PrintLn(n div 2) except PrintLn('caught') end;
end;
PrintLn('before');`

func rejectArtifact(t testing.TB, data []byte) {
	t.Helper()
	if p, err := Load(data); p != nil || err == nil || errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("invalid bytecode accepted, error %v", err)
	}
}

func TestRejectArtifactLengths(t *testing.T) {
	data := artifact(t, compileSource(t, validateSource))
	for i := range data {
		rejectArtifact(t, data[:i])
	}
	rejectArtifact(t, append(bytes.Clone(data), 0))
	for _, offset := range []int{8, 12, 16, 21} {
		bad := bytes.Clone(data)
		binary.LittleEndian.PutUint32(bad[offset:], math.MaxUint32)
		rejectArtifact(t, bad)
	}
	var badReader = io.MultiReader(bytes.NewReader(data), brokenReader{})
	if p, err := ReadProgram(badReader); p != nil || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("read: %v", err)
	}
}

type brokenReader struct{}

func (brokenReader) Read([]byte) (int, error) { return 0, io.ErrClosedPipe }

func TestRejectArtifactTables(t *testing.T) {
	for _, tc := range []struct {
		edit func(f *routine)
		name string
	}{
		{name: "unknown opcode", edit: func(f *routine) { f.blocks[0].code[0].op = 255 }},
		{name: "bad callee", edit: func(f *routine) { f.blocks[0].code[0].callee = 99 }},
		{name: "wrong slot type", edit: func(f *routine) { f.slots[1] = ir.Void }},
		{name: "too many registers", edit: func(f *routine) { f.slots = append(f.slots, ir.Int) }},
		{name: "bad result", edit: func(f *routine) { f.blocks[0].code[0].dst = math.MaxUint32 }},
		{name: "bad operand", edit: func(f *routine) { f.blocks[0].code[0].args = []uint32{0} }},
		{name: "bad position", edit: func(f *routine) { f.blocks[0].code[0].line = 0; f.blocks[0].code[0].column = 5 }},
		{name: "bad jump", edit: func(f *routine) { f.blocks[0].edges[0].target = 1 << 20 }},
		{name: "wrong edge arguments", edit: func(f *routine) { f.blocks[0].edges[0].moves = []move{{dst: 1, src: 1}} }},
		{name: "handler out of range", edit: func(f *routine) { f.regions[1].handler = 1 << 20 }},
		{name: "handler at entry", edit: func(f *routine) { f.regions[1].handler = 0 }},
		{name: "cyclic parent", edit: func(f *routine) { f.regions[1].parent = 1 }},
		{name: "bad region kind", edit: func(f *routine) { f.regions[1].kind = 0 }},
		{name: "unknown region", edit: func(f *routine) { f.blocks[0].region = 999 }},
		{name: "invalid terminator", edit: func(f *routine) { f.blocks[0].kind = 255 }},
		{name: "line break in name", edit: func(f *routine) { f.name = "name\nforged" }},
		{name: "name too long", edit: func(f *routine) { f.name = strings.Repeat("x", 4097) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, validateSource)
			var hidden *routine
			for i := range p.routines {
				if p.routines[i].name == "Hidden" {
					hidden = &p.routines[i]
				}
			}
			if hidden == nil {
				t.Fatal("missing uncalled routine")
			}
			tc.edit(hidden)
			rejectArtifact(t, artifact(t, p))
		})
	}
}

func TestRejectArtifactBuiltins(t *testing.T) {
	// The name is valid, the hidden signature is not. A preceding observable
	// instruction in main must never be reached.
	for _, name := range []string{"unknown", "savetexttofile", "abs", "strsplit", "exception.is", "object.assign"} {
		p := compileSource(t, validateSource)
		changed := false
		for i, sig := range p.layout.Functions {
			if sig.Name == "println" && len(sig.Params) == 1 && sig.Params[0] == uint32(ir.Int) {
				p.routines[i].name = name
				changed = true
			}
		}
		if !changed {
			t.Fatal("missing integer println")
		}
		rejectArtifact(t, artifact(t, p))
	}
}

func TestRejectBuiltinCallbacks(t *testing.T) {
	// A builtin with the right argument and result types still has no script
	// frame for dispatch. It must not be used as a destructor or method.
	for _, via := range []string{"method", "destructor"} {
		t.Run(via, func(t *testing.T) {
			m := checkedModule(t, "PrintLn(42);")
			class := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "T"})
			fn := m.AddFunction("object.free", ir.Void)
			fn.Builtin = true
			fn.AddParam("Self", class)
			if via == "destructor" {
				m.Types[class-ir.FirstUser].Destructor = fn
			} else {
				sig := m.AddFunction("T.Drop", ir.Void)
				sig.Abstract = true
				sig.AddParam("Self", class)
				m.Dispatch = append(m.Dispatch, ir.Method{Signature: sig, Class: class, Target: fn})
			}
			if p, err := Compile(m); err == nil || p != nil {
				t.Fatal("accepted a builtin as script code")
			}
		})
	}
}

func TestRejectArtifactResourceLimits(t *testing.T) {
	p := compileSource(t, "PrintLn(42);")
	var parent rt.ID
	for range 257 {
		p.layout.Types = append(p.layout.Types, rt.Type{Kind: rt.Class, Name: "C", Parent: parent})
		parent = rt.ID(len(p.layout.Types) - 1)
	}
	rejectArtifact(t, artifact(t, p))
	p = compileSource(t, "PrintLn(42);")
	// All the registers are locally valid and have definitions.
	f := &p.routines[1]
	b := &f.blocks[0]
	for len(f.slots) <= 65536 {
		b.code = append(b.code, operation{op: ir.OpConst, constant: literal(true), dst: uint32(len(f.slots))})
		f.slots = append(f.slots, ir.Bool)
	}
	rejectArtifact(t, artifact(t, p))
}

func FuzzLoad(f *testing.F) {
	seeds := [][]byte{
		artifact(f, compileSource(f, validateSource)),
		artifact(f, compileSource(f, "var x:=0; for var i:=1 to 5 do x+=i; PrintLn(x);")),
		artifact(f, compileSource(f, "type I=interface procedure M; end; type C=class(I) procedure M; begin Print(1) end; end; var v:I:=new C; v.M;")),
		artifact(f, compileSource(f, "type T=record n:Integer; end; var xs:array of T; xs.SetLength(1); xs[0].n:=42; PrintLn(xs[0].n);")),
	}
	for i, s := range seeds {
		f.Add(s, uint8(i))
		f.Add([]byte{0, 31, 255}, uint8(i))
	}
	f.Add([]byte{}, uint8(0))
	f.Fuzz(func(t *testing.T, data []byte, seed uint8) {
		if len(data) > 65536 {
			return
		}
		validateRoundTrip(t, data)
		// Small patches preserve the header and lengths often enough to exercise
		// the graph verifier and signature binder deep in larger programs.
		mutated := bytes.Clone(seeds[int(seed)%len(seeds)])
		for i := 0; i+3 <= len(data) && i < 96; i += 3 {
			offset := int(binary.LittleEndian.Uint16(data[i:])) % len(mutated)
			mutated[offset] ^= data[i+2]
		}
		validateRoundTrip(t, mutated)
	})
}

func validateRoundTrip(t *testing.T, data []byte) {
	t.Helper()
	p, err := Load(data)
	if err != nil {
		if p != nil {
			t.Fatal("partial program on error")
		}
		return
	}
	if p == nil {
		t.Fatal("nil program on success")
	}
	if !bytes.Equal(artifact(t, p), data) {
		t.Fatal("non-canonical bytecode accepted")
	}
	if err := p.Disassemble(io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestArtifactHeaderStopsRead(t *testing.T) {
	header := bytes.NewReader([]byte("DWC\x00\x01\x00\x00\x00"))
	if p, err := ReadProgram(io.MultiReader(header, brokenReader{})); p != nil || err == nil || !strings.Contains(err.Error(), "recompile from source") {
		t.Fatalf("invalid version read past the header: %v", err)
	}
}

func TestArtifactDefinitionOrder(t *testing.T) {
	p := compileSource(t, "PrintLn(42);")
	f := &p.routines[1]
	b := &f.blocks[0]
	if len(b.code) != 2 || b.code[1].op != ir.OpCall {
		t.Fatal("expected a direct call after a constant")
	}
	b.code[0], b.code[1] = b.code[1], b.code[0]
	rejectArtifact(t, artifact(t, p))
}

func TestArtifactAggregateLimit(t *testing.T) {
	p := compileSource(t, "PrintLn(42);")
	p.layout.Globals = make([]rt.ID, maxTableEntries)
	for i := range p.layout.Globals {
		p.layout.Globals[i] = uint32(ir.Int)
	}
	// A global table alone would fit. The earlier declarations consumed part
	// of the shared budget, so it cannot fit in this module.
	rejectArtifact(t, artifact(t, p))
	p = compileSource(t, "PrintLn(42);")
	p.layout.Types = append(p.layout.Types, rt.Type{Kind: rt.RecordKind, Fields: []rt.Field{{Name: "self", Type: rt.ID(len(p.layout.Types))}}})
	rejectArtifact(t, artifact(t, p))
}

func TestArtifactHandlerDepth(t *testing.T) {
	for _, depth := range []int{maxNesting, maxNesting + 1} {
		m := &ir.Module{}
		fn := m.AddFunction("main", ir.Void)
		entry := fn.AddBlock("entry")
		var parent *ir.Region
		for range depth {
			handler := fn.AddBlock("handler")
			handler.Region = parent
			b := ir.NewBuilder(handler)
			b.Throw(b.Emit(ir.OpException, ir.Exception))
			parent = fn.AddRegion(ir.Finally, handler, parent)
		}
		entry.Region = parent
		ir.NewBuilder(entry).Return(nil)
		p, err := Compile(m)
		if depth == maxNesting {
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(artifact(t, p)); err != nil {
				t.Fatal(err)
			}
		} else if err == nil || p != nil {
			t.Fatalf("accepted depth %d", depth)
		}
	}
}
