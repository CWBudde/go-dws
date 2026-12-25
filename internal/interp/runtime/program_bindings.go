package runtime

import "fmt"

type staticField struct {
	fields map[string]Value
	name   string
}

// Routine-local type declarations also create program-lifetime storage.
type staticBindings struct {
	slots []staticField
}

func (ctx *ExecutionContext) staticBindings() *staticBindings {
	if ctx.staticFields == nil {
		ctx.staticFields = &staticBindings{}
	}
	return ctx.staticFields
}

// OwnStaticField tracks one declared class or record variable for this run.
// Unit declarations can precede BeginProgramBindings.
func (ctx *ExecutionContext) OwnStaticField(fields map[string]Value, name string) {
	if ctx.refCountManager == nil {
		return
	}
	value := fields[name]
	if _, nilSlot := value.(*NilValue); !nilSlot && !HasManagedStorage(value) {
		return
	}
	ctx.refCountManager.IncrementRef(value)
	bindings := ctx.staticBindings()
	bindings.slots = append(bindings.slots, staticField{fields, name})
}

type detachedSlot struct{ old, empty Value }

type programBindings struct {
	env      *Environment
	detached map[string]detachedSlot
	names    []string
	finished bool
}

// BeginProgramBindings records only variables declared by this program.
// Host bindings and call frames (including cloned contexts) are not owned.
func (ctx *ExecutionContext) BeginProgramBindings() {
	ctx.program = &programBindings{env: ctx.env}
}

// DefineVariable defines a script variable and remembers program slots in
// declaration order. A slot initially containing nil can later own an object.
func (ctx *ExecutionContext) DefineVariable(name string, value Value) {
	ctx.env.Define(name, value)
	if b := ctx.program; b != nil && ctx.env == b.env {
		b.names = append(b.names, name)
	}
}

// RetainHostObject keeps an object alive until the host invokes the returned
// function. A late release can run user code that populates script slots.
func (ctx *ExecutionContext) RetainHostObject(obj *ObjectInstance) func() error {
	ctx.refCountManager.IncrementRef(obj)
	ctx.hostRefs++
	return func() error {
		ctx.hostRefs--
		if b := ctx.program; b != nil && b.finished {
			return ctx.finalizeProgram(b, obj)
		}
		ctx.refCountManager.ReleaseObject(obj)
		return nil
	}
}

// teardownReplacement returns a writable slot for the next destructor.
// Empty aggregates stay bound until all callbacks finish. Only containers
// that still own an object require another release pass.
func teardownReplacement(value Value) Value {
	if !HasManagedStorage(value) || !containsObject(value) {
		return nil
	}
	return clearedStorage(value)
}

// Follow dynamic aliases at most once, including self-referential arrays.
func containsObject(value Value) bool {
	var todo []Value
	seen := make(map[Value]bool)
	found := false
	visit := func(v Value) {
		if found {
			return
		}
		node, _ := storageNode(v)
		if _, ok := node.(*ObjectInstance); ok {
			found = true
		} else if node != nil && !seen[node] {
			seen[node] = true
			todo = append(todo, node)
		}
	}
	visit(value)
	for i := 0; !found && i < len(todo); i++ {
		eachChild(todo[i], visit)
	}
	return found
}

// Only inline storage needs to be traversed to keep its declared shape.
// A dynamic collection receives fresh backing storage so clearing one
// binding cannot mutate an alias held elsewhere.
func clearedStorage(value Value) Value {
	switch v := value.(type) {
	case *InterfaceInstance:
		return &InterfaceInstance{Interface: v.Interface}
	case *ObjectInstance:
		return &NilValue{ClassType: v.ClassName()}
	case *ArrayValue:
		array := &ArrayValue{ArrayType: v.ArrayType}
		if v.ArrayType != nil && v.ArrayType.IsStatic() {
			array.Elements = make([]Value, len(v.Elements))
			for i, element := range v.Elements {
				array.Elements[i] = clearedStorage(element)
			}
		}
		return array
	case *AssociativeArrayValue:
		return NewAssociativeArrayValue(v.AssocType)
	case *RecordValue:
		fields := make(map[string]Value, len(v.Fields))
		for k, item := range v.Fields {
			fields[k] = clearedStorage(item)
		}
		return &RecordValue{RecordType: v.RecordType, Metadata: v.Metadata, Fields: fields}
	}
	if HasManagedStorage(value) {
		return &NilValue{}
	}
	return value
}

