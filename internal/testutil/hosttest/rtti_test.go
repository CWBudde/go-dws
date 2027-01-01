package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/rtti"
)

func runRTTI(d driver) result {
	e, err := offline([]string{"System.RTTI"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := rtti.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func requireRTTI(t *testing.T, d driver) {
	t.Helper()
	if got := runRTTI(d); got.state != matched {
		t.Fatalf("%s: %s", got.state, got.detail)
	}
}

func TestRTTIAttributes(t *testing.T) {
	t.Run("control", func(t *testing.T) { requireRTTI(t, driver{source: "Print(TypeOf(42));", want: "Integer"}) })
	t.Run("class_attribs", func(t *testing.T) {
		d := fixture(t, "FunctionsRTTI/class_attribs")
		if d.want != "MyAttribute\nTCustomAttribute\nMyAttribute\n" {
			t.Fatalf("class_attribs expectation changed: %q", d.want)
		}
		requireRTTI(t, d)
	})
	for _, tc := range []struct{ name, source, want string }{
		{"type info method", `type TA=class end;
var x:TClass;
var empty: TRTTITypeInfo;
Print(TypeOf(TA).Name()); Print('|'); Print(TypeOf(x).Name);
Print(TypeOf(x)=empty); Print(TypeOf(TA)<>empty);`, "TA|TrueTrue"},
		{"identity", `type TA=class end; type TB=class(TA);
var cls:TClass:=TB;
PrintLn(TypeOf(cls).Name); PrintLn(TypeOf(cls)=TypeOf(TB));
PrintLn(TypeOf(TA)<>TypeOf(TB)); PrintLn(TypeOf(cls.ClassParent)=TypeOf(TA));
Print(Length(RTTIRawAttributes));`, "TB\nTrue\nTrue\nTrue\n0"},
		{"overloads and ownership", `type MarkAttribute = class(TCustomAttribute)
  Value: String;
  constructor Create(n: Integer); overload; begin Value:='I'+IntToStr(n); Print('+'); end;
  constructor Create(s: String); overload; begin Value:='S'+s; Print('+'); end;
  destructor Destroy; override; begin Print('-'); end;
end;
type [Mark(1)][MarkAttribute('two')] TA=class end;
Print('before');
var a:=RTTIRawAttributes;
var b:=RTTIRawAttributes;
PrintLn(Length(a)); PrintLn(a[0].T.Name);
PrintLn(MarkAttribute(a[0].A).Value); PrintLn(MarkAttribute(a[1].A).Value);
PrintLn(a[0].A=b[0].A); PrintLn(a[0].A<>a[1].A);
a.Clear;
PrintLn(Length(RTTIRawAttributes));
Print('after');`, "before++2\nTA\nI1\nStwo\nTrue\nTrue\n2\nafter--"},
		{"lazy", `type MarkAttribute=class(TCustomAttribute)
 constructor Create; begin Print('unexpected'); end; end;
type [Mark] T=class end;
Print(TypeOf(T).Name);`, "T"},
		{"constructor exception", `type GoodAttribute=class(TCustomAttribute)
 constructor Create; begin Print('+'); end;
 destructor Destroy; override; begin Print('-'); end;
end;
type BadAttribute=class(TCustomAttribute)
 constructor Create; begin raise Exception.Create('bad'); end;
end;
type [Good][Bad] T=class end;
for var i:=1 to 2 do begin
 try
   var attrs:=RTTIRawAttributes;
   Print(Length(attrs));
 except on E:Exception do Print(E.Message); end;
end;
Print('done');`, "+-bad+-baddone"},
	} {
		t.Run(tc.name, func(t *testing.T) { requireRTTI(t, driver{source: tc.source, want: tc.want}) })
	}
}

func TestRTTIProperties(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		requireRTTI(t, driver{source: `type T=class published Value: Integer=1; end;
var x:=new T; Inc(x.Value); Print(x.Value);`, want: "2"})
	})
	for _, name := range []string{"field_enum", "property_enum"} {
		t.Run(name, func(t *testing.T) { requireRTTI(t, fixture(t, "FunctionsRTTI/"+name)) })
	}
	for _, tc := range []struct{ name, source, want string }{
		{"declarations", `type T=class
 private
    F:Integer;
 protected
    Hidden:String;
 public
    Ignored:Boolean;
    property PublicProp:Integer read F;
 published
    Zed:Integer;
    property WriteOnly:Integer write F;
    property ReadOnly:Integer read F;
    Alpha, Beta: String;
 public
    Last: Float;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
for var i:=Low(rows) to High(rows) do begin
 var prop:=RTTIPropertyAttribute(rows[i].A);
 PrintLn(prop.Name()+': '+prop.Typ().Name+' '+IntToStr(prop.Capabilities()));
 if prop.Capabilities=RTTIPropertyAttribute.capWriteable then prop.Setter(x,123);
end;
Print(x.ReadOnly); Print(RTTIPropertyAttribute.capReadable);`,
			"Alpha: String 3\nBeta: String 3\nReadOnly: Integer 1\nWriteOnly: Integer 2\nZed: Integer 3\n1231"},
		{"targets", `type T=class published Value:Integer=7; end;
type Unrelated=class public Value: Integer=33; end;
var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
var x:=new T;
var y:=new Unrelated;
try p.Setter(y, 4); except on E:Exception do Print('wrong'); end;
try Print(p.Getter(nil)); except on E:Exception do Print('nil'); end;
try p.Setter(x,'invalid'); except on E:Exception do Print('type'); end;
try var fake:=new RTTIPropertyAttribute; fake.Setter(x,0); except on E:Exception do Print('fake'); end;
Print(x.Value); Print(y.Value);`, "wrongniltypefake733"},
		{"access", `type T=class
 private Field: Integer=8;
 published
    property Input: Integer write Field;
    property Output: Integer read Field;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var w:=RTTIPropertyAttribute(rows[0].A);
var r:=RTTIPropertyAttribute(rows[1].A);
try Print(w.Getter(x)); except on E: Exception do Print('no read'); end;
try r.Setter(x, -1); except on E: Exception do Print('no write'); end;
Print(r.Getter(x)); w.Setter(x,9); Print(x.Output);`, "no readno write89"},
		{"index directive and alias", `type T=class
 private
    F:Integer;
    function GetAt(k:Integer):Integer; begin Result:=F*k; end;
    procedure SetAt(k,v:Integer); begin F:=v div k; end;
 published
    property Double: Integer index 2 read GetAt write SetAt;
    property Plain: Integer read F write F;
    property Other: Integer read Plain write Plain;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
var q:=RTTIPropertyAttribute(rows[1].A);
p.Setter(x,7); Print(p.Getter(x)); Print(q.Getter(x)); q.Setter(x,7); Print(x.Double);`, "6314"},
		{"mixed data", `type [TCustomAttribute] T=class
 published
    property Counter:Integer;
end;
type [TCustomAttribute] U=class published Item: T; end;
var a:=RTTIRawAttributes;
for var i:=Low(a) to High(a) do begin
 Print(a[i].T.Name);
 if a[i].A is RTTIPropertyAttribute then Print(RTTIPropertyAttribute(a[i].A).Name);
end;`, "TUTCounterUItem"},
		{"shadowed fields", `type TBase=class published Value: Integer=1; end;
type TChild=class(TBase) public Value: Integer=2; end;
var x:=new TChild;
var base:TBase:=x;
var rows:=RTTIRawAttributes;
Print(Length(rows));
var p:=RTTIPropertyAttribute(rows[0].A);
Print(p.Getter(x)); p.Setter(x,7);
Print(base.Value); Print(x.Value);`, "1172"},
		{"accessor dispatch", `type TBase=class
 protected
   function GetIt:Integer; virtual; begin Result:=1; end;
   procedure PutIt(v:Integer); virtual; begin Print('base'); end;
   function GetV:Integer; virtual; begin Result:=2; end;
   procedure PutV(v:Integer); virtual; begin Print('virt'); end;
 published
   property A:Integer read GetIt write PutIt;
   property B:Integer read GetV write PutV;
end;
type TChild=class(TBase)
 public
   function GetIt:Integer; reintroduce; begin Result:=3; end;
   procedure PutIt(v:Integer); reintroduce; begin Print('hidden'); end;
   function GetV:Integer; override; begin Result:=4; end;
   procedure PutV(v:Integer); override; begin Print('override'); end;
end;
var x:=new TChild;
var base:TBase:=x;
Print(base.A); base.A:=1; Print(base.B); base.B:=2;
var rows:=RTTIRawAttributes;
for var i:=Low(rows) to High(rows) do begin
 var p:=RTTIPropertyAttribute(rows[i].A);
 Print(p.Getter(x)); p.Setter(x,5);
end;`, "1base4override1base4override"},
		{"auto property and class field", `type TBase=class end;
type TSub=class(TBase);
type T=class published
 Child:TBase;
 property Count: Float;
end;
var rows:=RTTIRawAttributes;
Print(Length(rows));
var p:=RTTIPropertyAttribute(rows[0].A);
Print(p.Typ=TypeOf(TBase));
var x:=new T; var child:=new TSub;
p.Setter(x,child); Print(x.Child=child);
p.Setter(x,nil); Print(x.Child=nil);
var q:=RTTIPropertyAttribute(rows[1].A);
q.Setter(x,3); Print(x.Count=3.0);`, "2TrueTrueTrueTrue"},
		{"accessor exception", `type T=class
 private
    function ReadValue:Integer; begin raise Exception.Create('read!'); end;
    procedure WriteValue(i:Integer); begin raise Exception.Create('write!'); end;
 published
    property Value:Integer read ReadValue write WriteValue;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
try Print(p.Getter(x)); except on E:Exception do Print(E.Message); end;
try p.Setter(x,2); except on E:Exception do Print(E.Message); end;`, "read!write!"},
	} {
		t.Run(tc.name, func(t *testing.T) { requireRTTI(t, driver{source: tc.source, want: tc.want}) })
	}
}

func TestRTTIMethods(t *testing.T) {
	t.Run("control", func(t *testing.T) {
		requireRTTI(t, driver{source: `type T=class published
 function Times(n:Integer):Integer; begin Result:=n*2;end; end;
var x:=new T; Print(x.Times(3));`, want: "6"})
	})
	for _, name := range []string{"method_enum", "method_call"} {
		t.Run(name, func(t *testing.T) { requireRTTI(t, fixture(t, "FunctionsRTTI/"+name)) })
	}
	for _, tc := range []struct{ name, source, want string }{
		{"same arity overloads", `type TBase=class
 protected
   procedure Internal; virtual; begin end;
 published
   function Pick(n:Integer):Integer; overload; virtual; begin Result:=n+1;end;
   function Pick(s:String):String; overload; virtual; begin Result:=s+'!';end;
end;
type TChild=class(TBase)
 public
   function Pick(n:Integer):Integer; override; begin Result:=n*2;end;
end;
var x:=new TChild;
var rows:=RTTIRawAttributes;
Print(Length(rows));
for var i:=Low(rows) to High(rows) do begin
 var m:=RTTIMethodAttribute(rows[i].A);
 Print(m.Name()); Print(m.VMTIndex()); Print(m.Info() and m.infoOverload);
 if m.Typ().Name='Integer' then Print(m.Call(x,[4]))
 else Print(m.Call(x,['hi']));
end;`, "2Pick2168Pick316hi!"},
		{"typed arguments", `type T=class
 published
   function Add(x:Float; y:Integer):Float; begin Print('+'); Result:=x+y; end;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
Print(m.Call(x,[2,3])=5.0);
try m.Call(x,[1]); except on E:Exception do Print('few'); end;
try m.Call(x,[1,2,3]); except on E:Exception do Print('many'); end;
try m.Call(x,['bad',3]); except on E:Exception do Print('type'); end;
try m.Call(nil,[1,2]); except on E:Exception do Print('nil'); end;
try m.Call(new TObject,[1,2]); except on E:Exception do Print('wrong'); end;
Print(m.Call(x,[1.5,2])=3.5);`, "+Truefewmanytypenilwrong+True"},
		{"instance storage and var parameter", `type T=class published
 function Echo(other:T):T; begin Result:=other;end;
 procedure Mutate(var n:Integer); begin n:=2; Print('called');end;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var echo:=RTTIMethodAttribute(rows[0].A);
var change:=RTTIMethodAttribute(rows[1].A);
Print(echo.Typ=TypeOf(T));
Print(echo.Call(x,[x])=x);
var n:=1;
try change.Call(x,[n]); except on E:Exception do Print('var'); end;
Print(n);
try var fake:=new RTTIMethodAttribute; fake.Call(x,[]); except on E:Exception do Print('fake');end;`, "TrueTruevar1fake"},
		{"declared defaults and casing", `type T=class published
 function Scale(n: Integer = 5): Integer;
end;
function T.scale(n: Integer): Integer; begin Result:=n*2;end;
var x:=new T;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
Print(m.Name); Print(m.Call(x,[])); Print(m.Call(x,[6]));`, "Scale1012"},
		{"typed cast", `type T=class published
 Value:Integer=9;
 function Get(other:T):Integer; begin Result:=other.Value; end;
end;
var x:TObject:=new T;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
var p:=RTTIPropertyAttribute(rows[1].A);
Print(p.Getter(T(x))); p.Setter(T(x),7);
Print(m.Call(T(x),[T(x)]));`, "97"},
		{"partial class", `type T=partial class
 published
   procedure Zed; virtual; begin Print('z');end;
end;
type T=partial class
 published
   procedure Alpha; virtual; begin Print('a');end;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
for var i:=Low(rows) to High(rows) do begin
 var m:=RTTIMethodAttribute(rows[i].A); Print(m.VMTIndex); m.Call(x,[]);
end;`, "1a2z"},
		{"static and external body", `type T=class published
   class function Run(i:Integer):Integer; static;
end;
class function T.Run(i:Integer):Integer; begin Result:=i*3; end;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
Print(m.Name); Print(m.VMTIndex); Print(m.Info); Print(m.Call(nil,[7]));`, "Run-11321"},
		{"exception", `type T=class published
   function Fail:Integer; begin raise Exception.Create('script failure'); end;
end;
var x:=new T;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
try Print(m.Call(x,[])); except on E:Exception do Print(E.Message); end;
Print('done');`, "script failuredone"},
		{"abstract class method", `type T=class published
   class function LabelText:String; virtual; abstract;
end;
type TSub=class(T)
 public
   class function LabelText:String; override; begin Result:='sub';end;
end;
var rows:=RTTIRawAttributes;
var m:=RTTIMethodAttribute(rows[0].A);
try m.Call(T,[]); except on E:Exception do Print(Pos('abstract',E.Message)>0); end;
Print(m.Call(TSub,[]));`, "Truesub"},
	} {
		t.Run(tc.name, func(t *testing.T) { requireRTTI(t, driver{source: tc.source, want: tc.want}) })
	}
}

func TestRTTIEvents(t *testing.T) {
	const event = `type TEvent=procedure(i:Integer);
type T=class
 private
   F:TEvent;
 published
   property Event:TEvent read F write F;
end;
procedure Good(i:Integer); begin Print(i); end;
var x:=new T;
x.Event:=Good;
`
	t.Run("control", func(t *testing.T) {
		requireRTTI(t, driver{source: event + "x.Event(1); x.Event:=nil; Print(Assigned(x.Event));", want: "1False"})
	})
	t.Run("property_event", func(t *testing.T) {
		d := fixture(t, "FunctionsRTTI/property_event")
		if d.want != "1\n4\n" {
			t.Fatalf("property_event expectation changed: %q", d.want)
		}
		requireRTTI(t, d)
	})
	const prop = `var rows:=RTTIRawAttributes;
var p:=RTTIPropertyAttribute(rows[0].A);
`
	for _, tc := range []struct{ name, source, want string }{
		{"nil", event + prop + `x.Event(1);
p.Setter(x,nil); Print(Assigned(x.Event));
p.Setter(x,Variant(@Good)); x.Event(2);
p.Setter(x,Variant(nil)); Print(Assigned(x.Event));`, "1False2False"},
		{"wrong signatures", event + prop + `procedure WrongText(s:String); begin Print('bad');end;
procedure WrongCount; begin Print('bad');end;
procedure WrongVar(var i:Integer); begin Inc(i);end;
function WrongResult(i:Integer):Integer; begin Result:=i;end;
try p.Setter(x,Variant(@WrongText)); except on E:Exception do Print('text');end;
try p.Setter(x,Variant(@WrongCount)); except on E:Exception do Print('count');end;
try p.Setter(x,Variant(@WrongVar)); except on E:Exception do Print('var');end;
try p.Setter(x,Variant(@WrongResult)); except on E:Exception do Print('result');end;
try p.Setter(x,42); except on E:Exception do Print('value');end;
x.Event(9);`, "textcountvarresultvalue9"},
		{"receiver ownership", event + prop + `type ITarget=interface procedure Run(i:Integer); end;
type TTarget=class(ITarget)
 ID:String;
 procedure Run(i:Integer); begin Print(ID); Print(i);end;
 destructor Destroy; override; begin Print('-'+ID);end;
end;
var a:=new TTarget; a.ID:='a';
var b:=new TTarget; b.ID:='b';
x.Event:=@a.Run; a:=nil; x.Event(1);
p.Setter(x,Variant(@b.Run)); b:=nil;
Print('live'); x.Event(2);
p.Setter(x,nil); Print('done');`, "a1-aliveb2-bdone"},
		{"computed setter", `type TEvent=procedure(i:Integer);
type T=class
 private
   F:TEvent;
   procedure Install(h:TEvent); begin Print('+'); F:=h;end;
 published
   property Event:TEvent read F write Install;
end;
procedure Good(i:Integer); begin Print(i);end;
procedure Bad; begin Print('bad'); end;
var x:=new T;
` + prop + `p.Setter(x,Variant(@Good)); x.Event(1);
try p.Setter(x,Variant(@Bad)); except on E:Exception do Print('bad type'); end;
x.Event(2); p.Setter(x,nil); Print(Assigned(x.Event));`, "+1bad type2+False"},
	} {
		t.Run(tc.name, func(t *testing.T) { requireRTTI(t, driver{source: tc.source, want: tc.want}) })
	}
}
