package dwscript_test

import (
	"bytes"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestStaticOperatorSelection(t *testing.T) {
	const objects = `
 type TBase = class end;
 type TDerived = class(TBase) end;
 var arg: TBase := TDerived.Create;
 `
	const global = objects + `
 function Add1(a: TBase; b: Integer): String; overload; begin Result := 'base' end;
 function Add2(a: TDerived; b: Integer): String; overload; begin Result := 'derived' end;
 operator + (TBase, Integer): String uses Add1;
 operator + (TDerived, Integer): String uses Add2;
 PrintLn(arg + 2);
 PrintLn(TDerived.Create + 2);
 `
	for _, tc := range []struct {
		name, source, want string
		unchecked          bool
	}{
		{"global", global, "base\nderived\n", false},
		{"unchecked global", global, "derived\nderived\n", true},
		{"helper", objects + `
 type R = record n: Integer; end;
 type H = helper for R
   function Add(x: TBase): String; overload; begin Result := 'base' end;
   function Add(x: TDerived): String; overload; begin Result := 'derived' end;
 end;
 operator + (R, TBase): String uses H.Add;
 operator + (R, TDerived): String uses H.Add;
 var r1: R;
 PrintLn(r1 + arg);
 PrintLn(r1 + TDerived.Create);
 `, "base\nderived\n", false},
		{"class", `
 type TBase = class
   function AddBase(i: Integer): String; begin Result := 'base' end;
   class operator + (TBase, Integer): String uses AddBase;
 end;
 type TDerived = class(TBase)
   function AddDerived(i: Integer): String; begin Result := 'derived' end;
   class operator + (TDerived, Integer): String uses AddDerived;
 end;
 var arg: TBase := TDerived.Create;
 PrintLn(arg + 2);
 PrintLn(TDerived.Create + 2);
 `, "base\nderived\n", false},
		{"virtual method dispatch after class operator selection", `
 type TBase = class
   function Add(i: Integer): String; overload; virtual; begin Result := 'base' end;
   function Add(s: String): String; overload; begin Result := 'string' end;
   class operator + (TBase, Integer): String uses Add;
 end;
 type TDerived = class(TBase)
   function Add(i: Integer): String; overload; override; begin Result := 'override' end;
   function AddDerived(i: Integer): String; begin Result := 'derived' end;
   class operator + (TDerived, Integer): String uses AddDerived;
 end;
 var arg: TBase := TDerived.Create;
 PrintLn(arg + 2);
 PrintLn(TDerived.Create + 2);
 `, "override\nderived\n", false},
		{"unary", objects + `
 function Neg1(a: TBase): String; overload; begin Result := 'base' end;
 function Neg2(a: TDerived): String; overload; begin Result := 'derived' end;
 operator - (TBase): String uses Neg1;
 operator - (TDerived): String uses Neg2;
 PrintLn(-arg);
 PrintLn(-TDerived.Create);
 `, "base\nderived\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine, err := dwscript.New(dwscript.WithTypeCheck(!tc.unchecked), dwscript.WithOutput(&bytes.Buffer{}))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Eval(tc.source)
			if err != nil {
				t.Fatal(err)
			}
			if result.Output != tc.want {
				t.Errorf("got %q, want %q", result.Output, tc.want)
			}
		})
	}
}

func TestUnitOperatorScope(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"Ops"}}))
	if err != nil {
		t.Fatal(err)
	}
	err = e.RegisterUnit(dwscript.HostUnit{Name: "Ops", Source: `unit Ops;
 interface
 type R = record v: Integer; end;
 function Sum(a,b:R):Integer;
 operator + (R,R):Integer uses Sum;
 function Local:Integer;
 implementation
 function Sum(a,b:R):Integer; begin Result:=a.v+b.v end;
 function PrivateOp(a,b:Integer):Integer; begin Result:=45 end;
 operator - (Integer,Integer):Integer uses PrivateOp;
 type H=helper for Integer
    function Mul(b:Integer):Integer; begin Result:=Self+b end;
 end;
 operator * (Integer,Integer):Integer uses H.Mul;
 function Local:Integer; begin Result:=(5-1)*2 end;
 end.`})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"public", `uses Ops; var a:R; a.v:=3; PrintLn(a+a);`, "6\n"},
		{"private", `uses Ops; PrintLn(Local()); PrintLn(5-1); PrintLn(3*2);`, "47\n4\n6\n"},
		{"shadow", `uses Ops; function OverrideOp(a,b:R):Integer; begin Result:=7 end; operator + (R,R): Integer uses OverrideOp; var c:R; PrintLn(c+c);`, "7\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := e.Eval(tc.source)
			if err != nil || r.Output != tc.want {
				t.Fatalf("got %+v, %v, want %q", r, err, tc.want)
			}
		})
	}
}

func TestFloatRecordSlot(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	r, err := e.Eval(`type R=record n:Float end; const c:R=(n:3); var a:=c; a.n:=4; PrintLn(c.n.ToString(2)); PrintLn(a.n.ToString(2));`)
	if err != nil || r.Output != "3.00\n4.00\n" {
		t.Fatalf("%+v, %v", r, err)
	}
}

func TestOperatorRoutineOverload(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	const overloads = `type R=record n:Integer end;
 function Scale(v:R; f:Float):String; overload; begin Result:='right' end;
 function Scale(f:Float; v:R):String; overload; begin Result:='left' end;`
	r, err := e.Eval(overloads + `
 operator * (R,Float):String uses Scale;
 operator * (Float,R):String uses Scale;
 var v:R; PrintLn(v*2.0); PrintLn(3.0*v);`)
	if err != nil || r.Output != "right\nleft\n" {
		t.Fatalf("got %+v, %v", r, err)
	}
	for _, decl := range []string{"operator * (Integer,R):String uses Scale;", "operator * (R,Float):Integer uses Scale;", "operator * (R,R):String uses Scale;"} {
		if _, err := e.Compile(overloads + decl); err == nil {
			t.Errorf("accepted incompatible overload %s", decl)
		}
	}
}
