package wasm

import (
	"fmt"

	bin "github.com/cwbudde/go-dws/internal/backend/wasm/wasmbin"
	"github.com/cwbudde/go-dws/internal/structure"
)

// The immediate of a Wasm branch counts outward from the innermost
// enclosing block, including anonymous if and try constructs. A structured
// loop has two targets, the outer exit block and the inner back edge.
type target struct {
	label structure.Label
	kind  byte
}

func (b *body) open(kind byte, label structure.Label) {
	b.labels = append(b.labels, target{label: label, kind: kind})
	b.code.Op(kind, bin.Empty)
}

func (b *body) end() {
	b.code.Op(bin.End)
	b.labels = b.labels[:len(b.labels)-1]
}

func (b *body) branch(kind byte, label structure.Label) error {
	for i := len(b.labels) - 1; i >= 0; i-- {
		if b.labels[i] == (target{label: label, kind: kind}) {
			b.indexed(bin.Br, uint32(len(b.labels)-1-i))
			return nil
		}
	}
	return fmt.Errorf("unbound transfer to label %d", label)
}

func (b *body) seq(stmts structure.Seq) error {
	for _, s := range stmts {
		if err := b.statement(s); err != nil {
			return err
		}
	}
	return nil
}

func (b *body) statement(stmt structure.Stmt) error {
	switch s := stmt.(type) {
	case *structure.Exec:
		return b.instruction(s.Instr)
	case *structure.Copy:
		b.get(s.Src)
		b.set(s.Dst)
	case *structure.If:
		b.get(s.Cond)
		b.open(bin.If, 0)
		if err := b.seq(s.Then); err != nil {
			return err
		}
		if len(s.Else) > 0 {
			b.code.Op(bin.Else)
			if err := b.seq(s.Else); err != nil {
				return err
			}
		}
		b.end()
	case *structure.Scope:
		b.open(bin.Block, s.Label)
		if err := b.seq(s.Body); err != nil {
			return err
		}
		b.end()
	case *structure.Loop:
		b.open(bin.Block, s.Label)
		b.open(bin.Loop, s.Label)
		if err := b.seq(s.Body); err != nil {
			return err
		}
		b.code.Op(bin.Br, 0)
		b.end()
		b.end()
	case *structure.Try:
		return b.protect(s)
	case *structure.Dispatch:
		return b.dispatch(s)
	default:
		return b.transfer(stmt)
	}
	return nil
}

func (b *body) transfer(stmt structure.Stmt) error {
	switch s := stmt.(type) {
	case *structure.Break:
		return b.branch(bin.Block, s.Label)
	case *structure.Continue:
		return b.branch(bin.Loop, s.Label)
	case *structure.Next:
		b.code.Op(bin.I32Const)
		b.code.S(int64(s.Case))
		b.indexed(bin.LocalSet, b.pc)
		return b.branch(bin.Loop, -1)
	case *structure.Throw:
		b.get(s.Value)
		b.code.Op(bin.Throw, 0)
	case *structure.Return:
		if s.Value != nil {
			b.get(s.Value)
			if b.host.Inline(s.Value.Type) {
				b.hostCall([]bin.Type{bin.Extern}, bin.Extern, "$clone(v0)")
			}
		}
		b.leave()
		b.code.Op(bin.Return)
	default:
		return fmt.Errorf("unknown statement %T", stmt)
	}
	return nil
}

func (b *body) protect(s *structure.Try) error {
	b.open(bin.Try, 0)
	if err := b.seq(s.Body); err != nil {
		return err
	}
	b.code.Op(bin.Catch, 0)
	b.set(s.Exception)
	if err := b.seq(s.Handler); err != nil {
		return err
	}
	b.end()
	return nil
}

// For irreducible graphs the structure pass emits a single function-wide
// dispatcher. Use sibling ifs to bound nesting regardless of case count.
func (b *body) dispatch(s *structure.Dispatch) error {
	b.pc = uint32(len(b.fn.Params) + len(b.variables))
	b.variables = append(b.variables, bin.I32) // default zero selects the entry
	b.open(bin.Loop, -1)
	for i, c := range s.Cases {
		b.indexed(bin.LocalGet, b.pc)
		b.code.Op(bin.I32Const)
		b.code.S(int64(i))
		b.code.Op(0x46) // i32.eq
		b.open(bin.If, 0)
		if err := b.seq(c); err != nil {
			return err
		}
		b.code.Op(bin.Unreachable)
		b.end()
	}
	b.code.Op(bin.Unreachable)
	b.end()
	return nil
}
