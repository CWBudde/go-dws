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
