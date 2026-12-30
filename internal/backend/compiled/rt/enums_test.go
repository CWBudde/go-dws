package rt

import (
	"math"
	"testing"
)

func TestEnums_DeclarationOrder(t *testing.T) {
	l := baseLayout()
	l.Types = append(l.Types, Type{Kind: Enum, Members: []Member{
		{Name: "One", Ordinal: 1}, {Name: "Groß", Ordinal: 9}, {Name: "Alias", Ordinal: 9}, {Name: "End", Ordinal: math.MaxInt64},
	}}, Type{Kind: Enum})
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	bind := func(name string, result ID, params ...ID) Builtin {
		t.Helper()
		f := l.bindEnum(&Function{Name: name, Return: result, Params: params})
		if f == nil {
			t.Fatalf("missing %s", name)
		}
		return f
	}
	name := bind("enum.name", 4, 7)
	if name(r, []any{int64(9)}) != TextOf("Groß") || name(r, []any{int64(0)}) != TextOf("?") {
		t.Fatal("ordinal display")
	}
	byName := bind("enum.byname", 7, 4)
	for input, want := range map[string]int64{"one": 1, "T.Grand": 0, "T.Groß": 9, "ALIAS": 9, "T.E.One": 0, "End": math.MaxInt64} {
		if got := byName(r, []any{TextOf(input)}); got != want {
			t.Fatalf("%s = %v, want %d", input, got, want)
		}
	}
	for _, tc := range []struct {
		op                   string
		ordinal, delta, want int64
	}{
		{"enum.inc", 1, 1, 9}, {"enum.dec", 9, 1, 1}, {"enum.pred", 9, -2, math.MaxInt64}, {"enum.succ", 9, 1, 9},
	} {
		got := bind(tc.op, 7, 7, 2)(r, []any{tc.ordinal, tc.delta})
		if got != tc.want || r.Failed() {
			t.Errorf("%+v: %v, %v", tc, got, r.Take())
		}
	}
	if l.bindEnum(&Function{Name: "enum.inc", Return: 8, Params: []ID{7, 2}}) != nil {
		t.Fatal("different enum results accepted")
	}
}

func TestEnums_StepFaults(t *testing.T) {
	r := storageRuntime(t)
	r.At = Position{Line: 3, Column: 7}
	entries := []Member{{Ordinal: -10}, {Ordinal: 0}}
	for _, tc := range []struct {
		op, want       string
		ordinal, delta int64
	}{
		{"enum.inc", "Inc() cannot increment enum beyond its maximum value", 0, 1},
		{"enum.dec", "Dec() cannot decrement enum below its minimum value", -10, 1},
		{"enum.pred", "Pred() cannot get successor of maximum enum value", 0, math.MinInt64},
		{"enum.succ", "Succ() cannot get successor of maximum enum value", 0, math.MaxInt64},
		{"enum.succ", "Invalid enum ordinal 2", 2, 1},
		{"enum.inc", "Inc() with delta not supported for enum types", -10, 2},
	} {
		r.enumStep(entries, tc.op, tc.ordinal, tc.delta)
		if e := r.Take(); e == nil || e.Message != tc.want || e.Position != r.At {
			t.Errorf("%+v: %v", tc, e)
		}
	}
}
