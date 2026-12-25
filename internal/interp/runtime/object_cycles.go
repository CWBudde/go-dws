package runtime

import (
	"cmp"
	"slices"
)

// The reference count of a cycle never reaches zero. Track objects with
// managed fields and closures, which can form cycles through local variables
// alone. Normal destruction removes them immediately. Only finalization
// and a host's last release need to trace them.
// Like field mutation, tracing runs on the owning interpreter's goroutine.
type fieldOwners struct {
	order     map[Value]uint64
	protected map[Value]bool
	next      uint64
}

func (owners *fieldOwners) track(owner Value) {
	if _, ok := owners.order[owner]; ok {
		return
	}
	if owners.order == nil {
		owners.order = make(map[Value]uint64)
	}
	owners.next++
	owners.order[owner] = owners.next
}

// releaseCycles breaks links in unreachable cycles in owner-first order. Releasing
// that object's fields then drives ordinary reference counting. In particular
// an acyclic child stays alive while its parent's destructor is running.
// If a destructor publishes another reference, protect its graph until the
// next cleanup pass can observe which of those references survived.
func (m *defaultRefCountManager) releaseCycles() bool {
	fields := &m.fields
	if fields.protected != nil || len(fields.order) == 0 {
		return false
	}
	order, captures := fields.cycleOrder()
	if len(order) == 0 && len(captures) == 0 {
		return false
	}
	fields.protected = make(map[Value]bool)
	defer func() { fields.protected = nil }()
	released := false
	for _, obj := range order {
		if obj.Destroyed || obj.destructorClaimed || obj.fieldManager == nil || fields.protected[obj] {
			continue
		}
		obj.destructorClaimed = true
		m.invokeDestructor(obj)
		released = true
	}
	// Destructors can still invoke or publish their callbacks. Break any
	// remaining cycles through captured slots only after those calls finish.
	for _, set := range captures {
		if set.owners.manager == nil || fields.protected[set] {
			continue
		}
		m.releaseCaptures(set)
		released = true
	}
	return released
}

// cycleOrder subtracts all edges inside the graph from each storage count.
// Positive remainders identify external owners, including host references.
// Reverse DFS finish order visits owners before dependents, except for
// back edges inside a cycle. Ordinary field release destroys acyclic
// children, so the caller skips them by the time it reaches their slot.
func (owners *fieldOwners) cycleOrder() ([]*ObjectInstance, []*captureSet) {
	roots := make([]Value, 0, len(owners.order))
	var captures []*captureSet
	for owner := range owners.order {
		if set, ok := owner.(*captureSet); ok {
			captures = append(captures, set)
		} else {
			roots = append(roots, owner)
		}
	}
	// Start at objects so an object's callback can still use its other
	// captures even when it also captures the object itself.
	slices.SortFunc(roots, func(a, b Value) int { return cmp.Compare(owners.order[a], owners.order[b]) })
	slices.SortFunc(captures, func(a, b *captureSet) int { return cmp.Compare(owners.order[a], owners.order[b]) })
	for _, set := range captures {
		roots = append(roots, set)
	}
	order, external := ownershipPostorder(roots)
	seen := make(map[Value]bool)
	for value, count := range external {
		if count > 0 {
			markReachable(seen, value)
		}
	}
	slices.Reverse(order)
	order = slices.DeleteFunc(order, func(obj *ObjectInstance) bool { return seen[obj] })
	captures = slices.DeleteFunc(captures, func(set *captureSet) bool { return seen[set] })
	return order, captures
}

// Visit each storage node once, without recursion on script-controlled
// graphs. Aliases count as separate incoming edges, but a shared array
// owns its elements only once.
func ownershipPostorder(roots []Value) ([]*ObjectInstance, map[Value]int) {
	type frame struct {
		value  Value
		finish bool
	}
	var stack []frame
	var order []*ObjectInstance
	external := make(map[Value]int)
	seen := make(map[Value]bool)
	push := func(v Value, incoming int) {
		node, count := storageNode(v)
		if node == nil {
			return
		}
		if _, ok := external[node]; !ok {
			external[node] = count
		}
		external[node] -= incoming
		if !seen[node] {
			stack = append(stack, frame{value: node})
		}
	}
	for _, root := range roots {
		push(root, 0)
		for len(stack) > 0 {
			i := len(stack) - 1
			f := stack[i]
			stack = stack[:i]
			if f.finish {
				if o, ok := f.value.(*ObjectInstance); ok {
					order = append(order, o)
				}
			} else if !seen[f.value] {
				seen[f.value] = true
				stack = append(stack, frame{value: f.value, finish: true})
				eachChild(f.value, func(v Value) { push(v, 1) })
			}
		}
	}
	return order, external
}

func markReachable(seen map[Value]bool, value Value) {
	var todo []Value
	mark := func(v Value) {
		node, _ := storageNode(v)
		if node != nil && !seen[node] {
			seen[node] = true
			todo = append(todo, node)
		}
	}
	mark(value)
	for i := 0; i < len(todo); i++ {
		eachChild(todo[i], mark)
	}
}

func storageNode(value Value) (Value, int) {
	switch v := managedValue(value).(type) {
	case *captureSet:
		return v, v.owners.count
	case *captureCell:
		return v, v.refs
	case *InterfaceInstance:
		if v != nil {
			return storageNode(v.Object)
		}
	case *ObjectInstance:
		if v != nil && !v.Destroyed {
			return v, v.RefCount
		}
	case *ArrayValue:
		if v != nil {
			return v, v.owners.count
		}
	case *RecordValue:
		if v != nil {
			return v, v.owners.count
		}
	case *AssociativeArrayValue:
		if v != nil {
			return v, v.owners.count
		}
	}
	return nil, 0
}

func eachChild(node Value, visit func(Value)) {
	switch v := node.(type) {
	case *captureSet:
		for _, dep := range v.deps {
			visit(dep)
		}
	case *captureCell:
		visit(v.value())
	case *ObjectInstance:
		for _, field := range v.Fields {
			visit(field)
		}
	case *RecordValue:
		for _, field := range v.Fields {
			visit(field)
		}
	case *ArrayValue:
		for _, elem := range v.Elements {
			visit(elem)
		}
	case *AssociativeArrayValue:
		for i, hash := range v.hashes {
			if hash != 0 {
				visit(v.keys[i])
				visit(v.values[i])
			}
		}
	}
}
