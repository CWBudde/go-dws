package rt

import (
	"fmt"
	"slices"
)

// Array holds inline static storage or one shared dynamic array. Only dynamic
// arrays count bindings. All aliases observe the same length and contents.
type Array struct {
	onWrite  func(*Runtime)
	Cells    []Cell
	Low      int64
	refs     int
	Elem     ID
	Static   bool
	borrowed bool
}

// Only arrays loaded from absent map slots have deferred storage.
func (a *Array) prepareWrite(r *Runtime) bool {
	if commit := a.onWrite; commit != nil {
		commit(r)
		if r.Failed() {
			return false
		}
		a.onWrite = nil
	}
	return true
}

// NewArray initializes n distinct elements using the declared element type.
// The length of a static array must agree with the verified layout.
func (r *Runtime) NewArray(t ID, n int64) *Array {
	if !r.kind(t, ArrayKind) {
		r.Fail("Invalid array type")
		return nil
	}
	d := &r.Types[t]
	if d.Len >= 0 && n != d.Len {
		r.Fail("Invalid static array length")
		return nil
	}
	a := &Array{Low: d.Low, Elem: d.Elem, Static: d.Len >= 0}
	if !r.setLength(a, n) {
		return nil
	}
	return a
}

// Resize changes a dynamic array in place, releasing removed elements and
// initializing new ones. Existing element addresses follow their index.
func (r *Runtime) Resize(a *Array, n int64) {
	if a == nil || a.Static || !r.valid(a.Elem) {
		r.Fail("Expected a dynamic array")
		return
	}
	r.setLength(a, n)
}

func (r *Runtime) setLength(a *Array, n int64) bool {
	if n < 0 {
		r.Fail(fmt.Sprintf("Array.SetLength expects non-negative length, got %d", n))
		return false
	}
	if n > MaxElements/r.Width(a.Elem) {
		r.Fail("Array length too large")
		return false
	}
	old := len(a.Cells)
	if int(n) != old && !a.prepareWrite(r) {
		return false
	}
	switch {
	case int(n) < old:
		// Publish the shorter length before calling destructors. Restrict
		// capacity so a reentrant append cannot overwrite pending releases.
		removed := a.Cells[n:]
		a.Cells = a.Cells[:n:n]
		if n == 0 {
			a.Cells = nil
		}
		if a.refs > 0 {
			r.dropElements(removed)
		}
		clear(removed)
	case int(n) > old:
		a.Cells = slices.Grow(a.Cells, int(n)-old)[:n]
		for i := old; i < len(a.Cells); i++ {
			a.Cells[i].Value = r.Initial(a.Elem)
			if a.refs > 0 {
				r.Retain(a.Cells[i].Value)
			} else if !a.Static {
				borrowElement(a.Cells[i].Value, nil)
			}
		}
	}
	return true
}

// Index projects a checked element address. A nil array has length zero.
// An address of an array follows reassignment of the containing variable.
func (r *Runtime) Index(base any, index int64) *Cell {
	if cell, _ := r.indexSlot(base, index, false, r.At); cell == nil {
		return nil
	}
	// Bounds failure on an already checked var address is a storage fault.
	// DWScript reports the index alone when a later resize invalidated it.
	return &Cell{project: func(r *Runtime, write bool) (*Cell, bool) {
		return r.indexSlot(base, index, write, Position{})
	}}
}

func (r *Runtime) indexSlot(base any, index int64, write bool, pos Position) (*Cell, bool) {
	v := r.projectionBase(base, write)
	if r.Failed() {
		return nil, false
	}
	a, ok := v.(*Array)
	if !ok && v != nil {
		r.Fail("Expected an array")
		return nil, false
	}
	var low int64
	var n int
	if a != nil {
		low, n = a.Low, len(a.Cells)
	}
	offset := r.arrayOffset(index, low, n, pos)
	if offset < 0 {
		return nil, false
	}
	return &a.Cells[offset], a.refs > 0 || a.Static && !a.borrowed
}

func (r *Runtime) arrayOffset(index, low int64, n int, pos Position) int {
	// The nonnegative difference may exceed MaxInt64.
	offset := uint64(index) - uint64(low)
	if index >= low && offset < uint64(n) {
		return int(offset)
	}
	which := "Upper"
	if index < low {
		which = "Lower"
	}
	r.Raise(&Exception{Class: "EScriptError", Message: fmt.Sprintf("%s bound exceeded! Index %d", which, index), Position: pos})
	return -1
}

func (a *Array) retain(r *Runtime) {
	if a == nil {
		return
	}
	if !a.Static {
		a.refs++
		if a.refs > 1 {
			return
		}
	}
	a.borrowed = false
	r.retainCells(a.Cells)
}

func (a *Array) release(r *Runtime) {
	if a == nil {
		return
	}
	if a.Static {
		r.Drop(a.Cells)
		return
	}
	if a.refs == 0 {
		return
	}
	a.refs--
	if a.refs > 0 {
		return
	}
	r.dropElements(a.Cells)
}

// A destructor can inspect, resize or repopulate its own array,
// including fields of inline elements whose owners are still pending.
func (r *Runtime) dropElements(cells []Cell) {
	var old releaseList
	for i := range cells {
		borrowElement(cells[i].Value, &old)
	}
	old.drop(r)
}
