package structure_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

func TestBuild_RejectsInvalid(t *testing.T) {
	m := new(ir.Module)
	m.AddFunction("no body", ir.Int)
	if got, err := structure.Build(m); got != nil || err == nil {
		t.Fatalf("unverified function accepted: %v, %v", got, err)
	}
}

func TestBuild_Diamond(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("Choose", ir.Int)
	cond := f.AddParam("cond", ir.Bool)
	entry := f.AddBlock("")
	done, left, right := f.AddBlock(""), f.AddBlock(""), f.AddBlock("")
	ir.NewBuilder(entry).Branch(cond, left, right)
	a, b := ir.NewBuilder(left), ir.NewBuilder(right)
	one, two := a.Const(ir.Int, int64(1)), b.Const(ir.Int, int64(2))
	a.Jump(done)
	b.Jump(done)
	end := ir.NewBuilder(done)
	result := end.Phi(ir.Int, ir.Input{From: right, Value: two}, ir.Input{From: left, Value: one}).Result
	end.Return(result)
	before := ir.Dump(m)
	got, err := structure.Build(m)
	if err != nil {
		t.Fatal(err)
	}
	if before != ir.Dump(m) {
		t.Fatal("input changed")
	}
	seq := got.Functions[0].Body
	if len(seq) != 2 {
		t.Fatalf("expected a conditional and return, got %d statements", len(seq))
	}
	branch := seq[0].(*structure.If)
	if branch.Cond != cond || seq[1].(*structure.Return).Value != result {
		t.Fatal("wrong condition or returned value")
	}
	for i, arm := range []structure.Seq{branch.Then, branch.Else} {
		value := []*ir.Value{one, two}[i]
		if len(arm) != 2 || arm[0].(*structure.Exec).Instr.Result != value || *arm[1].(*structure.Copy) != (structure.Copy{Dst: result, Src: value}) {
			t.Errorf("wrong arm %d: %v", i, arm)
		}
	}
}

func TestBuild_MultiEntryCycle(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("cycle", ir.Void)
	cond := f.AddParam("", ir.Bool)
	entry, left, right := f.AddBlock(""), f.AddBlock(""), f.AddBlock("")
	ir.NewBuilder(entry).Branch(cond, left, right)
	ir.NewBuilder(left).Jump(right)
	ir.NewBuilder(right).Jump(left)
	got, err := structure.Build(m)
	if err != nil {
		t.Fatal(err)
	}
	seq := got.Functions[0].Body
	d, ok := seq[0].(*structure.Dispatch)
	if !ok || len(seq) != 1 || len(d.Cases) != 3 {
		t.Fatalf("expected one dispatcher:\n%s", structure.Dump(got))
	}
	branch := d.Cases[0][0].(*structure.If)
	if branch.Then[0].(*structure.Next).Case != 1 || branch.Else[0].(*structure.Next).Case != 2 ||
		d.Cases[1][0].(*structure.Next).Case != 2 || d.Cases[2][0].(*structure.Next).Case != 1 {
		t.Fatalf("wrong transitions:\n%s", structure.Dump(got))
	}
}

func TestBuild_ContiguousTry(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("guard", ir.Void)
	resource := f.AddParam("resource", ir.String)
	first, second, normal, handler := f.AddBlock(""), f.AddBlock(""), f.AddBlock(""), f.AddBlock("")
	first.Region = f.AddRegion(ir.Finally, handler, nil)
	second.Region = first.Region
	a := ir.NewBuilder(first)
	a.Effect(ir.OpRetain, resource)
	a.Jump(second)
	b := ir.NewBuilder(second)
	b.Effect(ir.OpRelease, resource)
	b.Jump(normal)
	ir.NewBuilder(normal).Return(nil)
	h := ir.NewBuilder(handler)
	saved := h.Emit(ir.OpException, ir.Exception)
	h.Throw(saved)
	got := buildFixture(t, m)
	dump := structure.Dump(got)
	if strings.Count(dump, "try {") != 1 || strings.Count(dump, "unwind finally") != 1 ||
		!strings.Contains(dump, "throw %1") || strings.Contains(dump, "= exception") {
		t.Fatalf("expected one protected sequence and an explicit rethrow:\n%s", dump)
	}
}

