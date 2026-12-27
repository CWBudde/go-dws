package lower_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLower_MemberFixtures(t *testing.T) {
	for _, name := range []string{"func_ptr_symbol_field", "property_sub_default"} {
		t.Run(name, func(t *testing.T) { runRuntimeFixture(t, name) })
	}
	// The strict lifetime checks diagnose access to a destroyed object.
	// The upstream JavaScript profile omits these checks.
	t.Run("destroy", func(t *testing.T) { runRuntimeFixture(t, "destroy") })
	t.Run("func_ptr_field_no_param", func(t *testing.T) {
		src, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "SimpleScripts", "func_ptr_field_no_param.pas"))
		if err != nil {
			t.Fatal(err)
		}
		// The fixture also contains pedantic diagnostics. Check the execution result here.
		runUnitJS(t, checked(t, string(src)), "passed\n", "")
	})
}

func TestLower_ExplicitDestructor(t *testing.T) {
	r := checked(t, `type TBase = class
  destructor Destroy; override; begin PrintLn('base') end;
end;
type TChild = class(TBase)
  destructor Destroy; override; begin PrintLn('child'); inherited end;
end;
var item: TBase := new TChild;
item.Destroy;
item := nil;`)
	runUnitJS(t, r, "child\nbase\n", "")
}

func TestLower_PropertyExecution(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"inherited", `type TBase=class Field:Integer=2; property P:Integer read (Field*3) write (Field:=Value div 3); end;
 type TChild=class(TBase) end;var c:=new TChild; Print(c.P); c.P:=9; Print(c.Field);`, "63"},
		{"record", `type R=record n:Integer=1; procedure IncN; begin Inc(n); end; property Prop:Integer read (n*2) write (n:=Value div 2); end;
 var a:R; a.IncN; var b:=a; b.Prop:=12; Print(a.Prop); Print(b.n);`, "46"},
		{"indexed", `type T=class F:array[1..3] of Integer; property A[i:Integer]:Integer read (F[i]+2) write (F[i]:=Value-2); default; end; var obj:=new T; obj[2]:=7; Print(obj.A[2]); Print(obj.F[2]);`, "75"},
		{"static", `type T=class class var N:Integer=5; class property P:Integer read (N*2) write (N:=Value div 2); end; var obj:=new T; Print(obj.P); T.P:=6; Print(obj.N);`, "103"},
		{"inherited interface", `type IParent=interface procedure Run; end; type IChild=interface(IParent) end;
 type T=class(IChild) procedure Run;begin Print('ok');end;end; var o:=new T; var a:IChild:=o; var b:IParent:=a; b.Run; Print(o implements IParent); Print(T implements IChild);`, "okFalseTrue"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
