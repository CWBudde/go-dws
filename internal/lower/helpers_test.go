package lower_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestLower_Helpers(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"method", `type H=helper for Integer function Double:Integer; begin Result:=Self*2 end; end;
  var x:=1; PrintLn(x.Double);`, []string{"H.Double", "mul", "call"}},
		{"property", `type H=helper for String
 function GetSize:Integer; begin Result:=Length(Self) end;
 procedure SetSize(n:Integer); begin PrintLn(n) end;
 property Size:Integer read GetSize write SetSize;
 end; var x:='a'; x.Size:=2; PrintLn(x.Size);`, []string{"H.GetSize", "H.SetSize", "len", "call"}},
		{"overload", `type H=helper for Integer
 class procedure P(x:Integer); overload; begin PrintLn(x) end;
 class procedure P(x,y:Integer); overload; begin P(x+y) end;
 end; Integer.P(1,2);`, []string{"H.P", "add", "call"}},
		{"typed storage", `type H=helper for String class var count:Integer;
 class function Next:Integer; begin Inc(count); Result:=count end;
 end; PrintLn(String.Next);`, []string{"H.count", "H.Next", "add"}},
		{"out of line overload", `type H=helper for Integer
 class procedure P(x:Integer); overload;
 class procedure P(x,y:Integer); overload;
 end;
 class procedure H.P(x:Integer); begin P(x,x) end;
 class procedure H.P(x,y:Integer); begin PrintLn(x+y) end;
 Integer.P(3);`, []string{"H.P", "call f1", "call f2"}},
		{"bare overload", `type H=helper for Integer
 procedure Display; overload; begin PrintLn(Self) end;
 procedure Display(n:Integer); overload; begin Display; PrintLn(n) end;
 end; var i:=2; i.Display(3);`, []string{"call f1", "call f2"}},
		{"record constant", `type R=record n:Integer; end;
 type H=helper for R const Seed:R=(n:3); end;
 var v:=R.Seed; PrintLn(v.n);`, []string{"H.Seed", "store"}},
		{"array constructor", `type Items=array of Integer;
 type H=helper for Items class function Create(n:Integer):Items; static; begin Result.Add(n) end; end;
 var v:=Items.Create(1); PrintLn(v[0]);`, []string{"H.Create", "call f1"}},
		{"alias cast", `type C=class function M:Integer; begin Result:=1 end; end;
 type A=C; type H=helper for A function M:Integer; begin Result:=2 end; end;
 var xs:array of A; xs.Add(A.Create()); PrintLn(xs[0].M); PrintLn(C(xs[0]).M);`, []string{"call f1", "call f2"}},
		{"expression property", `type T=class class var n:Integer; end;
 type H=class helper for T class property P:Integer read (n*2) write (n:=Value div 2); end;
 T.P:=10; PrintLn(T.P);`, []string{"$read.", "$write.", "mul"}},
		{"implementation", `type H=helper for Integer function Read:Integer; end;
 function H.Read:Integer; begin Result:=Self end; var x:=2; PrintLn(x.Read);`, []string{"H.Read", "call"}},
		{"free", `function F(x:Integer):Integer; helper Twice; begin Result:=x*2 end; var x:=3; PrintLn(x.Twice);`, []string{"mul", "call"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checked(t, tc.src)
			dump := ir.Dump(verified(t, r))
			for _, w := range tc.want {
				if !strings.Contains(dump, w) {
					t.Errorf("missing %q in %s", w, dump)
				}
			}
			if dump != ir.Dump(verified(t, r)) {
				t.Fatal("unstable helper lowering")
			}
		})
	}
}

func TestLower_HelpersUnitScope(t *testing.T) {
	files := map[string]string{
		"Dependency": `unit Dependency; interface
   type First=helper for Integer
    function ToString:String;
   end;
   implementation
   function First.ToString:String; begin Result:='dep' end;
   end.`,
		"PublicUnit": `unit PublicUnit; interface uses Dependency;
   type Second=helper for Integer
    function ToString:String;
   end;
   implementation
   function Second.ToString:String; begin Result:='pub' end;
   end.`,
	}
	r := checkedUnits(t, `uses PublicUnit;
 procedure Show(x:Integer); begin PrintLn(x.ToString) end;
 Show(42);`, files)
	runUnitJS(t, r, "pub\n", "")
}

func TestLower_HelpersNestedProperty(t *testing.T) {
	r := checked(t, `type T=class class var n:Integer; end;
 type H=class helper for T class property P:Integer read (n*2) write (n:=Value div 2); end;
 type U=class class var obj:T; end;
 type V=class helper for U class property P:Integer read (obj.P) write (obj.P); end;
 U.P:=10; PrintLn(T.n); PrintLn(U.P);`)
	runUnitJS(t, r, "5\n10\n", "")
}

func TestLower_HelpersMixedUnits(t *testing.T) {
	files := map[string]string{
		"Hidden": `unit Hidden; interface
   procedure Show;
   implementation
   type Secret=helper for Integer
    function ToString:String; begin Result:='hidden' end;
   end;
   procedure Show; begin var i:=2; PrintLn(i.ToString) end;
   end.`,
		"Numbers": `unit Numbers;
    type H=helper for Integer
      function AsText:String; begin Result:='i'+IntToStr(Self) end;
    end;`,
		"Strings": `unit Strings;
    type H=helper for String
      function AsText:String; begin Result:='s'+Self end;
    end;`,
	}
	r := checkedUnits(t, `uses Hidden, Numbers, Strings; Show;
 var i:=3; PrintLn(i.ToString); PrintLn(i.AsText); PrintLn(('a').AsText);`, files)
	runUnitJS(t, r, "hidden\n3\ni3\nsa\n", "")
}

func TestLower_HelpersRejectForeignBinding(t *testing.T) {
	r := checked(t, `type H=helper for Integer
 procedure Show(n:Integer); overload; begin PrintLn(n) end;
 end;
 var i:=1; i.Show(2);`)
	var found bool
	ast.Inspect(r.Program, func(n ast.Node) bool {
		if id, ok := n.(*ast.Identifier); ok && id.Value == "Show" {
			if binding, bound := r.SemanticInfo.GetOverload(id); bound {
				found = true
				binding.Declaration = &ast.FunctionDecl{}
				r.SemanticInfo.SetOverload(id, binding)
			}
		}
		return true
	})
	if !found {
		t.Fatal("expected checked helper overload")
	}
	if m, err := lower.Lower(r); err == nil || m != nil || !strings.Contains(err.Error(), "helper overload target") {
		t.Fatalf("got %v, %v", m, err)
	}
}
