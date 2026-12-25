package rt

import (
	"math"
	"testing"
)

func TestStackRoots(t *testing.T) {
	l := baseLayout()
	l.Functions = append(l.Functions, Function{Name: "echo", Params: []ID{4}, Return: 4})
	var s *Stack
	var err error
	s, err = Start(l, func(id ID, args []uint64) uint64 {
		if !s.Enter(id, 2) {
			t.Fatal(s.Take())
		}
		input := s.Decode(4, args[0]).(Text)
		return s.Leave(s.Pin(1, input+TextOf("!")), 0)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !s.Enter(1, 3) {
		t.Fatal(s.Take())
	}
	initial := len(s.roots)
	a, b := s.Pin(1, TextOf("a")), s.Pin(2, TextOf("b"))
	// Simultaneous SSA phi bindings can swap two values on a self edge.
	words := []uint64{b, a}
	s.Move(1, words)
	if s.Get(words[0]) != TextOf("b") || s.Get(words[1]) != TextOf("a") {
		t.Fatal("roots were overwritten")
	}
	for range 10000 {
		if got := s.Call(3, []any{TextOf("x")}); got != TextOf("x!") {
			t.Fatal(got)
		}
		s.Pin(3, new(Cell))
	}
	if len(s.roots) != initial || s.Get(a) != TextOf("b") {
		t.Fatal("roots escaped callback")
	}
	s.Leave(0, 0)
	if s.Get(b) != nil || !s.Failed() {
		t.Fatal("stale handle after return")
	}
	if s.Take() == nil || s.Get(0) != nil || s.Failed() {
		t.Fatal("nil handle")
	}
}

func TestStackInlineReturn(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: RecordKind, Fields: []Field{{Type: 2}}})
	l.Functions = append(l.Functions, Function{Name: "value", Return: 7})
	s, err := Start(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Enter(1, 1) || !s.Enter(3, 1) {
		t.Fatal(s.Take())
	}
	input := s.NewRecord(7)
	result := s.Leave(s.Pin(1, input), 1)
	input.Fields[0].Value = int64(12)
	if r, ok := s.Get(result).(*Record); !ok || r.Fields[0].Value != int64(0) {
		t.Fatal("inline return retained a reference to its caller's storage")
	}
}

func TestStackCallbackErrors(t *testing.T) {
	l := baseLayout()
	if _, err := Start(Layout{}, nil); err == nil {
		t.Fatal("invalid layout accepted")
	}
	s, err := Start(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []func(){
		func() { s.Call(2, []any{int64(1)}) },
		func() { s.Leave(0, 0) },
		func() { s.Encode(2, 0, true) },
		func() { s.Encode(3, 0, Text("")) },
		func() { s.Encode(5, 0, nil) },
		func() { s.Move(0, []uint64{1000}) },
	} {
		bad()
		if s.Take() == nil {
			t.Fatal("missing exception")
		}
	}
	s.dispatch = func(_ ID, words []uint64) uint64 {
		if len(words) == 1 && int64(words[0]) < 0 {
			s.Fail("negative")
			return 0
		}
		return words[0] + 1
	}
	if v := s.Call(2, []any{int64(9)}); v != int64(10) {
		t.Fatal(v)
	}
	for _, bad := range []any{int64(-1), TextOf("bad")} {
		if v := s.Call(2, []any{bad}); v != nil || s.Take() == nil {
			t.Fatalf("invalid callback result %v", v)
		}
	}
}

func TestStackPrimitiveBits(t *testing.T) {
	s, err := Start(baseLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		value any
		id    ID
		word  uint64
	}{
		{int64(math.MinInt64), 2, 1 << 63}, {int64(1<<53 + 1), 2, 1<<53 + 1},
		{math.Copysign(0, -1), 3, 1 << 63}, {math.Inf(-1), 3, math.Float64bits(math.Inf(-1))},
		{false, 5, 0}, {true, 5, 1},
	} {
		if w := s.Encode(tc.id, 0, tc.value); w != tc.word || s.Decode(tc.id, w) != tc.value || s.Failed() {
			t.Fatalf("%v = %#x: %+v", tc, w, s.Take())
		}
	}
}

func TestStackGuard(t *testing.T) {
	s, err := Start(baseLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= 1024; i++ {
		if !s.Enter(1, 0) {
			t.Fatalf("frame %d: %v", i, s.Take())
		}
	}
	at := Position{Routine: "Deep", Line: 8, Column: 17}
	s.At = at
	if s.Enter(1, 0) {
		t.Fatal("recursion guard missing")
	}
	e := s.Take()
	if e == nil || e.Class != "EScriptStackOverflow" || e.Message != "Maximal recursion exceeded (1024)" || e.Position != at {
		t.Fatalf("stack: %+v", e)
	}
	s.Raise(e)
	for range 1025 {
		s.Leave(0, 0)
	}
	if got := s.Take(); got != e || got.Position != at {
		t.Fatalf("lost the original call site on rethrow: %+v", got)
	}
	if s.Failed() || !s.Enter(1, 0) {
		t.Fatal("depth not restored")
	}
	s.Leave(0, 0)
}

func TestStackInvalidSlots(t *testing.T) {
	s, err := Start(baseLayout(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Enter(1, 0) {
		t.Fatal(s.Take())
	}
	s.Pin(1, TextOf("outside"))
	if s.Take() == nil {
		t.Fatal("out-of-frame write")
	}
	s.Move(0, []uint64{1, 1})
	if s.Take() == nil {
		t.Fatal("bad parallel move")
	}
	s.Leave(0, 0)
	if s.Enter(50, 0) || s.Take() == nil {
		t.Fatal("missing declaration")
	}
	if s.Enter(1, math.MaxUint32) || s.Take() == nil {
		t.Fatal("unbounded frame")
	}
}
