package rt

// Map holds one shared associative array. Keys enumerates occupied buckets
// in DWScript hash order, so Go's randomized map iteration cannot be used.
type Map struct {
	onWrite            func(*Runtime)
	buckets            []*mapEntry
	refs, count, limit int
	key, elem          ID
}

type mapEntry struct {
	key   any
	value Cell
	hash  uint32
}

// NewMap creates an empty associative array of the given map type.
func (r *Runtime) NewMap(t ID) *Map {
	if !r.kind(t, MapKind) {
		r.Fail("Invalid associative array type")
		return nil
	}
	d := &r.Types[t]
	return &Map{key: d.Key, elem: d.Elem, limit: int(MaxElements / (r.Width(d.Key) + r.Width(d.Elem)))}
}

// Len counts the entries currently present. A nil map is empty.
func (m *Map) Len() int64 {
	if m == nil {
		return 0
	}
	return int64(m.count)
}

func (m *Map) retain(*Runtime) {
	if m != nil {
		m.refs++
	}
}

func (m *Map) release(r *Runtime) {
	if m == nil || m.refs == 0 {
		return
	}
	m.refs--
	if m.refs == 0 {
		m.clear(r, true)
	}
}

// Detach all entries before invoking user code. A final release drops
// every key before any value. Explicit Clear drops each value then its key.
func (m *Map) clear(r *Runtime, final bool) {
	if m == nil {
		return
	}
	old := m.buckets
	m.buckets = nil
	m.count = 0
	var pending releaseList
	if final {
		for _, e := range old {
			if e != nil {
				borrowElement(e.key, &pending)
			}
		}
	}
	for _, e := range old {
		if e != nil {
			borrowElement(e.value.Value, &pending)
			if !final {
				borrowElement(e.key, &pending)
			}
		}
	}
	pending.drop(r)
}

// MapIndex projects a snapshot of a key. Each access looks it up again, so
// the address follows growth, deletion and reassignment through a var base.
// The element type is supplied even for nil maps, whose reads return defaults.
func (r *Runtime) MapIndex(base, index any, elem ID) *Cell {
	if !r.valid(elem) {
		r.Fail("Invalid associative array element")
		return nil
	}
	key := Clone(index)
	hash := r.mapHash(key)
	// Probe the base at projection time without constructing a potentially
	// large default record until a load or store actually needs it.
	r.mapBase(base, elem, false)
	if r.Failed() {
		return nil
	}
	return &Cell{project: func(r *Runtime, write bool) (*Cell, bool) {
		m := r.mapBase(base, elem, write)
		if r.Failed() {
			return nil, false
		}
		if e := m.lookup(r, key, hash); e != nil {
			return &e.value, true
		}
		if write {
			return m.insert(r, key, hash, r.Initial(elem)), true
		}
		return &Cell{Value: m.missing(r, key, hash, elem)}, false
	}}
}

func (r *Runtime) mapBase(base any, elem ID, write bool) *Map {
	v := r.projectionBase(base, write)
	if r.Failed() {
		return nil
	}
	m, ok := v.(*Map)
	switch {
	case !ok && v != nil || m != nil && m.elem != elem:
		r.Fail("Expected an associative array")
	case write && m == nil:
		r.Fail("Cannot write to nil associative array")
	}
	return m
}

// A load of an absent slot may be followed by m[k].Add(v) or by a
// mutation nested inside a record or static array. All reference leaves
// share one pending insertion. Once resolved, even a detached sibling
// cannot resurrect the entry after deletion.
func (m *Map) missing(r *Runtime, key any, hash uint32, elem ID) any {
	value := r.Initial(elem)
	switch value.(type) {
	case *Array, *Record, *Map:
	default:
		return value
	}
	publish := func(r *Runtime) {
		if m == nil {
			r.Fail("Cannot write to nil associative array")
			return
		}
		if m.lookup(r, key, hash) == nil {
			m.insert(r, key, hash, value)
		}
	}
	deferMapWrite(value, func(r *Runtime) {
		if publish != nil {
			publish(r)
			if !r.Failed() {
				publish = nil
			}
		}
	})
	return value
}

