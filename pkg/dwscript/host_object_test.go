package dwscript

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

// A named wrapper selects a specific script class. Object alone is TObject.
type TCounter struct{ Object }

const countersSource = `unit Counters;
interface
type TCounter = class
 private
   FTag: Integer;
   function GetCount: Integer;
 public
   constructor Create(n: Integer);
   procedure Bump;
   property Count: Integer read GetCount;
   property Tag: Integer read FTag write FTag;
end;
function Echo(c: TCounter): TCounter; external;
function Same(a, b: TObject): Boolean; external;
function NameOf(obj: TObject): String; external;
implementation
procedure Init(c:TCounter; n:Integer); external;
procedure AddOne(c:TCounter); external;
function ReadCount(c:TCounter):Integer; external;
constructor TCounter.Create(n:Integer);
begin
 FTag:=n;
 Init(Self,n);
 if n<0 then raise Exception.Create('construction failed');
end;
procedure TCounter.Bump; begin AddOne(Self); end;
function TCounter.GetCount:Integer; begin Result:=ReadCount(Self); end;
end.`

type counterTrace struct {
	seen         []TCounter
	released     []int64
	panicOnClose bool
}

func (tr *counterTrace) unit() HostUnit {
	read := func(c TCounter) (*int64, error) {
		v, err := c.State()
		if err != nil {
			return nil, err
		}
		p, ok := v.(*int64)
		if !ok {
			return nil, errors.New("missing counter")
		}
		return p, nil
	}
	return HostUnit{Name: "Counters", Source: countersSource, Implicit: true, Bindings: map[string]any{
		"Init": func(c TCounter, n int64) error {
			tr.seen = append(tr.seen, c)
			if err := c.Attach(&n, func() {
				tr.released = append(tr.released, n)
				if tr.panicOnClose {
					panic("close failed")
				}
			}); err != nil {
				return err
			}
			if err := c.Attach(nil, nil); err == nil {
				return errors.New("double attachment")
			}
			if n == -2 {
				return errors.New("host construction failed")
			}
			return nil
		},
		"AddOne": func(c TCounter) error {
			p, err := read(c)
			if err == nil {
				*p++
			}
			return err
		},
		"ReadCount": func(c TCounter) (int64, error) {
			p, err := read(c)
			if err != nil {
				return 0, err
			}
			return *p, nil
		},
		"Echo": func(c TCounter) TCounter { return c },
		"Same": func(a, b Object) bool { return a == b },
		"NameOf": func(o Object) (string, error) {
			if o.IsNil() {
				return "none", nil
			}
			return o.ClassName()
		},
	}}
}

func TestHostObjectIdentity(t *testing.T) {
	trace := &counterTrace{}
	e := unitEngine(t, unitGrants("Counters"))
	installUnit(t, e, trace.unit())
	noHostCompile(t, e, "var c:=TCounter.Create(2); Print(c.FTag);")
	noHostCompile(t, e, "Print(Echo(TObject.Create));")
	hostOutput(t, e, `type TChild = class(TCounter) end;
 var c:=TChild.Create(4);
 var b:TCounter:=Echo(c);
 PrintLn(Same(b,c));
 PrintLn(NameOf(b));
 PrintLn(c.Tag);
 b.Tag:=9;
 c.Bump;
 PrintLn(b.Count);
 PrintLn(c.Tag);
 PrintLn(Same(c,nil));
 PrintLn(NameOf(Echo(nil)));
 c:=nil;
 PrintLn(b.Count);`, "True\nTChild\n4\n5\n9\nFalse\nnone\n5\n")
	if len(trace.seen) != 2 || trace.seen[0] == trace.seen[1] || fmt.Sprint(trace.released) != "[5 5]" {
		t.Fatalf("trace %+v", trace)
	}
	for _, obj := range trace.seen {
		if obj.IsNil() {
			t.Error("released object became nil")
		}
		if _, err := obj.State(); err == nil || !strings.Contains(err.Error(), "released") {
			t.Errorf("after release: %v", err)
		}
		if _, err := obj.ClassName(); err == nil {
			t.Error("read released class")
		}
		if err := obj.Attach(nil, nil); err == nil {
			t.Error("attached to released object")
		}
	}
}

