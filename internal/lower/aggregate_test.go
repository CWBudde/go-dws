package lower_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func TestLower_Aggregate(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		want      []string
	}{
		{"fields and arrays", `type TData=record N: Integer; S: String; end;
type TList=array of TData;
var d:TData; var a:TList;
d.N:=7; d.S:='a';
a.Add(d);
PrintLn(a[0].N);
var l:= [1,2,3]; l[1]+=5; for var x in l do PrintLn(x);
var m: array[2..3] of Integer := [5,7];
PrintLn(m.Low); PrintLn(m.High);`, []string{"field", "new", "index", "phi", "array.add"}},
		{"writable fields", `type R=record n:Integer; end; var a:array[3..5] of R; procedure F(var i:Integer); begin Inc(i); end; F(a[4].n); PrintLn(a[4].n);`, []string{"field", "index", "call"}},
		{"nested", `var a:array of array of Integer := [[1,2],[3,4]]; a[0][1] += 5; PrintLn(a[0][1]);`, []string{"array", "index", "add"}},
		{"dynamic", `var a:=new Integer[3]; a.Add(4); a.Delete(1); PrintLn(a.Length); PrintLn(a[0]);`, []string{"array", "array.add", "array.delete", "len"}},
		{"literal", `type R=record s:String; n:Integer; end; var r1:R:=(n:3; s:'ok'); var r2:=r1; r2.n:=8; PrintLn(r1.n);`, []string{"new", "field", "store"}},
		{"bounds", `var a:array[-2..-1] of Integer:=[3,4]; PrintLn(Low(a),High(a),Length(a)); for var x in a do PrintLn(x);`, []string{"const -2", "phi", "len"}},
		{"mixed", `var i:=1; PrintLn(Format('%d %s', [i, 'abc']));`, []string{"format", "array", "convert"}},
		{"string iteration", `var s:='abc'; for var c in s do PrintLn(c);`, []string{"len", "string.characters", "phi"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checked(t, tc.src)
			m := verified(t, r)
			dump := ir.Dump(m)
			for _, part := range tc.want {
				if !strings.Contains(dump, part) {
					t.Errorf("missing %q in %s", part, dump)
				}
			}
			if second := ir.Dump(verified(t, r)); dump != second {
				t.Fatal("unstable layout")
			}
		})
	}
}