func deferMapWrite(value any, commit func(*Runtime)) {
	if cells, inline := inlineCells(value); inline {
		for i := range cells {
			deferMapWrite(cells[i].Value, commit)
		}
		return
	}
	switch v := value.(type) {
	case *Array:
		v.onWrite = commit
	case *Map:
		v.onWrite = commit
	}
}

func (m *Map) lookup(r *Runtime, key any, hash uint32) *mapEntry {
	if m == nil || m.count == 0 {
		return nil
	}
	return m.buckets[m.find(r, key, hash)]
}

func (m *Map) find(r *Runtime, key any, hash uint32) int {
	mask := len(m.buckets) - 1
	for i := int(hash) & mask; ; i = (i + 1) & mask {
		e := m.buckets[i]
		if e == nil || e.hash == hash && r.sameElement(key, e.key) {
			return i
		}
	}
}

func (m *Map) grow(r *Runtime) {
	old := m.buckets
	m.buckets = make([]*mapEntry, max(32, 2*len(old)))
	for _, e := range old {
		if e != nil {
			m.buckets[m.find(r, e.key, e.hash)] = e
		}
	}
}

func (m *Map) insert(r *Runtime, key any, hash uint32, value any) *Cell {
	if m.count >= m.limit {
		r.Fail("Associative array too large")
		return nil
	}
	if commit := m.onWrite; commit != nil {
		commit(r)
		if r.Failed() {
			return nil
		}
		m.onWrite = nil
	}
	if m.count*16 >= len(m.buckets)*11 {
		m.grow(r)
	}
	i := m.find(r, key, hash)
	r.Retain(key)
	r.Retain(value)
	e := &mapEntry{key: key, hash: hash, value: Cell{Value: value}}
	m.buckets[i] = e
	m.count++
	return &e.value
}

func (m *Map) delete(r *Runtime, key any) bool {
	if m == nil || m.count == 0 {
		return false
	}
	gap := m.find(r, key, r.mapHash(key))
	old := m.buckets[gap]
	if old == nil {
		return false
	}
	// Move an entry back only when the gap is on its probe path, including
	// when the sequence wraps around the end of the bucket table.
	mask := len(m.buckets) - 1
	for i := (gap + 1) & mask; m.buckets[i] != nil; i = (i + 1) & mask {
		start := int(m.buckets[i].hash) & mask
		if (gap-start)&mask < (i-start)&mask {
			m.buckets[gap] = m.buckets[i]
			gap = i
		}
	}
	m.buckets[gap] = nil
	m.count--
	var pending releaseList
	borrowElement(old.value.Value, &pending)
	borrowElement(old.key, &pending)
	pending.drop(r)
	return true
}

func (m *Map) keys(r *Runtime, result ID) *Array {
	a := r.NewArray(result, m.Len())
	if m == nil || a == nil {
		return a
	}
	i := 0
	for _, e := range m.buckets {
		if e != nil {
			a.Cells[i].Value = Clone(e.key)
			borrowElement(a.Cells[i].Value, nil)
			i++
		}
	}
	return a
}

func (l *Layout) bindMap(f *Function) Builtin {
	if len(f.Params) == 0 || !l.kind(f.Params[0], MapKind) {
		return nil
	}
	key := l.Types[f.Params[0]].Key
	switch f.Name {
	case "map.keys":
		if len(f.Params) == 1 && l.dynamicList(f.Return, key) {
			return func(r *Runtime, args []any) any {
				m := as[*Map](args[0])
				return m.keys(r, f.Return)
			}
		}
	case "map.clear":
		if l.signature(f, Void, MapKind) {
			return func(r *Runtime, args []any) any {
				m := as[*Map](args[0])
				m.clear(r, false)
				return nil
			}
		}
	case "map.delete", "map.contains":
		if len(f.Params) == 2 && f.Params[1] == key && l.kind(f.Return, Boolean) {
			return func(r *Runtime, args []any) any {
				m := as[*Map](args[0])
				if f.Name == "map.delete" {
					return m.delete(r, args[1])
				}
				return m.lookup(r, args[1], r.mapHash(args[1])) != nil
			}
		}
	}
	return nil
}
