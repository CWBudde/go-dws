package dwscript

import (
	"reflect"
	"strings"
	"testing"
)

func TestExactGoTypes(t *testing.T) {
	type Units int64
	type Count int
	type Short int16
	type Small int8
	type Index int32
	type Weight float32
	type Price float64
	type Flag bool
	type Label string
	type Batch []Units
	type Scores map[Label]Batch
	type Slot *Units
	type Transform func(Units) (Units, error)

	engine := typedHostEngine(t, map[string]any{
		"Measure": func(n Units) Units {
			if reflect.TypeOf(n) != reflect.TypeFor[Units]() || n != 5 {
				t.Errorf("got %T(%v), want Units(5)", n, n)
			}
			return n + 1
		},
		"Describe": func(n Count, i Index, s Short, b Small, w Weight, p Price, flag Flag, name Label) Label {
			if n != 1 || i != 2 || s != 3 || b != 4 || w != 5.5 || p != 6.5 || !flag {
				t.Error("wrong primitive values")
			}
			return name + "!"
		},
		"Adjust":     func(n Slot) { *n += 3 },
		"Collect":    func(items ...Units) Batch { return items },
		"ScoresFor":  func(scores Scores) Scores { scores["math"][0]++; return scores },
		"ApplyHost":  func(f Transform) (Units, error) { return f(5) },
		"MapHost":    func(f func(Batch) Batch) Batch { return f(Batch{5, 6}) },
		"ScoresHost": func(f func() Scores) Units { return f()["math"][0] },
	})
	for _, tc := range []struct{ name, source, want string }{
		{"units", `PrintLn(Measure(5));`, "6\n"},
		{"primitives", `PrintLn(Describe(1,2,3,4,5.5,6.5,True,'ok'));`, "ok!\n"},
		{"pointer", `var n:=5; Adjust(n); PrintLn(n);`, "8\n"},
		{"variadic", `PrintLn(Collect(3,5)[1]);`, "5\n"},
		{"named map and slice", `var a:=ScoresFor((math:[5,8])); PrintLn(a.math[0]);`, "6\n"},
		{"callback", `function Twice(x:Integer):Integer; begin Result:=x*2; end; PrintLn(ApplyHost(@Twice));`, "10\n"},
		{"callback map", `PrintLn(ScoresHost(lambda => ScoresFor((math:[5]))));`, "6\n"},
		{"callback slice", `type TBatch=array of Integer; function Echo(items:TBatch):TBatch; begin Result:=items; end; PrintLn(MapHost(@Echo)[1]);`, "6\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := engine.Eval(tc.source)
			if err != nil || !result.Success || result.Output != tc.want {
				t.Fatalf("Eval = %+v, %v, want %q", result, err, tc.want)
			}
		})
	}
}

func TestExactGoEmptySliceGrowth(t *testing.T) {
	type Amount int16
	type Batch []Amount
	type Rows []Batch
	type Scores map[string]Amount
	type Flag bool
	type Label string
	type Ratio float32

	for _, tc := range []struct {
		empty, check any
		name         string
	}{
		{func() Rows { return nil }, func(a Rows) bool { return len(a) == 1 && len(a[0]) == 0 }, "nested slice"},
		{func() []Scores { return nil }, func(a []Scores) bool { return len(a) == 1 && len(a[0]) == 0 }, "typed maps"},
		{func() Batch { return nil }, func(a Batch) bool { return len(a) == 1 && a[0] == 0 }, "integer"},
		{func() []Flag { return nil }, func(a []Flag) bool { return len(a) == 1 && !bool(a[0]) }, "boolean"},
		{func() []Label { return nil }, func(a []Label) bool { return len(a) == 1 && a[0] == "" }, "string"},
		{func() []Ratio { return nil }, func(a []Ratio) bool { return len(a) == 1 && a[0] == 0 }, "float"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := typedHostEngine(t, map[string]any{"Empty": tc.empty, "CheckZero": tc.check})
			result, err := engine.Eval(`var a:=Empty(); a.SetLength(1); PrintLn(CheckZero(a));`)
			if err != nil || !result.Success || result.Output != "True\n" {
				t.Fatalf("Eval = %+v, %v", result, err)
			}
		})
	}
}

