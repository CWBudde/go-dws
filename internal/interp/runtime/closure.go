package runtime

import (
	"slices"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// A cell adds lifetime to a single local without replacing its value or
// changing normal lexical lookup. The enclosing scope owns the first
// reference. Sibling closures share the remaining references.
type captureCell struct {
	value func() Value
	name  string
	refs  int
}

func (c *captureCell) Type() string   { return "CAPTURE_CELL" }
func (c *captureCell) String() string { return c.name }

func (c *captureCell) retain() { c.refs++ }

func (c *captureCell) release(mgr RefCountManager) {
	c.refs--
	if c.refs == 0 {
		// The script may have changed the binding since it was captured.
		mgr.DecrementRef(c.value())
	}
}

// Copies of the same closure share one set of edges to the captured
// cells and receivers. These are storage nodes for ownership traversal.
type captureSet struct {
	owners aggregateOwners
	deps   []Value
}

func (*captureSet) Type() string   { return "CLOSURE_CAPTURES" }
func (*captureSet) String() string { return "<closure captures>" }

// Capture registers a free variable before this function pointer is
// published. It reports whether the lexical lookup succeeded, including
// names that have no per-call storage to retain.
func (f *FunctionPointerValue) Capture(env *Environment, name string) bool {
	dep, found := env.capture(name)
	if dep != nil && HasManagedStorage(dep) {
		if f.captures == nil {
			f.captures = &captureSet{}
		}
		if !slices.Contains(f.captures.deps, dep) {
			f.captures.deps = append(f.captures.deps, dep)
		}
	}
	return found
}

// Resolve without evaluating a getter or taking a snapshot. Program and
// class variables already live through program finalization.
func (e *Environment) capture(name string) (Value, bool) {
	key := ident.Normalize(name)
	for ; e != nil; e = e.outer {
		value, ok := e.store.Get(key)
		if !ok {
			if _, ok := e.classVars[key]; ok || e.imports[key] != nil {
				return nil, true
			}
			continue
		}
		if e.programScope {
			return nil, true
		}
		// A var parameter borrows its destination even when the argument
		// binding was registered in the enclosing frame.
		if ref, ok := value.(interface{ CaptureOwner() Value }); ok {
			return ref.CaptureOwner(), true
		}
		if cell := e.cells[key]; cell != nil {
			return cell, true
		}
		if ident.Contains(e.owned, key) {
			if e.cells == nil {
				e.cells = make(map[string]*captureCell)
			}
			cell := &captureCell{name: key, refs: 1, value: func() Value {
				current, _ := e.store.Get(key)
				return current
			}}
			e.cells[key] = cell
			return cell, true
		}
		// Self borrows the receiver inside a method. Escaping closures
		// take independent references to it.
		return value, true
	}
	return nil, false
}

// TemporaryReference gives a writable argument such as @Nested one slot
// for this evaluation. A closure may extend its lifetime beyond the call.
// Accessors also need their receiver for subsequent write-back.
func (ctx *ExecutionContext) TemporaryReference(name string, current, receiver Value, writeBack SetterCallback) *ReferenceValue {
	if current == nil {
		current = &NilValue{}
	}
	ctx.RetainTemporary(current)
	cell := &captureCell{name: name, refs: 1, value: func() Value { return current }}
	ctx.AdoptTemporary(cell)
	var owner Value = cell
	if HasManagedStorage(receiver) {
		owner = &captureSet{deps: []Value{receiver, cell}}
	}
	return NewStorageReference(name, func() (Value, error) {
		return current, nil
	}, func(value Value) error {
		if writeBack != nil {
			if err := writeBack(value); err != nil {
				return err
			}
		}
		old := current
		current = StorageView(old, value)
		if mgr := ctx.RefCountManager(); mgr != nil {
			mgr.IncrementRef(current)
			mgr.DecrementRef(old)
		}
		return nil
	}).WithOwner(owner)
}

// FromVariable identifies the lexical owner of a writable alias. The
// named variable is promoted to a cell only if a closure captures it.
func (r *ReferenceValue) FromVariable(env *Environment) *ReferenceValue {
	r.variable = env
	return r
}

// IsVariableAlias reports whether the reference was bound to this variable
// in this activation, without dereferencing or promoting it.
func (r *ReferenceValue) IsVariableAlias(env *Environment, name string) bool {
	return env != nil && r.variable == env && ident.Equal(r.VarName, name)
}

// WithOwner keeps a receiver or an aggregate alive when this alias escapes.
func (r *ReferenceValue) WithOwner(owner Value) *ReferenceValue {
	r.owner = owner
	return r
}

// CaptureOwner finds the live storage behind a var argument without
// calling its getter, even when the argument is forwarded.
func (r *ReferenceValue) CaptureOwner() Value {
	if r.variable != nil {
		value, _ := r.variable.capture(r.VarName)
		return value
	}
	if ref, ok := r.owner.(interface{ CaptureOwner() Value }); ok {
		return ref.CaptureOwner()
	}
	return r.owner
}
