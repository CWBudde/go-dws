package rt

import "math"

// Stack owns the Go roots of a native invocation. A nonzero handle is an
// index, never a Go pointer. Each reference-valued SSA definition reuses
// its own slot on every trip around a loop. A call may borrow handles
// from any of its callers, but returns its result in a caller-owned slot.
type Stack struct {
	*Runtime
	dispatch func(ID, []uint64) uint64
	roots    []any
	frames   []frame
}

type frame struct {
	saved     Position
	base, end int
	fn        ID
}

// Start constructs the native calling environment. The dispatcher belongs
// to the compiled module. It synchronously invokes a known routine by ID.
func Start(l Layout, dispatch func(ID, []uint64) uint64) (*Stack, error) {
	s := &Stack{dispatch: dispatch, roots: make([]any, 2), frames: []frame{{base: 1, end: 2}}}
	r, err := New(l, s.invoke)
	if err != nil {
		return nil, err
	}
	s.Runtime = r
	r.snapshot = s.stackTrace
	return s, nil
}

func (s *Stack) top() frame { return s.frames[len(s.frames)-1] }

// Enter opens a frame. Slot zero is reserved for results of callbacks.
// The main program is outside the limit of 1024 nested script calls.
func (s *Stack) Enter(fn, slots ID) bool {
	if !s.routine(fn) || slots > MaxElements || uint64(len(s.roots))+uint64(slots) > 4*MaxElements {
		s.Fail("Invalid or oversized native frame")
		return false
	}
	if len(s.frames) >= 1026 {
		s.Raise(&Exception{Class: "EScriptStackOverflow", Message: "Maximal recursion exceeded (1024)", Position: s.At})
		return false
	}
	start := len(s.roots)
	s.roots = append(s.roots, make([]any, 1+slots)...)
	s.frames = append(s.frames, frame{saved: s.At, base: start, end: len(s.roots), fn: fn})
	s.At = Position{Routine: s.Functions[fn].Name}
	return true
}

func (s *Stack) truncate(n int) {
	clear(s.roots[n:])
	s.roots = s.roots[:n]
}

// Leave closes the current frame on normal or exceptional return. A returned
// reference itself is copied to the parent before its handle becomes invalid.
func (s *Stack) Leave(word uint64, dst ID) uint64 {
	if len(s.frames) == 1 {
		s.Fail("Invalid native return")
		return 0
	}
	f := s.top()
	t := s.Functions[f.fn].Return
	ref := s.Types[t].Kind.Reference()
	var result any
	if ref && !s.Failed() {
		result = Clone(s.Get(word))
	}
	s.truncate(f.base)
	s.frames = s.frames[:len(s.frames)-1]
	s.At = f.saved
	if s.Failed() {
		return 0
	}
	if ref {
		return s.Pin(dst, result)
	}
	return word
}

// Get resolves a handle. Zero is the unique nil handle.
func (s *Stack) Get(word uint64) any {
	if word >= uint64(len(s.roots)) {
		s.Fail("Invalid native handle")
		return nil
	}
	return s.roots[word]
}

// Pin replaces a root in the active frame. It has no effect on observable
// ownership, which is controlled by the program's retain and release calls.
func (s *Stack) Pin(slot ID, value any) uint64 {
	f := s.top()
	if uint64(slot) >= uint64(f.end-f.base) {
		s.Fail("Invalid native root slot")
		return 0
	}
	i := f.base + int(slot)
	s.roots[i] = value
	if value == nil {
		return 0
	}
	return uint64(i)
}

// Move snapshots phi inputs and rebinds them simultaneously to consecutive
// slots. Update the caller's words to point at the new bindings.
func (s *Stack) Move(first ID, words []uint64) {
	f := s.top()
	if uint64(first)+uint64(len(words)) > uint64(f.end-f.base) {
		s.Fail("Invalid native phi bindings")
		return
	}
	tmp := make([]any, len(words))
	for i, w := range words {
		tmp[i] = s.Get(w)
	}
	if s.Failed() {
		return
	}
	for i, v := range tmp {
		words[i] = s.Pin(first+ID(i), v)
	}
}

// Reference reports whether the native ABI represents k by a root handle.
func (k Kind) Reference() bool {
	switch k {
	case Invalid, Void, Boolean, Integer, Float, Enum:
		return false
	default:
		return true
	}
}

// Decode imports an ABI word according to a verified type.
func (s *Stack) Decode(t ID, w uint64) any {
	switch s.Types[t].Kind {
	case Void:
		return nil
	case Boolean:
		return w != 0
	case Integer, Enum:
		return int64(w)
	case Float:
		return math.Float64frombits(w)
	default:
		return s.Get(w)
	}
}

// Encode exports a typed value, rooting references in the active frame.
func (s *Stack) Encode(t, slot ID, v any) uint64 {
	if s.Failed() {
		return 0
	}
	switch s.Types[t].Kind {
	case Void:
		return 0
	case Boolean:
		if b, ok := v.(bool); ok {
			if b {
				return 1
			}
			return 0
		}
	case Integer, Enum:
		if n, ok := v.(int64); ok {
			return uint64(n)
		}
	case Float:
		if n, ok := v.(float64); ok {
			return math.Float64bits(n)
		}
	default:
		return s.Pin(slot, v)
	}
	s.Fail("Invalid native scalar value")
	return 0
}

// References passed back into the program as callback arguments borrow
// additional roots for exactly the duration of this synchronous call.
func (s *Stack) invoke(id ID, args []any) any {
	if s.dispatch == nil {
		s.Fail("Missing native callback")
		return nil
	}
	f := &s.Functions[id]
	words := make([]uint64, len(args))
	base := len(s.roots)
	defer s.truncate(base)
	for i, v := range args {
		t := f.Params[i]
		if s.Types[t].Kind.Reference() {
			if v != nil {
				words[i] = uint64(len(s.roots))
				s.roots = append(s.roots, v)
			}
		} else {
			words[i] = s.Encode(t, 0, v)
		}
	}
	if s.Failed() {
		return nil
	}
	result := s.dispatch(id, words)
	if s.Failed() {
		return nil
	}
	return s.Decode(f.Return, result)
}
