package lower_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func TestLower_ObjectModel(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"virtual", `type TBase=class X:Integer; function F:Integer; virtual; begin Result:=X; end; end;
 type TChild=class(TBase) function F:Integer; override; begin Result:=inherited F+1; end; end;
 var b:TBase:=new TChild; b.X:=3; PrintLn(b.F);`, []string{"virtualcall", "field", "call"}},
		{"interface", `type ITest=interface procedure Run; end;
 type TTest=class(TObject,ITest) procedure Run; begin PrintLn('ok'); end; end;
 var i:ITest:=new TTest; i.Run; i:=nil;`, []string{"interfacecall", "convert", "retain", "release"}},
		{"construct", `type TTest=class X:Integer; constructor Create(i:Integer); begin X:=i; end; end;
 var obj:=new TTest(4); PrintLn(obj.X); obj.Free;`, []string{"new", "field", "object.free"}},
		{"external method", `type TTest=class function F:Integer; end; function TTest.F:Integer; begin Result:=2; end; var obj:=new TTest; PrintLn(obj.F);`, []string{"call", "new"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checked(t, tc.src)
			m := verified(t, r)
			dump := ir.Dump(m)
			for _, w := range tc.want {
				if !strings.Contains(dump, w) {
					t.Errorf("missing %q in %s", w, dump)
				}
			}
			if ir.Dump(verified(t, r)) != dump {
				t.Fatal("unstable object layout")
			}
		})
	}
}
