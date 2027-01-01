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
