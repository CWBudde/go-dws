package hosttest

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestDelegateRetained(t *testing.T) {
	for _, name := range []string{"compact method delegate factory", "delegate calling factory", "delegate",
		"method delegate calling factory autofree", "method delegate calling factory manual free", "method delegate"} {
		t.Run(name, func(t *testing.T) {
			d := fixture(t, "DelegateLib/"+name)
			var trace fooLifetime
			e, err := delegateEngine(d, trace.bind)
			if err != nil {
				t.Fatal(err)
			}
			if row := execute(d, e); row.state != matched || trace.created != 2 || !trace.closed() {
				t.Fatalf("%+v, trace %+v", row, trace)
			}
		})
	}
}

const receiverSource = `type TReceiver=class
    Name:String;
    procedure Handle(sender:TObject);
    begin PrintLn(Name+':'+sender.ClassName); end;
    destructor Destroy; override;
    begin PrintLn('drop '+Name); end;
end;
procedure Install(f:TFoo; name:String);
begin
  var r:=TReceiver.Create;
  r.Name:=name;
  f.OnTest:=r.Handle;
end;
`

func TestDelegateRelease(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"replace and clear", receiverSource + `
var f:=TFoo.Create;
f.Test;
Install(f,'one');
f.Test;
Install(f,'two');
f.Test;
f.OnTest:=nil;
PrintLn(Assigned(f.OnTest));
f.Test;
f.Free;
PrintLn('end');`, "one:TFoo\ndrop one\ntwo:TFoo\ndrop two\nFalse\nend\n"},
		{"manual", receiverSource + `
var f:=TFoo.Create;
Install(f,'three'); f.Test; f.Free;
PrintLn('end');`, "three:TFoo\ndrop three\nend\n"},
		{"auto", receiverSource + `
var f:=TFoo.Create;
Install(f,'four'); f.Test;
PrintLn('end');`, "four:TFoo\nend\ndrop four\n"},
		{"self clear", `procedure Once(sender:TObject);
begin
 var f:=TFoo(sender);
 f.OnTest:=nil;
 f.Test;
 PrintLn('one');
end;
var f:=TFoo.Create;
f.OnTest:=Once; f.Test; f.Test;`, "one\n"},
		{"free during dispatch", `type TListener=class
  procedure Fire(sender:TObject);
  begin
    sender.Free;
    PrintLn(ClassName);
  end;
  destructor Destroy;override;begin PrintLn('drop');end;
end;
var x:=TListener.Create;
var f:=TFoo.Create;
f.OnTest:=x.Fire;
x:=nil;
f.Test;
PrintLn('end');`, "TListener\ndrop\nend\n"},
		{"handler failure", `type EEvent=class(Exception) end;
procedure Broken(sender:TObject);
begin raise EEvent.Create(sender.ClassName); end;
var f:=TFoo.Create;
f.OnTest:=Broken;
try f.Test; except on E:EEvent do PrintLn(E.Message); end;
f.Test; PrintLn(Assigned(f.OnTest));`, "TFoo\nFalse\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if row := runDelegate(driver{name: tc.name, source: tc.source, want: tc.want}); row.state != matched {
				t.Fatal(row)
			}
		})
	}
}

func TestDelegateSenderReleased(t *testing.T) {
	var trace fooLifetime
	e, err := delegateEngine(driver{}, trace.bind)
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Eval(receiverSource + "var f:=TFoo.Create; Install(f,'old'); f.Free; f.Test;")
	if err == nil || !strings.Contains(err.Error(), "destroyed") || r == nil || r.Output != "drop old\n" || trace.created != 1 || !trace.closed() {
		t.Fatalf("%+v %v", r, err)
	}
}

type delegateOwner struct {
	engine *dwscript.Engine
	first  dwscript.Object
	trace  fooLifetime
}

func newDelegateOwner(t *testing.T, join func() error) *delegateOwner {
	t.Helper()
	e, err := offline([]string{"Test.Delegate"})
	if err != nil {
		t.Fatal(err)
	}
	o := &delegateOwner{engine: e}
	u := delegateUnit(o.trace.bind)
	u.Bindings["CallEvent"] = func(cb notifyEvent, sender dwscript.Object) error {
		state, err := sender.State()
		if err != nil || state != &o.trace {
			return fmt.Errorf("wrong owner: %v", err)
		}
		if o.trace.created == 1 {
			o.first = sender
			if err := join(); err != nil {
				return err
			}
		}
		return cb(sender)
	}
	if err := e.RegisterUnit(u); err != nil {
		t.Fatal(err)
	}
	return o
}

func (o *delegateOwner) run(p *dwscript.Program, index int) error {
	r, err := o.engine.Run(p)
	want := fmt.Sprintf("program%d:TFoo\ndrop program%d\n", index, index)
	if err != nil || !r.Success || r.Output != want || !o.trace.closed() {
		return fmt.Errorf("program %d: %+v %v, trace %+v", index, r, err, o.trace)
	}
	return nil
}

func checkDenied(t *testing.T, p *dwscript.Program) {
	t.Helper()
	denied, err := offline(nil)
	if err != nil {
		t.Fatal(err)
	}
	var trace fooLifetime
	if err := denied.RegisterUnit(delegateUnit(trace.bind)); err != nil {
		t.Fatal(err)
	}
	if r, err := denied.Run(p); err == nil || r != nil || trace.created != 0 {
		t.Fatalf("missing grant: %+v %v", r, err)
	}
}

// Hold both runs in Go at the same time, once both managed fields have
// captured a receiver. Each program is reused serially across both engines.
func TestDelegateOwners(t *testing.T) {
	compiler, err := delegateEngine(driver{}, func(TFoo) error { return fmt.Errorf("used compiler binding") })
	if err != nil {
		t.Fatal(err)
	}
	var programs [2]*dwscript.Program
	var owners [2]*delegateOwner
	var joined atomic.Int32
	both := make(chan struct{})
	join := func() error {
		if joined.Add(1) == 2 {
			close(both)
		}
		select {
		case <-both:
			return nil
		case <-time.After(10 * time.Second):
			return fmt.Errorf("no concurrent delegate")
		}
	}
	for i := range programs {
		programs[i], err = compiler.Compile(receiverSource + fmt.Sprintf("var f:=TFoo.Create; Install(f,'program%d'); f.Test;", i))
		if err != nil {
			t.Fatal(err)
		}
		owners[i] = newDelegateOwner(t, join)
	}
	checkDenied(t, programs[0])
	done := make(chan error, 2)
	for i, owner := range owners {
		go func() { done <- owner.run(programs[i], i) }()
	}
	for range owners {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	if owners[0].first == owners[1].first {
		t.Fatal("shared sender")
	}
	for i, owner := range owners {
		checkReusedOwner(t, owner, programs, i)
	}
}

func checkReusedOwner(t *testing.T, o *delegateOwner, programs [2]*dwscript.Program, i int) {
	t.Helper()
	if _, err := o.first.State(); o.first.IsNil() || err == nil {
		t.Error("missing or live sender after run")
	}
	for _, j := range []int{1 - i, i} {
		if err := o.run(programs[j], j); err != nil {
			t.Fatal(err)
		}
	}
	if o.trace.created != 3 || o.trace.released != 3 {
		t.Fatalf("bad lifetime: %+v", o.trace)
	}
}
