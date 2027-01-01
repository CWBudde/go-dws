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

func checkRTTIOutput(t *testing.T, source, want string) {
	t.Helper()
	for _, strict := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithDWScriptCompatibility(strict),
			dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"System.RTTI"}}))
		if err != nil {
			t.Fatal(err)
		}
		if err = rtti.Register(e); err != nil {
			t.Fatal(err)
		}
		p, err := e.Compile(source)
		if err != nil {
			t.Fatalf("compatibility=%t: %v", strict, err)
		}
		for i := range 2 {
			out, err := e.Run(p)
			if err != nil || out == nil || !out.Success || out.Output != want {
				t.Fatalf("compatibility=%t run %d: got %+v, %v, want %q", strict, i+1, out, err, want)
			}
		}
	}
}

func TestRTTILaterDeclarations(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"empty first read", `var early:=RTTIRawAttributes;
type [TCustomAttribute] T=class published Value: Integer;end;
var late:=RTTIRawAttributes;
Print(Length(early)); Print(Length(late));`, "02"},
		{"retain earlier rows", `type TagAttribute=class(TCustomAttribute)
 constructor Create(s:String); begin Print(s);end;
 destructor Destroy;override;begin Print('-');end;
end;
type [Tag('A')] TA=class published Value: Integer=3;end;
var early:=RTTIRawAttributes;
var old:=RTTIPropertyAttribute(early[1].A);
type [Tag('B')] TB=class published Value: Integer=5;end;
var late:=RTTIRawAttributes;
Print(Length(early)); Print(Length(late));
if Length(late)=4 then begin
 Print(early[0].A=late[0].A); Print(old=late[2].A);
 Print(late[1].T=TypeOf(TB)); Print(late[3].T=TypeOf(TB));
end;
var a:=new TA; Print(old.Getter(a)); Print(Length(RTTIRawAttributes));`, "AB24TrueTrueTrueTrue34--"},
		{"failed extension", `type TagAttribute=class(TCustomAttribute)
 constructor Create; begin Print('+'); end;
 destructor Destroy;override;begin Print('-');end;
end;
type [Tag] TA=class published Value: Integer=2;end;
var first:=RTTIRawAttributes;
type BadAttribute=class(TCustomAttribute)
 constructor Create; begin raise Exception.Create('!');end;
end;
type [Tag][Bad] TB=class end;
for var i:=1 to 2 do begin
 try var next:=RTTIRawAttributes; Print(Length(next)); except on E:Exception do Print(E.Message);end;
end;
var a:=new TA; Print(RTTIPropertyAttribute(first[1].A).Getter(a));`, "++-!+-!2-"},
		{"partial member order", `type T=partial class published
    function Z:Integer; virtual; begin Result:=3; end;
end;
var first:=RTTIRawAttributes;
var z:=RTTIMethodAttribute(first[0].A);
type T=partial class published
    function A:Integer; virtual; begin Result:=5; end;
end;
var allRows:=RTTIRawAttributes;
Print(Length(allRows));
if Length(allRows)=2 then begin
 Print(z=allRows[1].A); Print(z.VMTIndex);
 Print(RTTIMethodAttribute(allRows[0].A).Name);
end;
var x:=new T; Print(z.Call(x,[]));`, "2True2A3"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkRTTIOutput(t, tc.source, tc.want)
		})
	}
}

func TestRTTIClassAliases(t *testing.T) {
	const source = `type TC=class
 published
   class function NameOfClass:String; begin Result:=Self.ClassName;end;
end;
type TA=TC;
var c:TClass:=TA;
Print(c.ClassName); Print(TypeOf(c).Name);
Print(TypeOf(TA)=TypeOf(TC));
var rows:=RTTIRawAttributes;
Print(RTTIMethodAttribute(rows[0].A).Call(TA,[]));`
	checkRTTIOutput(t, source, "TCTCTrueTC")
}

func TestRTTIMetaclassArguments(t *testing.T) {
	const source = `type T=class
 published
   procedure Accept(c:TClass); begin Print(c.ClassName);end;
   Value:TClass;
end;
type TBase=class end;
type TSub=class(TBase);
type TRef=class of TBase;
type TContainer=class published Item:TRef;end;
var x:=new T;
x.Accept(T);
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
var p:=RTTIPropertyAttribute(rows[1].A);
m.Call(x,[T]); p.Setter(x,TSub); Print(x.Value.ClassName);
p.Setter(x,nil); Print(x.Value=nil);
var q:=RTTIPropertyAttribute(rows[2].A);
var y:=new TContainer; q.Setter(y,TSub);
try q.Setter(y,T); except on E:Exception do Print('rejected'); end;
Print(y.Item.ClassName);`
	checkRTTIOutput(t, source, "TTTSubTruerejectedTSub")
}

func TestRTTIBoundEvent(t *testing.T) {
	const source = `type TEvent=procedure(n:Integer) of object;
type T=class
 private
   F:TEvent;
 published
   property Change:TEvent read F write F;
end;
type TTarget=class(IInterface)
   procedure Hit(n:Integer); begin Print(n); end;
   procedure Bad(s:String); begin Print('unexpected'); end;
   destructor Destroy;override;begin Print('-');end;
end;
procedure FreeHandler(n:Integer); begin Print('unbound'); end;
var x:=new T;
var y:=new TTarget;
x.Change:=@y.Hit; x.Change(1);
var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
p.Setter(x,Variant(@y.Hit));
try p.Setter(x,Variant(@FreeHandler)); except on E:Exception do Print('free'); end;
try p.Setter(x,Variant(@y.Bad)); except on E:Exception do Print('wrong'); end;
y:=nil;
x.Change(2);
p.Setter(x,nil); Print(Assigned(x.Change));`
	checkRTTIOutput(t, source, "1freewrong2-False")
}

func TestRTTIForwardAttributes(t *testing.T) {
	const source = `type MarkerAttribute=class(TCustomAttribute)
 constructor Create(s:String); begin Print(s);end;
end;
type [Marker('A')] T=class;
type [Marker('B')] TOther=class end;
type [Marker('C')] T=class published Value: Integer; end;
var rows:=RTTIRawAttributes;
Print(Length(rows));
for var i:=Low(rows) to High(rows) do Print(rows[i].T.Name);`
	checkRTTIOutput(t, source, "ABC4TTOtherTT")
}

func TestRTTIVariantArguments(t *testing.T) {
	const source = `type T=class published
 procedure Accept(n:Integer); begin Print(n+1);end;
 Value:String;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
var p:=RTTIPropertyAttribute(rows[1].A);
var text:Variant:='42'; var number:Variant:=12;
x.Accept(text); m.Call(x,[text]);
x.Value:=number; Print(x.Value+'!');
p.Setter(x,number); Print(x.Value+'!');
text:='invalid';
try m.Call(x,[text]); except on E:Exception do Print('rejected'); end;`
	checkRTTIOutput(t, source, "434312!12!rejected")
}