func TestBuild_LargeLinearFunction(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("chain", ir.Void)
	prev := f.AddBlock("")
	const length = 20000
	for i := range length {
		next := f.AddBlock("")
		b := ir.NewBuilder(prev)
		b.Const(ir.Int, int64(i))
		b.Jump(next)
		prev = next
	}
	ir.NewBuilder(prev).Return(nil)
	got := buildFixture(t, m)
	body := got.Functions[0].Body
	if len(body) != length+1 {
		t.Fatalf("expected flat sequence, got %d statements", len(body))
	}
	for i, stmt := range body[:length] {
		if stmt.(*structure.Exec).Instr.Literal != int64(i) {
			t.Fatalf("wrong instruction %d", i)
		}
	}
}

func TestBuild_InstructionMetadata(t *testing.T) {
	m := new(ir.Module)
	addr := m.AddType(ir.TypeDef{Kind: ir.AddressType, Elem: ir.Int})
	obj := m.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "C", Fields: []ir.Field{{Name: "field", Type: ir.Int}}})
	f := m.AddFunction("test", ir.Void)
	call := m.AddFunction("get", ir.Int)
	call.Builtin = true
	call.AddParam("self", obj)
	block := f.AddBlock("")
	b := ir.NewBuilder(block)
	instance := b.Emit(ir.OpNew, obj)
	result := b.Dispatch(ir.OpVirtualCall, call, 2, instance)
	b.Effect(ir.OpStore, b.Field(instance, 0, addr), result)
	b.Const(ir.Variant, nil)
	b.Return(nil)
	block.Instrs[1].Pos.Line = 73
	got := buildFixture(t, m)
	for i, in := range block.Instrs {
		if got.Functions[0].Body[i].(*structure.Exec).Instr != in {
			t.Fatalf("lost metadata at %d", i)
		}
	}
	dump := structure.Dump(got)
	for _, part := range []string{"virtualcall f1[2](%0)", "field[0] %0", "const nil"} {
		if !strings.Contains(dump, part) {
			t.Errorf("missing %q in:\n%s", part, dump)
		}
	}
}

// A list of guards or membership labels is linear source. Do not turn it
// into an else chain whose indentation alone is quadratic in the input.
func TestBuild_FlatGuards(t *testing.T) {
	const count = 1200
	for _, shape := range []string{"exit", "shared hit", "case"} {
		t.Run(shape, func(t *testing.T) {
			m := new(ir.Module)
			f := m.AddFunction("guard", ir.Void)
			cond := f.AddParam("test", ir.Bool)
			entry := f.AddBlock("")
			done := f.AddBlock("")
			ir.NewBuilder(done).Return(nil)
			for i := range count {
				hit := done
				if shape != "shared hit" {
					hit = f.AddBlock("")
					if shape == "exit" {
						ir.NewBuilder(hit).Return(nil)
					} else {
						ir.NewBuilder(hit).Jump(done)
					}
				}
				next := f.AddBlock("")
				if i%2 == 0 {
					ir.NewBuilder(entry).Branch(cond, hit, next)
				} else {
					ir.NewBuilder(entry).Branch(cond, next, hit)
				}
				entry = next
			}
			ir.NewBuilder(entry).Jump(done)
			got := buildFixture(t, m)
			// Depth first, so even a regression never attempts a huge dump.
			checkDepth(t, got.Functions[0].Body, 0)
			if dump := structure.Dump(got); strings.Count(dump, "if %") != count || len(dump) > count*100 {
				t.Errorf("unexpected guard dump: %d bytes", len(dump))
			}
		})
	}
}

func checkDepth(t *testing.T, seq structure.Seq, depth int) {
	if depth > 8 {
		t.Fatal("unbounded nesting in flat guard sequence")
	}
	for _, stmt := range seq {
		switch v := stmt.(type) {
		case *structure.If:
			checkDepth(t, v.Then, depth+1)
			checkDepth(t, v.Else, depth+1)
		case *structure.Scope:
			checkDepth(t, v.Body, depth+1)
		}
	}
}

func TestDump_NaNPayload(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("bits", ir.Float)
	b := ir.NewBuilder(f.AddBlock(""))
	b.Return(b.Const(ir.Float, math.Float64frombits(0x7ff8000000000007)))
	if dump := structure.Dump(buildFixture(t, m)); !strings.Contains(dump, "NaN(0x7ff8000000000007)") {
		t.Errorf("NaN payload lost:\n%s", dump)
	}
}