func TestHostObjectCleanup(t *testing.T) {
	for _, tc := range []struct{ name, source, want, problem, cleanup string }{
		{"explicit", "var c:=TCounter.Create(1); var b:=c; c.Free; Print('after'); b.Bump;", "after", "destroyed", "[1]"},
		{"late host input", "var c:=TCounter.Create(2); c.Free; Print(NameOf(c));", "", "released", "[2]"},
		{"early release", "var c:=TCounter.Create(3); c:=nil; Print(Cleaned());", "1", "", "[3]"},
		{"last alias", "var c:=TCounter.Create(4); var b:=c; c:=nil; Print(Cleaned()); b:=nil; Print(Cleaned());", "01", "", "[4]"},
		{"construct exception", "try var c:=TCounter.Create(-1); except Print('caught'); end; Print(Cleaned());", "caught1", "", "[-1]"},
		{"host exception", "try var c:=TCounter.Create(-2); except on E:EHost do Print(E.Message); end; Print(Cleaned());", "host construction failed1", "", "[-2]"},
		{"script failure", "var c:=TCounter.Create(5); raise Exception.Create('failed');", "", "failed", "[5]"},
		{"cleanup panic", "var c:=TCounter.Create(6); var b:=TCounter.Create(7);", "", "close failed", "[7 6]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			trace := &counterTrace{panicOnClose: tc.name == "cleanup panic"}
			e := unitEngine(t)
			installUnit(t, e, trace.unit())
			if err := e.RegisterFunction("Cleaned", func() int64 { return int64(len(trace.released)) }); err != nil {
				t.Fatal(err)
			}
			p, err := e.Compile(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			r, err := e.Run(p)
			if (err == nil) != (tc.problem == "") || err != nil && !strings.Contains(err.Error(), tc.problem) || r == nil || r.Success != (err == nil) || r.Output != tc.want || fmt.Sprint(trace.released) != tc.cleanup {
				t.Errorf("%+v %v release %v, want %q %q %s", r, err, trace.released, tc.want, tc.problem, tc.cleanup)
			}
		})
	}
}

type TBox struct{ Object }

func TestHostObjectConstructionFromGo(t *testing.T) {
	e := unitEngine(t, unitGrants("Boxes"))
	var saved CallContext
	var stale TBox
	var cleaned int
	installUnit(t, e, HostUnit{Name: "Boxes", Source: `unit Boxes; interface
 type TBox=class
 public
  N:Integer;
  constructor Create;
 end;
 function Box:TBox;external;
 function Wrong:TBox;external;
 function StaleBox:TBox;external;
 implementation constructor TBox.Create; begin N:=42; end; end.`, Implicit: true, Bindings: map[string]any{
		"Box": func(call CallContext) (TBox, error) {
			saved = call
			obj, err := call.NewObject("TBox")
			if err != nil {
				return TBox{}, err
			}
			stale = TBox{obj}
			return stale, obj.Attach("Go", func() { cleaned++ })
		},
		"Wrong":    func(call CallContext) (TBox, error) { o, err := call.NewObject("TObject"); return TBox{o}, err },
		"StaleBox": func() TBox { return stale },
	}})
	hostOutput(t, e, "var b:=Box; PrintLn(b.N); PrintLn(b.ClassName);", "42\nTBox\n")
	if cleaned != 2 {
		t.Fatalf("cleanup %d", cleaned)
	}
	if _, err := saved.NewObject("TBox"); err == nil {
		t.Fatal("call still active")
	}
	for _, tc := range []struct{ script, why string }{{"Print(StaleBox.N);", "execution"}, {"Print(Wrong.N);", "TBox"}} {
		if r, err := e.Eval(tc.script); err == nil || !strings.Contains(err.Error(), tc.why) || r == nil || r.Output != "" {
			t.Errorf("%s: %+v %v", tc.script, r, err)
		}
	}
}

func TestHostObjectSignatures(t *testing.T) {
	e := unitEngine(t)
	tr := &counterTrace{}
	bad := tr.unit()
	bad.Bindings["Echo"] = func(c TBox) TBox { return c }
	if err := e.RegisterUnit(bad); err == nil || !strings.Contains(err.Error(), "Echo") {
		t.Errorf("accepted wrong wrapper: %v", err)
	}
	for _, fn := range []any{
		func(Object, CallContext) {}, func(*Object) {}, func([]Object) {},
		func(struct{ Object }) {}, func(func(CallContext)) {},
	} {
		if err := e.RegisterFunction("Bad", fn); err == nil {
			t.Errorf("accepted %T", fn)
		}
	}
	u := tr.unit()
	u.Source = strings.ReplaceAll(u.Source, "TCounter", "tCOUnter")
	installUnit(t, e, u)
	hostOutput(t, e, "var c:=TCounter.Create(2); Print(Echo(c).Count);", "2")
}