// ReleaseProgramBindings drops program bindings after the last finalizer.
func (ctx *ExecutionContext) ReleaseProgramBindings() error {
	b := ctx.program
	if b == nil {
		if ctx.staticFields == nil {
			return nil
		}
		b = &programBindings{}
	}
	return ctx.finalizeProgram(b, nil)
}

func (ctx *ExecutionContext) finalizeProgram(b *programBindings, host *ObjectInstance) error {
	// Nested host releases participate in this pass. They must not restart
	// the depth counter or expose detached values during a destructor.
	ctx.program = nil
	pending := ctx.Exception()
	ctx.SetException(nil)
	defer ctx.SetException(pending)
	if host != nil {
		ctx.refCountManager.ReleaseObject(host)
	}

	err := ctx.releaseGenerations(b)
	if ctx.hostRefs > 0 {
		// Keep the empty slots and their declared views for late destructors.
		b.finished = true
		ctx.program = b
	} else {
		if err == nil {
			ctx.releaseEmptyStorage(b)
		}
		b.restore()
		if ctx.staticFields != nil {
			ctx.staticFields.slots = nil
		}
	}
	return err
}

// releaseEmptyStorage balances the remaining containers after the last
// program or host release. They no longer contain objects or run user code.
func (ctx *ExecutionContext) releaseEmptyStorage(b *programBindings) {
	if ctx.refCountManager == nil {
		return
	}
	for _, name := range b.names {
		value, _ := b.env.GetLocal(name)
		ctx.refCountManager.DecrementRef(value)
	}
	if ctx.staticFields != nil {
		for _, slot := range ctx.staticFields.slots {
			ctx.refCountManager.DecrementRef(slot.fields[slot.name])
		}
	}
}

func (ctx *ExecutionContext) releaseGenerations(b *programBindings) error {
	if ctx.refCountManager == nil {
		return nil
	}
	// Only another generation of references installed by destructors
	// counts towards the limit. A program can have any number of slots.
	limit := ctx.callStack.MaxDepth()
	depth := 0
	for {
		released := b.releasePass(ctx.refCountManager)
		if ctx.staticFields != nil && ctx.staticFields.releasePass(ctx.refCountManager) {
			released = true
		}
		if m, ok := ctx.refCountManager.(*defaultRefCountManager); ok {
			before := m.fields.next
			if m.releaseCycles() {
				// A destructor can temporarily retain a descendant. Revisiting
				// the shrinking graph is not another generation of references.
				if !released && m.fields.next == before {
					continue
				}
				released = true
			}
		}
		if !released {
			return nil
		}
		if depth >= limit {
			return fmt.Errorf("maximal recursion exceeded (%d) during program finalization", limit)
		}
		depth++
	}
}

// A destructor can repopulate any slot. Detach first so a nested assignment
// cannot release it twice, and re-read each slot before detaching it.
func (b *programBindings) releasePass(mgr RefCountManager) bool {
	released := false
	for i := len(b.names) - 1; i >= 0; i-- {
		name := b.names[i]
		old, _ := b.env.GetLocal(name)
		if empty := teardownReplacement(old); empty != nil {
			b.env.Define(name, mgr.IncrementRef(empty))
			if b.detached == nil {
				b.detached = make(map[string]detachedSlot)
			}
			b.detached[name] = detachedSlot{old, empty}
			mgr.DecrementRef(old)
			released = true
		}
	}
	return released
}

// Interpreter clients can inspect the final environment. Restore its
// non-owning values only after every destructor ran, preserving explicit
// assignments made by destructors (including an explicit nil).
func (b *programBindings) restore() {
	for name, slot := range b.detached {
		if current, _ := b.env.GetLocal(name); current == slot.empty {
			b.env.Define(name, slot.old)
		}
	}
}

func (b *staticBindings) releasePass(mgr RefCountManager) bool {
	released := false
	for i := len(b.slots) - 1; i >= 0; i-- {
		slot := b.slots[i]
		old := slot.fields[slot.name]
		if empty := teardownReplacement(old); empty != nil {
			slot.fields[slot.name] = mgr.IncrementRef(empty)
			mgr.DecrementRef(old)
			released = true
		}
	}
	return released
}
