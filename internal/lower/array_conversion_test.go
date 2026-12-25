package lower_test

import "testing"

func TestLower_ArrayConversions(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"static snapshot", `type TPair=array [3..4] of Integer;
var a:TPair:=[3,4]; var b:array of Integer;
b:=a; a[3]:=7; b[1]:=8; Print(a[3],a[4],b[0],b[1]);`, "7438"},
		{"static nested", `type TPair=array [0..1] of Integer;
var a:array [0..1] of TPair := [[1,2],[3,4]]; var b:array of TPair;
b:=a; b[0][1]:=9; Print(a[0][1],b[0][1]);`, "29"},
		{"class array parameter", `type TBase=class end;
type TChild=class(TBase) end;
procedure P(items:array of TObject); begin Print(items[0].ClassName) end;
var a:array of TBase; a.Add(new TChild); P(a);`, "TChild"},
		{"nil elements", `var a:array of TObject:=[nil];
var b:=[nil,TObject.Create]; Print(a[0]=nil,b[0]=nil,b[1].ClassName);`, "TrueTrueTObject"},
		{"concat", `var a:array of Variant:=['a',1];
a := [7]+[1.5]+a+['x']; for var x in a do Print(x);`, "71.5a1x"},
		{"add scalar and array", `var a:array of Integer; a+=1; a+=[2,3]; a.Add([4]); a+=a; for var x in a do Print(x);`, "12341234"},
		{"enum range", `type TColor=(red,green,blue);
var a:=[blue..red,green]; for var v in a do Print(v.Name);`, "bluegreenredgreen"},
		{"enum indices", `type E=(first,second);
var a:array [E] of Integer; a[first]:=4; a[second]:=5;
for var v in E do Print(a[v]);`, "45"},
		{"variant index", `var a:array [0..1] of Integer;
var idx:Variant:=''; a[idx]:=7; idx:='1'; a[idx]:=8; Print(a[0],a[1]);`, "78"},
		{"append preserves aliases", `var a:array of Integer:=[1];var b:=a; a+=2; Print(b.Length); a:=a+[3]; Print(b.Length,a.Length);`, "223"},
		{"callbacks in nested array", `type F=function:Integer;
function First:Integer;begin Result:=1 end;
function Second:Integer;begin Result:=2 end;
var a:array of array of F:=[[@First,@Second]]; Print(a[0][0](),a[0][1]());`, "12"},
		{"method index", `type P=procedure; type C=class procedure Run; begin end;end;
var x:=new C; var f:P:=x.Run; var a:array of P; a.Add(f);
Print(a.IndexOf(f),a.IndexOf(x.Run));`, "0-1"},
		{"insert invalid number", `var a:array of Float; var v:Variant:='oops';
try a.Insert(0,v); except on e:Exception do Print(e.Message) end; Print(a.Length);`, "\"oops\" is not a valid floating point value0"},
		{"pop transfers ownership", `type TItem=class destructor Destroy;override;begin Print('drop') end; end;
var items:array of TItem; items.Add(new TItem); var x:=items.Pop; Print(x.ClassName); x:=nil;`, "TItemdrop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runUnitJS(t, checked(t, tc.source), tc.want, "")
		})
	}
}
