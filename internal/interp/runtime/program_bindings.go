package runtime

import (
	"fmt"

	"github.com/cwbudde/go-dws/pkg/ident"
)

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
// Unit declarations can precede the main program.
func (ctx *ExecutionContext) OwnStaticField(fields map[string]Value, name string) {
	if ctx.refCountManager == nil {
		return
	}
	// An initially empty or scalar Variant can receive an object later.
	ctx.refCountManager.IncrementRef(fields[name])
	bindings := ctx.staticBindings()
	bindings.slots = append(bindings.slots, staticField{fields, name})
}

type detachedSlot struct{ old, empty Value }

type scriptSlot struct {
	env  *Environment
	name string
}

type programBindings struct {
	detached map[scriptSlot]detachedSlot
	scopes   []*Environment
	finished bool
}

// TrackProgramScope keeps declared variables alive through unit finalization.
// Register public and private unit scopes in dependency order, then main.
// Imported aliases and host bindings are borrowed, even in those scopes.
func (ctx *ExecutionContext) TrackProgramScope(env *Environment) {
	env.programScope = true
	if ctx.program == nil {
		ctx.program = &programBindings{}
	}
	ctx.program.scopes = append(ctx.program.scopes, env)
}

// DefineVariable retains a script-owned binding. Its lifetime ends with
// this scope, or after unit finalization for a program variable. Track
// initially empty slots too, since an assignment can populate them later.
func (ctx *ExecutionContext) DefineVariable(name string, value Value) {
	env, mgr := ctx.env, ctx.refCountManager
	if mgr == nil {
		env.Define(name, value)
		return
	}
	if HasManagedStorage(value) {
		mgr.IncrementRef(value)
	}
	// An unchecked redeclaration can reuse an existing owned slot. An
	// exposed alias with the same spelling is only shadowed.
	if old, ok := env.store.Get(name); ok && ident.Contains(env.owned, name) {
		env.Define(name, value)
		mgr.DecrementRef(old)
		return
	}
	env.Define(name, value)
	env.owned = append(env.owned, name)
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
// Empty aggregates stay bound until all callbacks finish. A closure can
// own a cycle of callbacks even when no object is reachable through it.
func teardownReplacement(value Value) Value {
	if !HasManagedStorage(value) || !needsFinalRelease(value) {
		return nil
	}
	return clearedStorage(value)
}

// Follow dynamic aliases at most once, including self-referential arrays.
func needsFinalRelease(value Value) bool {
	var todo []Value
	seen := make(map[Value]bool)
	found := false
	visit := func(v Value) {
		if found {
			return
		}
		node, _ := storageNode(v)
		switch node.(type) {
		case *ObjectInstance, *captureSet:
			found = true
			return
		}
		if node != nil && !seen[node] {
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
	case *VariantValue:
		return BoxVariant(nil)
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
		if (ctx.staticFields == nil || len(ctx.staticFields.slots) == 0) && ctx.exceptionState().pending.owned == nil {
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
	if host != nil {
		ctx.refCountManager.ReleaseObject(host)
	}

	err := ctx.releaseGenerations(b)
	if ctx.hostRefs > 0 {
		// Keep the empty slots and their declared views for late destructors.
		b.finished = true
		ctx.program = b
	} else {
		ctx.releaseEmptyStorage(b)
		b.restore()
		if ctx.staticFields != nil {
			ctx.staticFields.slots = nil
		}
	}
	return err
}

// releaseEmptyStorage balances the remaining containers after the last
// program or host release. Any objects were detached by releaseGenerations.
func (ctx *ExecutionContext) releaseEmptyStorage(b *programBindings) {
	if ctx.refCountManager == nil {
		return
	}
	for _, env := range b.scopes {
		for _, name := range env.owned {
			value, _ := env.GetLocal(name)
			ctx.refCountManager.DecrementRef(value)
		}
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
	state := ctx.exceptionState()
	defer func() { state.aborting = false }()
	for depth := 0; ; {
		// After the last permitted replacement, check for another one
		// without running any user code. A settled chain is a success.
		state.aborting = depth > limit
		released := ctx.releaseException(&state.pending)
		if b.releasePass(ctx.refCountManager) {
			released = true
		}
		if ctx.staticFields != nil && ctx.staticFields.releasePass(ctx.refCountManager) {
			released = true
		}
		if m, ok := ctx.refCountManager.(*defaultRefCountManager); ok {
			before := m.fields.next
			if m.releaseCycles() {
				// A destructor can temporarily retain a descendant. Revisiting
				// the shrinking graph is not another generation of references.
				if !released && m.fields.next == before && !state.aborting {
					continue
				}
				released = true
			}
		}
		if !released {
			return nil
		}
		if state.aborting {
			ctx.SetException(nil)
			return fmt.Errorf("maximal recursion exceeded (%d) during program finalization", limit)
		}
		depth++
	}
}

// A destructor can repopulate any slot. Detach first so a nested assignment
// cannot release it twice, and re-read each slot before detaching it.
func (b *programBindings) releasePass(mgr RefCountManager) bool {
	released := false
	for i := len(b.scopes) - 1; i >= 0; i-- {
		env := b.scopes[i]
		for j := len(env.owned) - 1; j >= 0; j-- {
			name := env.owned[j]
			old, _ := env.GetLocal(name)
			if empty := teardownReplacement(old); empty != nil {
				env.Define(name, mgr.IncrementRef(empty))
				if b.detached == nil {
					b.detached = make(map[scriptSlot]detachedSlot)
				}
				b.detached[scriptSlot{env, name}] = detachedSlot{old, empty}
				mgr.DecrementRef(old)
				released = true
			}
		}
	}
	return released
}

// Interpreter clients can inspect the final environment. Restore its
// non-owning values only after every destructor ran, preserving explicit
// assignments made by destructors (including an explicit nil).
func (b *programBindings) restore() {
	for key, slot := range b.detached {
		if current, _ := key.env.GetLocal(key.name); current == slot.empty {
			key.env.Define(key.name, slot.old)
		}
	}
	for _, env := range b.scopes {
		env.owned = nil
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
