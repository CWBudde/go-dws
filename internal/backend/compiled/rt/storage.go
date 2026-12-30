package rt

// MaxElements bounds one allocation, counting nested inline cells as well.
const MaxElements = 1 << 20

// Cell is either a concrete storage location or a projected address. A
// projection finds the current location and reports whether it owns its
// value. The write flag lets an enclosing map materialize a missing entry
// only for a store. No Go address is exposed to generated code.
type Cell struct {
	Value   any
	project func(*Runtime, bool) (*Cell, bool)
}

// Check the address at the original instruction, even if it is never read.
// Later accesses repeat the check because a var parameter can outlive a resize.
func (r *Runtime) projection(resolve func(*Runtime, bool) (*Cell, bool)) *Cell {
	if cell, _ := resolve(r, false); cell == nil {
		return nil
	}
	return &Cell{project: resolve}
}

func (r *Runtime) address(a *Cell, write bool) (*Cell, bool) {
	if a == nil {
		// An unsuccessful projection already raised the more specific fault.
		if !r.Failed() {
			r.Fail("Invalid storage address")
		}
		return nil, false
	}
	if a.project != nil {
		return a.project(r, write)
	}
	return a, false
}

func (r *Runtime) projectionBase(base any, write bool) any {
	if addr, ok := base.(*Cell); ok {
		if cell, _ := r.address(addr, write); cell != nil {
			return cell.Value
		}
		return nil
	}
	return base
}

// Load reads an address without acquiring a language reference.
func (r *Runtime) Load(a *Cell) any {
	if cell, _ := r.address(a, false); cell != nil {
		return cell.Value
	}
	return nil
}

// Store implements OpStore. The IR emits explicit ownership operations for
// ordinary reference-valued locals. Projected slots manage their own values.
func (r *Runtime) Store(a *Cell, value any) {
	r.store(a, value, false)
}

// Assign writes through a var parameter, which can refer to an ordinary
// owning local or to a projection with its own assignment rules.
func (r *Runtime) Assign(a *Cell, value any) {
	r.store(a, value, true)
}

func (r *Runtime) store(a *Cell, value any, assign bool) {
	dst, owned := r.address(a, true)
	if dst == nil {
		return
	}
	if _, inline := inlineCells(value); inline {
		var old releaseList
		r.copyInline(dst, value, owned || a.project == nil, &old)
		old.drop(r)
	} else if owned || assign && a.project == nil {
		r.StoreRef(dst, value)
	} else {
		dst.Value = value
	}
}

func inlineCells(value any) ([]Cell, bool) {
	switch x := value.(type) {
	case *Record:
		if x != nil {
			return x.Fields, true
		}
	case *Array:
		if x != nil && x.Static {
			return x.Cells, true
		}
	}
	return nil, false
}

// A releaseList snapshots just the owners that will be dropped. A shallow
// copy of cells would still follow writes to nested records or static arrays.
// Scalars and nil references require no entry.
type releaseList []managed

func (list *releaseList) save(value any) {
	if ref, ok := value.(managed); ok {
		*list = append(*list, ref)
	}
}

// Elements of an unbound array borrow their values, even through a previously
// loaded record or static array. At final release, save the former owners
// before any destructor can change them. A fresh literal has no former owners.
func borrowElement(value any, old *releaseList) {
	cells, inline := inlineCells(value)
	if !inline {
		if old != nil {
			old.save(value)
		}
		return
	}
	switch x := value.(type) {
	case *Record:
		x.borrowed = true
	case *Array:
		x.borrowed = true
	}
	for i := range cells {
		borrowElement(cells[i].Value, old)
	}
}

func (list releaseList) drop(r *Runtime) {
	for _, ref := range list {
		ref.release(r)
	}
}

// Keep nested var addresses live by copying in place. Retain and publish
// the whole value before running any destructor, since a callback can
// detach the entire destination. Unbound array literals borrow their leaves.
func (r *Runtime) copyInline(dst *Cell, value any, owned bool, old *releaseList) {
	if dst.Value == value {
		return
	}
	if dst.Value == nil {
		v := Clone(value)
		if owned {
			r.Retain(v)
		} else {
			borrowElement(v, nil)
		}
		dst.Value = v
		return
	}
	to, ok := inlineCells(dst.Value)
	from, _ := inlineCells(value)
	if !ok || len(to) != len(from) {
		r.Fail("Incompatible inline storage")
		return
	}
	for i := range from {
		v := from[i].Value
		if _, inline := inlineCells(v); inline {
			r.copyInline(&to[i], v, owned, old)
			if r.Failed() {
				return
			}
			continue
		}
		if owned {
			r.Retain(v)
			old.save(to[i].Value)
		}
		to[i].Value = v
	}
}

// Clone snapshots records and static arrays recursively, preserving references
// to objects and dynamic arrays. Retains are separate IR operations.
func Clone(value any) any {
	switch x := value.(type) {
	case *Record:
		if x != nil {
			return &Record{typ: x.typ, Fields: cloneCells(x.Fields)}
		}
	case *Array:
		if x != nil && x.Static {
			return &Array{Cells: cloneCells(x.Cells), Low: x.Low, Elem: x.Elem, Static: true}
		}
	}
	return value
}

func cloneCells(src []Cell) []Cell {
	dst := make([]Cell, len(src))
	for i := range src {
		dst[i].Value = Clone(src[i].Value)
	}
	return dst
}

func (r *Runtime) retainCells(cells []Cell) {
	for i := range cells {
		r.Retain(cells[i].Value)
	}
}
