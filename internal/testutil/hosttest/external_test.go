package hosttest

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestExternal(t *testing.T) {
	d := fixture(t, "External/simple")
	if got := runExternal(d); got.state != matched {
		t.Fatal(got)
	}
	e, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{d.source, "var b:TBoxedString;", "Blank();"} {
		if _, err := e.Compile(source); err == nil {
			t.Errorf("default engine compiled %q", source)
		}
	}
}

func TestExternalPreflight(t *testing.T) {
	d := fixture(t, "External/simple")
	for _, name := range []string{"TestReturnInt", "TestReturnObject", "TestObjectExc"} {
		for _, missing := range []bool{false, true} {
			var trace externalTrace
			bindings := trace.bindings()
			if missing {
				delete(bindings, name)
			} else {
				bindings[name] = func(int64) string { return "wrong" }
			}
			e, err := externalEngine(bindings)
			if err != nil {
				t.Fatal(err)
			}
			for _, source := range []string{d.source, "Print('too early'); " + d.source} {
				p, err := e.Compile(source)
				if err != nil {
					t.Fatal(err)
				}
				r, err := e.Run(p)
				if err == nil || !strings.Contains(err.Error(), name) || len(trace.calls) != 0 || r != nil && r.Output != "" {
					t.Errorf("%s missing=%v: %+v %v, trace %+v", name, missing, r, err, trace)
				}
			}
		}
	}
}

func TestExternalArray(t *testing.T) {
	var trace externalTrace
	e, err := externalEngine(trace.bindings())
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Eval("procedure TestArray(a:Integer;b:TStringDynArray); external; TestArray(1, ['Testing','testing','123']);")
	if err != nil || r.Output != "" || len(trace.calls) != 1 || trace.calls[0] != "TestArray[1 [Testing testing 123]]" {
		t.Fatalf("%+v %v %+v", r, err, trace)
	}
}

// Helper exports the two types from UExternalFunctionTests.SetUp.
// The script itself declares the external routines.
func externalEngine(bindings map[string]any) (*dwscript.Engine, error) {
	e, err := offline([]string{"Helper"}, slices.Sorted(maps.Keys(bindings))...)
	if err != nil {
		return nil, err
	}
	if err := e.RegisterUnit(dwscript.HostUnit{Name: "Helper", Implicit: true, Source: `unit Helper;
interface
type TBoxedString = class end;
type TStringDynArray = array of String;
implementation
end.`}); err != nil {
		return nil, err
	}
	for name, fn := range bindings {
		if err := e.RegisterFunction(name, fn); err != nil {
			return nil, err
		}
	}
	return e, nil
}

type TBoxedString struct{ dwscript.Object }

// Record assertions outside the script. Its two bare except handlers
// would otherwise hide failures in the argument checks themselves.
type externalTrace struct {
	box   TBoxedString
	calls []string
}

func (tr *externalTrace) record(name string, args ...any) {
	tr.calls = append(tr.calls, fmt.Sprintf("%s%v", name, args))
}

func (tr *externalTrace) object(name string, n int64, b TBoxedString) error {
	v, err := b.State()
	tr.record(name, n, b == tr.box, v, err)
	return err
}

func (tr *externalTrace) bindings() map[string]any {
	return map[string]any{
		"Blank":         func() { tr.record("Blank") },
		"Ints3":         func(a, b, c int64) { tr.record("Ints3", a, b, c) },
		"TestString":    func(a int64, b string) { tr.record("TestString", a, b) },
		"TestStringExc": func(a int64, b string) error { tr.record("TestStringExc", a, b); return errors.New("string abort") },
		"TestBool":      func(a int64, b bool) { tr.record("TestBool", a, b) },
		"TestStack":     func(a, b, c, d int64) { tr.record("TestStack", a, b, c, d) },
		"TestFloat":     func(a int64, b float64) { tr.record("TestFloat", a, b) },
		"TestReturnObject": func(call dwscript.CallContext) (TBoxedString, error) {
			obj, err := call.NewObject("TBoxedString")
			if err != nil {
				return TBoxedString{}, err
			}
			box := TBoxedString{obj}
			tr.record("TestReturnObject", !box.IsNil() && box != tr.box)
			tr.box = box
			return box, obj.Attach("Boxed String", func() {
				_, err := box.State()
				tr.record("FreeBoxedString", err != nil)
			})
		},
		"TestObject": func(a int64, b TBoxedString) error { return tr.object("TestObject", a, b) },
		"TestObjectExc": func(a int64, b TBoxedString) error {
			if err := tr.object("TestObjectExc", a, b); err != nil {
				return err
			}
			return errors.New("object abort")
		},
		"TestReturnInt": func(a, b int64) int64 { tr.record("TestReturnInt", a, b, a+b); return a + b },
		"TestArray": func(a int64, b []string) error {
			tr.record("TestArray", a, b)
			if a != 1 || !slices.Equal(b, []string{"Testing", "testing", "123"}) {
				return fmt.Errorf("TestArray(%d, %q)", a, b)
			}
			return nil
		},
	}
}

func runExternal(d driver) result {
	var trace externalTrace
	e, err := externalEngine(trace.bindings())
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	row := execute(d, e)
	if row.state != matched {
		return row
	}
	want := []string{
		"Blank[]", "Ints3[1 5 6]", "TestString[5 Testing]", "TestStringExc[5 Testing]",
		"TestBool[5 true]", "TestStack[1 5 12 -57]", "TestFloat[1 0.5]",
		"TestReturnObject[true]", "TestObject[1 true Boxed String <nil>]",
		"TestObjectExc[1 true Boxed String <nil>]", "TestReturnInt[1 5 6]", "FreeBoxedString[true]",
	}
	if !slices.Equal(trace.calls, slices.Concat(want, want)) {
		return result{d.name, mismatch, fmt.Sprintf("external calls: got %q, want two runs of %q", trace.calls, want)}
	}
	return row
}

// simple.pas swallows both aborts. Check the same bindings with named
// handlers so ignoring a returned Go error cannot produce a silent pass.
func TestExternalAborts(t *testing.T) {
	var trace externalTrace
	e, err := externalEngine(trace.bindings())
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Eval(`procedure TestStringExc(a:Integer; b:String); external;
procedure TestObjectExc(a:Integer; b:TBoxedString); external;
function TestReturnObject: TBoxedString; external;
try TestStringExc(5,'Testing'); Print('missed'); except on E:EHost do PrintLn(E.Message); end;
var box:=TestReturnObject;
try TestObjectExc(1,box); Print('missed'); except on E:EHost do PrintLn(E.Message); end;`)
	if err != nil || r.Output != "string abort\nobject abort\n" {
		t.Fatalf("%+v %v", r, err)
	}
}
