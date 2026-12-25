package lower

import (
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
)

type lifetime struct {
	slots map[*ir.Value]bool
}

func (p *program) managed(t ir.Type) bool {
	d := p.definition(t)
	return t == ir.Variant || d.Kind == ir.ClassType || d.Kind == ir.InterfaceType || d.Kind == ir.MapType || d.Kind == ir.FunctionType || d.Kind == ir.ArrayType && d.Len < 0
}

// Inline storage copies its fields on every store. The destination owns
// each copied reference independently of the source.
func (p *program) ownedInline(t ir.Type) bool {
	d := p.definition(t)
	switch d.Kind {
	case ir.ArrayType:
		return d.Len >= 0 && (p.managed(d.Elem) || p.ownedInline(d.Elem))
	case ir.RecordType:
		for _, f := range d.Fields {
			if p.managed(f.Type) || p.ownedInline(f.Type) {
				return true
			}
		}
	}
	return false
}

// Plain storage owns one reference. A field, element or map entry owns its
// reference through the aggregate setter. A var parameter may be either.
func (b *body) write(addr, v *ir.Value) {
	if !b.managed(v.Type) {
		b.emit.Effect(ir.OpStore, addr, v)
		return
	}
	if slices.Contains(b.fn.Params, addr) {
		b.emit.Call(b.intrinsic("object.assign", ir.Void, []*ir.Value{addr, v}), addr, v)
		return
	}
	if !b.slots[addr] {
		b.emit.Effect(ir.OpStore, addr, v)
		return
	}
	old := b.emit.Emit(ir.OpLoad, v.Type, addr)
	// A destructor can clear the original variable. Keep the replacement
	// alive across that call and publish it only after the release succeeds.
	done := b.temporaries()
	b.acquire(v)
	b.returned(v)
	b.emit.Effect(ir.OpRelease, old)
	b.acquire(v)
	b.emit.Effect(ir.OpStore, addr, v)
	done()
}

// A managed call result is owned until the end of the enclosing expression.
// Protect it immediately, before any subsequent argument or conversion can
// throw. A destination retains its own reference, even through a cast.
func (b *body) returned(v *ir.Value) *ir.Value {
	if b.managed(v.Type) || b.ownedInline(v.Type) {
		b.protectReference(nil, v)
	}
	return v
}

func (b *body) acquire(v *ir.Value) {
	b.emit.Effect(ir.OpRetain, v)
}

// A later argument can reassign the variable we just read, including the
// receiver. Hold that value until the call completes. Addresses deliberately
// remain borrowed, so var parameters still see changes made by the caller.
func (b *body) keepAlive(v *ir.Value) {
	if b.managed(v.Type) {
		b.acquire(v)
		b.returned(v)
	}
}

func (b *body) savedArgument(v *ir.Value) *ir.Value {
	b.keepAlive(v)
	return b.snapshotInline(v)
}

// A load can still refer to the caller's inline storage. Copy it before
// evaluating later arguments, even if it has no managed fields. Only the
// managed fields need cleanup, which temporary arranges on both exits.
func (b *body) snapshotInline(v *ir.Value) *ir.Value {
	d := b.definition(v.Type)
	if d.Kind == ir.RecordType || d.Kind == ir.ArrayType && d.Len >= 0 {
		return b.emit.Emit(ir.OpLoad, v.Type, b.temporary(v))
	}
	return v
}

// A full expression may create several nested temporary owners. Pop them
// in reverse order before the next statement or control-flow edge.
func (b *body) temporaries() func() {
	stop, outer := b.cleanup, b.region
	return func() {
		if b.err == nil && b.block.Term == nil {
			b.leave(stop)
		}
		b.cleanup, b.region = stop, outer
	}
}

func (b *body) releaseReference(c *cleanup) {
	if c.temporary != nil {
		b.emit.Effect(ir.OpRelease, c.temporary)
		return
	}
	b.releaseSlot(c.slot)
}

func (b *body) releaseSlot(addr *ir.Value) {
	t := b.definition(addr.Type).Elem
	b.emit.Effect(ir.OpRelease, b.emit.Emit(ir.OpLoad, t, addr))
}

// A declaration starts owning its reference only after initialization.
// Put the load in the cleanup, so reassignment and aliases through var
// parameters are visible on normal exits, transfers and exceptions alike.
func (b *body) protectSlot(addr *ir.Value) {
	b.protectReference(addr, nil)
}

func (b *body) protectReference(addr, v *ir.Value) {
	outer := b.region
	c := &cleanup{slot: addr, temporary: v, parent: b.cleanup, outer: outer, loop: b.loop, caught: b.caught, vars: b.vars, aliases: b.aliases}
	handler := b.fn.AddBlock("release.unwind")
	work := b.fn.AddBlock("release.scope")
	b.emit.Jump(work)
	b.enter(handler)
	pending := b.emit.Emit(ir.OpException, ir.Exception)
	b.releaseReference(c)
	b.emit.Throw(pending)
	b.region = b.fn.AddRegion(ir.Finally, handler, outer)
	b.cleanup = c
	b.enter(work)
}
