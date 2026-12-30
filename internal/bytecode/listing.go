package bytecode

import (
	"bufio"
	"errors"
	"fmt"
	"io"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/ir"
)

type listingWriter struct {
	err error
	out *bufio.Writer
}

func (w *listingWriter) printf(format string, args ...any) {
	if w.err == nil {
		_, w.err = fmt.Fprintf(w.out, format, args...)
	}
}

// Disassemble writes a stable listing of the verified program. Source strings
// are quoted so even multiline literals occupy one instruction line.
func (p *Program) Disassemble(out io.Writer) error {
	if p == nil || len(p.routines) < 2 {
		return errors.New("bytecode: no program to disassemble")
	}
	w := &listingWriter{out: bufio.NewWriter(out)}
	w.printf("Disassembled Bytecode (DWC 2.0)\n")
	for i := int(ir.FirstUser); i < len(p.layout.Types); i++ {
		t := &p.layout.Types[i]
		w.printf("type t%d %q kind=%d elem=t%d key=t%d parent=t%d low=%d length=%d destructor=f%d\n", i, t.Name, storageKind[t.Kind], t.Elem, t.Key, t.Parent, t.Low, t.Len, t.Destructor)
		for _, field := range t.Fields {
			w.printf("  field %q t%d\n", field.Name, field.Type)
		}
		for _, m := range t.Members {
			w.printf("  member %q %d\n", m.Name, m.Ordinal)
		}
		for _, m := range t.Methods {
			w.printf("  method f%d[%d] -> f%d\n", m.Signature, m.Slot, m.Target)
		}
		for _, impl := range t.Interfaces {
			w.printf("  implements t%d indirect=%t\n", impl.Type, impl.Indirect)
		}
		if t.Kind == rt.FunctionKind {
			w.printf("  signature %v -> t%d\n", t.Params, t.Return)
		}
	}
	for i, t := range p.layout.Globals {
		w.printf("global g%d t%d\n", i, t)
	}
	for i := 1; i < len(p.routines); i++ {
		p.listRoutine(w, uint32(i))
	}
	if w.err != nil {
		return w.err
	}
	return w.out.Flush()
}

func (p *Program) routineName(id uint32) string {
	if name := p.layout.Functions[id].Name; name != "" {
		return name
	}
	return p.routines[id].name
}

func (p *Program) listRoutine(w *listingWriter, id uint32) {
	f := &p.routines[id]
	sig := &p.layout.Functions[id]
	kind := "func"
	if sig.Builtin {
		kind = "builtin"
	} else if sig.Abstract {
		kind = "abstract"
	}
	w.printf("%s f%d %q %v -> t%d slots=%v\n", kind, id, p.routineName(id), sig.Params, sig.Return, f.slots[1:])
	for i, r := range f.regions[1:] {
		w.printf("  region %d kind=%d parent=%d handler=b%d\n", i+1, r.kind, r.parent, r.handler)
	}
	for i := range f.blocks {
		b := &f.blocks[i]
		w.printf("  b%d region=%d\n", i, b.region)
		for j := range b.code {
			p.listInstruction(w, &b.code[j])
		}
		listTerm(w, b)
	}
}

func (p *Program) listInstruction(w *listingWriter, in *operation) {
	w.printf("    %d:%d  ", in.line, in.column)
	if in.dst != 0 {
		w.printf("r%d = ", in.dst)
	}
	w.printf("%s", in.op)
	if in.callee != 0 {
		w.printf(" f%d %q", in.callee, p.routineName(in.callee))
	}
	switch in.op {
	case ir.OpField, ir.OpVirtualCall, ir.OpInterfaceCall:
		w.printf("[%d]", in.index)
	case ir.OpGlobal:
		w.printf(" g%d", in.index)
	case ir.OpConst:
		if s, ok := in.constant.(*runtime.StringValue); ok {
			w.printf(" %q", s.Value)
		} else {
			w.printf(" %s", in.constant)
		}
	}
	for _, a := range in.args {
		w.printf(" r%d", a)
	}
	w.printf("\n")
}

func listTerm(w *listingWriter, b *block) {
	names := [...]string{ir.Jump: "jump", ir.Branch: "branch", ir.Return: "return", ir.Throw: "throw"}
	w.printf("    %s", names[b.kind])
	if b.result != 0 {
		w.printf(" r%d", b.result)
	}
	if b.raiseLine != 0 {
		w.printf(" at %d:%d", b.raiseLine, b.raiseColumn)
	}
	for _, e := range b.edges {
		w.printf(" -> b%d", e.target)
		for _, mv := range e.moves {
			w.printf(" r%d<-r%d", mv.dst, mv.src)
		}
	}
	w.printf("\n")
}
