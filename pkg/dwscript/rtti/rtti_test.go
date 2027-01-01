package rtti_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/rtti"
)

func engine(t *testing.T, install bool, grants ...string) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: grants}))
	if err != nil {
		t.Fatal(err)
	}
	if install {
		if err = rtti.Register(e); err != nil {
			t.Fatal(err)
		}
	}
	return e
}

func TestExecutionOwnsRTTI(t *testing.T) {
	compiler := engine(t, true)
	const source = `type MarkerAttribute=class(TCustomAttribute)
 Count: Integer;
 constructor Create; begin Print('+'); end;
 destructor Destroy; override; begin Print('-'); end;
end;
type [Marker] T=class end;
var a:=RTTIRawAttributes;
var obj:=MarkerAttribute(a[0].A);
Inc(obj.Count);
Print(obj.Count); Print(a[0].T.Name);`
	p, err := compiler.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, denied := range []*dwscript.Engine{compiler, engine(t, false, "System.RTTI")} {
		if out, err := denied.Run(p); err == nil || !strings.Contains(err.Error(), "System.RTTI") || out != nil {
			t.Errorf("without grant or installation: %+v, %v", out, err)
		}
	}
	allowed := engine(t, true, "sYsTem.rtti")
	for range 2 {
		if out, err := allowed.Run(p); err != nil || !out.Success || out.Output != "+1T-" {
			t.Fatalf("reused program: %+v, %v", out, err)
		}
	}
	// Concurrent runs use separate Programs, as required by the embedding API.
	var group sync.WaitGroup
	for range 8 {
		p, err := compiler.Compile(source)
		if err != nil {
			t.Fatal(err)
		}
		group.Add(1)
		go func() {
			defer group.Done()
			if out, err := allowed.Run(p); err != nil || !out.Success || out.Output != "+1T-" {
				t.Errorf("run: %+v, %v", out, err)
			}
		}()
	}
	group.Wait()
}

func TestRTTIIdentityIsReadOnly(t *testing.T) {
	e := engine(t, true, "System.RTTI")
	for _, statement := range []string{"id.Name:='other';", "id.FID:=0;", "row.A:=nil;", "row.T:=id;", "Print(BuildAttributes);"} {
		if _, err := e.Compile(`type [TCustomAttribute] TC=class end;
var id:=TypeOf(TC); var rows:=RTTIRawAttributes; var row:=rows[0];` + statement); err == nil {
			t.Errorf("accepted %s", statement)
		}
	}
	plain := engine(t, false, "System.RTTI")
	if _, err := plain.Compile("type TRTTITypeInfo = record FID: Integer; end; var a,b: TRTTITypeInfo; Print(a=b);"); err == nil {
		t.Fatal("ordinary record unexpectedly comparable")
	}
	if out, err := plain.Eval("type T=class end; Print(TypeOf(T));"); err != nil || out.Output != "T" {
		t.Fatalf("ordinary TypeOf: %+v, %v", out, err)
	}
}

type THost struct{ dwscript.Object }

func TestRTTIExcludesHostObjects(t *testing.T) {
	for _, installed := range []bool{false, true} {
		e := engine(t, installed, "Host", "System.RTTI")
		var released int
		if err := e.RegisterUnit(dwscript.HostUnit{
			Name: "Host", Implicit: true, Source: `unit Host;
interface
type [TCustomAttribute] THost=class published Value: Integer; end;
procedure AttachState(h: THost); external;
implementation end.`,
			Bindings: map[string]any{"AttachState": func(h THost) error {
				return h.Attach("opaque", func() { released++ })
			}},
		}); err != nil {
			t.Fatal(err)
		}
		const use = `var h:=new THost; AttachState(h); Print(h.ClassName);`
		if out, err := e.Eval(use); err != nil || out.Output != "THost" || released != 1 {
			t.Fatalf("host control: %+v, %v, released %d", out, err, released)
		}
		p, err := e.Compile(use + ` var attrs:=RTTIRawAttributes; Print(Length(attrs));`)
		if !installed {
			if err == nil || !strings.Contains(err.Error(), "RTTIRawAttributes") {
				t.Errorf("disabled reflection: %v", err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if out, err := e.Run(p); err != nil || out.Output != "THost0" || released != 2 {
			t.Errorf("reflected host: %+v, %v, released %d", out, err, released)
		}
	}
}

func TestRTTIConstructorReentry(t *testing.T) {
	e := engine(t, true, "System.RTTI")
	r, err := e.Eval(`type LoopAttribute=class(TCustomAttribute)
 constructor Create; begin var a:=RTTIRawAttributes; Print(Length(a)); end;
end;
type [Loop] T=class end;
try var attrs:=RTTIRawAttributes; except on E:Exception do Print(E.Message); end;`)
	if err != nil || r.Output != "Recursive attribute construction" {
		t.Fatalf("got %+v, %v", r, err)
	}
}

func TestTypeNameMethodAssignment(t *testing.T) {
	// The same storage rule applies to RTTI and ordinary record methods.
	e := engine(t, false)
	const control = `type R=record
    Text:String;
    function Name:String;
end;
function R.Name:String; begin Result:=Text; end;
var x:R;
x.Text:='a'; Print(x.Name());`
	if out, err := e.Eval(control); err != nil || out.Output != "a" {
		t.Fatalf("field write: %+v, %v", out, err)
	}
	if _, err := e.Compile(control + "x.Name:='b';"); err == nil || !strings.Contains(err.Error(), "Cannot assign a value to the left-side argument") {
		t.Errorf("method write: %v", err)
	}
}

func TestRTTIEventOwnershipAcrossRuns(t *testing.T) {
	const source = `type TEvent=procedure(n:Integer);
type TSource=class
 private
   F:TEvent;
 published
   property Change:TEvent read F write F;
end;
type TTarget=class(IInterface)
   Count:Integer;
   procedure Hit(n:Integer); begin Count+=n; Print(Count); end;
   procedure Wrong(s:String); begin Print('unexpected'); end;
   destructor Destroy;override;begin Print('-'+IntToStr(Count));end;
end;
var x:=new TSource;
var rows:=RTTIRawAttributes;
var enable:=RTTIPropertyAttribute(rows[0].A);
var a:=new TTarget;
enable.Setter(x,Variant(@a.Hit));
a:=nil;
x.Change(2);
var bad:=new TTarget;
try enable.Setter(x,Variant(@bad.Wrong)); except on E:Exception do Print('rejected'); end;
bad:=nil;
x.Change(3);
enable.Setter(x,enable.Getter(x));
x.Change(4);
Print('end');`
	compiler := engine(t, true)
	p, err := compiler.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	for _, run := range []*dwscript.Engine{engine(t, true, "System.RTTI"), engine(t, true, "System.RTTI")} {
		if result, err := compiler.Run(p); err == nil || result != nil || !strings.Contains(err.Error(), "System.RTTI") {
			t.Fatalf("unprivileged run: %+v, %v", result, err)
		}
		out, err := run.Run(p)
		if err != nil || out.Output != "2rejected-059end-9" {
			t.Fatalf("got %+v, %v", out, err)
		}
	}
}