func TestHostObjectContext(t *testing.T) {
	e := unitEngine(t)
	tr := &counterTrace{}
	installUnit(t, e, tr.unit())
	if err := e.RegisterFunction("AddAll", func(c CallContext, v *int64, values ...int64) error {
		for _, x := range values {
			*v += x
		}
		_, err := c.NewObject("TObject")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	hostOutput(t, e, "var v:=1; AddAll(v); AddAll(v,2,3); Print(v);", "6")
	if err := e.RegisterFunction("Construct", func(c CallContext, name string) (Object, error) {
		return c.NewObject(name)
	}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Missing", "TCounter"} {
		r, err := e.Eval("Construct('" + name + "');")
		if err == nil || r == nil || len(tr.seen) != 0 || strings.Contains(err.Error(), "panic") {
			t.Errorf("construct %s: %+v %v, trace %+v", name, r, err, tr)
		}
	}
}

func TestHostObjectNil(t *testing.T) {
	var zero Object
	if !zero.IsNil() || zero.Attach(nil, nil) == nil {
		t.Fatal("invalid zero object")
	}
	if _, err := zero.State(); err == nil {
		t.Fatal("read nil")
	}
	if _, err := zero.ClassName(); err == nil {
		t.Fatal("class of nil")
	}
	var call CallContext
	if _, err := call.NewObject("TObject"); err == nil {
		t.Fatal("zero context")
	}
}

// A borrowed handle can still be live when a Go host re-enters a
// second run synchronously. Reject it before the other script sees it.
func TestHostObjectLiveOwner(t *testing.T) {
	e := unitEngine(t)
	var foreign Object
	if err := e.RegisterFunction("Foreign", func() Object { return foreign }); err != nil {
		t.Fatal(err)
	}
	inner, err := e.Compile("Print(Foreign().ClassName);")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RegisterFunction("Cross", func(obj Object) (string, error) {
		foreign = obj
		r, err := e.Run(inner)
		if r == nil || r.Output != "" || err == nil || !strings.Contains(err.Error(), "execution") {
			return "", fmt.Errorf("inner run: %+v %v", r, err)
		}
		return obj.ClassName()
	}); err != nil {
		t.Fatal(err)
	}
	hostOutput(t, e, "var o:=TObject.Create; Print(Cross(o));", "TObject")
}

func TestHostObjectStaticClass(t *testing.T) {
	for _, checked := range []bool{true, false} {
		e := unitEngine(t, WithTypeCheck(checked))
		if err := e.RegisterFunction("MakeObject", func(c CallContext, name string) (Object, error) {
			return c.NewObject(name)
		}); err != nil {
			t.Fatal(err)
		}
		const classes = `type TService=class static end;
type TDerived=class(TService) end;
type TInstance=class end;`
		hostOutput(t, e, classes+" Print(MakeObject('TInstance').ClassName);", "TInstance")
		for _, name := range []string{"TService", "TDerived"} {
			r, err := e.Eval(classes + " Print(MakeObject('" + name + "').ClassName);")
			want := "cannot construct static class " + name
			if err == nil || !strings.Contains(err.Error(), want) || r == nil || r.Output != "" {
				t.Errorf("checked=%v %s: %+v %v", checked, name, r, err)
			}
			r, err = e.Eval(classes + " try MakeObject('" + name + "'); except on E:EHost do Print(E.Message); end;")
			if err != nil || r == nil || r.Output != want+" [line: 3, column: 31]" {
				t.Errorf("caught checked=%v %s: %+v %v", checked, name, r, err)
			}
		}
	}
}

func TestHostObjectResultType(t *testing.T) {
	e := unitEngine(t)
	if err := e.RegisterFunction("MakeBox", func(c CallContext) (TBox, error) {
		o, err := c.NewObject("TBox")
		return TBox{o}, err
	}); err != nil {
		t.Fatal(err)
	}
	const numbers = `type TBase=class
   N:Integer;
   property Number:Integer read N;
end;
type TBox=class(TBase)
private
   Secret:String;
public
   constructor Create; begin N:=42; end;
   function Twice:Integer; begin Result:=N*2; end;
end; `
	hostOutput(t, e, numbers+"var b:TBox:=MakeBox(); Print(b.N);", "42")
	noHostCompile(t, e, numbers+"Print(MakeBox().Secret);")
	t.Run("direct", func(t *testing.T) {
		hostOutput(t, e, numbers+"Print(MakeBox().Number); Print(MakeBox().Twice());", "4284")
	})
	t.Run("inferred", func(t *testing.T) {
		hostOutput(t, e, numbers+"var b:=MakeBox(); var a:TBase:=b; Print(b.N); Print(a.Number);", "4242")
	})
	t.Run("another program", func(t *testing.T) {
		const words = `type tBOX=class
   LabelText:String;
   constructor Create; begin LabelText:='new'; end;
end; `
		hostOutput(t, e, words+"Print(MakeBox().LabelText);", "new")
		noHostCompile(t, e, words+"Print(MakeBox().N);")
	})
}
