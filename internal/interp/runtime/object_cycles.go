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
	// The number of tracked closures, and the number that starts the next
	// search for cycles among them.
	closures, collectAt int
}

// Collecting closures traces the whole graph. Wait for as many new closures
// as the last pass left nodes, so the cost per closure stays constant.
const minClosureGrowth = 1024

func (owners *fieldOwners) track(owner Value) {
	if _, ok := owners.order[owner]; ok {
		return
	}
	if owners.order == nil {
		owners.order = make(map[Value]uint64)
	}
	owners.next++
	owners.order[owner] = owners.next
	if _, ok := owner.(*captureSet); ok {
		owners.closures++
	}
}

func (owners *fieldOwners) untrackClosure(set *captureSet) {
	if _, ok := owners.order[set]; ok {
		delete(owners.order, set)
		owners.closures--
	}
}

// collectClosures drops unreachable cycles of closures while the program
// runs. A recursive lambda captures its own variable, so each call that
// creates one would otherwise occupy memory until the program ends. Cycles
// connected to an unreachable object wait for finalization, because its
// destructor must not run at an arbitrary point. Call this between
// statements, when each reference in use is counted.
func (m *defaultRefCountManager) collectClosures() {
	fields := &m.fields
	if fields.closures < max(fields.collectAt, minClosureGrowth) || fields.protected != nil {
		return
	}
	objects, captures, nodes, live := fields.trace()
	owners := make(map[Value][]Value)
	for node := range nodes {
		if !live[node] {
			eachChild(node, func(v Value) {
				if child, _ := storageNode(v); child != nil && !live[child] {
					owners[child] = append(owners[child], node)
				}
			})
		}
	}
	// A destructor can also use the callbacks that its object leads to.
	keep, needed := make(map[Value]bool), make(map[Value]bool)
	var todo []Value
	for _, obj := range objects {
		markReachable(needed, obj)
		keep[obj] = true
		todo = append(todo, obj)
	}
	for len(todo) > 0 {
		node := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, owner := range owners[node] {
			if !keep[owner] {
				keep[owner] = true
				todo = append(todo, owner)
			}
		}
	}
	for _, set := range captures {
		if !keep[set] && !needed[set] && set.owners.manager != nil {
			m.releaseCaptures(set)
		}
	}
	fields.collectAt = fields.closures + max(len(live)+len(keep)+len(needed), minClosureGrowth)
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
	order, captures, _, _ := owners.trace()
	return order, captures
}

// trace returns the unreachable objects and closures, every visited node and
// the nodes that an external owner can still reach.
func (owners *fieldOwners) trace() ([]*ObjectInstance, []*captureSet, map[Value]int, map[Value]bool) {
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
	return order, captures, external, seen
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