func TestExactGoCallbackErrors(t *testing.T) {
	type Units int64
	engine := typedHostEngine(t, map[string]any{
		"FailHost": func(f func() (Units, error)) bool {
			v, err := f()
			return v == 0 && err != nil && strings.Contains(err.Error(), "failed")
		},
		"TryHost": func(f func() error) bool { err := f(); return err != nil && strings.Contains(err.Error(), "failed") },
	})
	result, err := engine.Eval(`
 function Broken:Integer; begin raise Exception.Create('failed'); end;
 procedure Fail; begin raise Exception.Create('failed'); end;
 procedure Pass; begin end;
 PrintLn(FailHost(@Broken)); PrintLn(TryHost(@Fail)); PrintLn(TryHost(@Pass));`)
	if err != nil || !result.Success || result.Output != "True\nTrue\nFalse\n" {
		t.Fatalf("Eval = %+v, %v", result, err)
	}
}

func TestExactGoDynamicMap(t *testing.T) {
	type Fields map[string]any
	want := Fields{"count": int64(5), "cost": 2.5, "label": "ok", "enabled": true, "empty": nil,
		"nested": map[string]any{"items": []any{int64(3), "four", nil, map[string]any{"n": int64(5)}}}}
	calls := 0
	engine := typedHostEngine(t, map[string]any{
		"FirstFields": func(all []Fields) Fields { return all[0] },
		"RoundTrip": func(fields Fields) map[string]any {
			calls++
			if !reflect.DeepEqual(fields, want) {
				t.Errorf("got %#v, want %#v", fields, want)
			}
			return fields
		},
	})
	result, err := engine.Eval(`
 var v:Variant:=5;
 var data:Variant:=RoundTrip(FirstFields([(count:v; cost:2.5; label:'ok'; enabled:True; empty:nil;
  nested:(items:[3,'four',nil,(n:5)]))]));
 var again:=RoundTrip(data); PrintLn(again.label); PrintLn(again.count);`)
	if err != nil || !result.Success || result.Output != "ok\n5\n" || calls != 2 {
		t.Fatalf("Eval = %+v, %v, calls %d", result, err, calls)
	}
}

func TestExactGoDynamicMapErrors(t *testing.T) {
	engine := typedHostEngine(t, map[string]any{
		"ReadFields":  func(map[string]any) { t.Error("host called with unsupported field") },
		"WriteFields": func() map[string]any { return map[string]any{"invalid": make(chan string)} },
	})
	for _, source := range []string{`ReadFields((invalid:TObject.Create));`, `WriteFields();`} {
		_, err := engine.Eval(source)
		if _, ok := err.(*RuntimeError); !ok || !strings.Contains(err.Error(), "invalid") || strings.Contains(err.Error(), "panic") {
			t.Errorf("%s: want conversion error for invalid field, got %v", source, err)
		}
	}
}

func TestExactGoRejectUnsupported(t *testing.T) {
	type Recursive map[string]Recursive
	type RecursiveFn func(RecursiveFn)
	for name, fn := range map[string]any{
		"typed nil":          (func())(nil),
		"recursive map":      func(Recursive) {},
		"recursive callback": func(RecursiveFn) {},
		"nested map":         func([]map[string]chan int) {},
		"map key":            func(map[int]bool) {},
		"interface":          func(map[string]error) {},
		"nested output":      func() map[string][]func() { return nil },
		"pointer output":     func() *int { return nil },
		"double pointer":     func(**int) {},
		"pointer element":    func(...*int) {},
		"pointer callback":   func(*func()) {},
		"callback input":     func(func(*int)) {},
		"callback output":    func(func() *int) {},
		"callback channel":   func(func(chan int)) {},
		"callback results":   func(func() (int, int)) {},
		"callback function":  func(func(func())) {},
		"output function":    func() func() { return nil },
	} {
		t.Run(name, func(t *testing.T) {
			engine := typedHostEngine(t, nil)
			if err := engine.RegisterFunction("Bad", fn); err == nil {
				t.Fatalf("accepted %T", fn)
			}
			if err := engine.RegisterFunction("Bad", func() {}); err != nil {
				t.Fatalf("failed registration left binding: %v", err)
			}
		})
	}
}
