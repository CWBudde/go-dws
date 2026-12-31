package equivalence

// CompositeDefaults exercises argument storage and declaration scope.
func CompositeDefaults() []Case {
	return []Case{
		{
			Name: "defaults/inherited-constant",
			Source: `const N=9;
type A=class const N=7; end;
type B=class(A) end;
type C=class(B)
 function Pick(x:Integer=N):Integer; begin Result:=x; end;
end;
type D=class(C)
 const N=5;
 function Local(x:Integer=N):Integer; begin Result:=x; end;
end;
var o:=new D; var cb:=@o.Pick; var local:=@o.Local;
Print(o.Pick()); Print(cb()); Print(o.Local()); Print(local()); Print(N);`,
			Output: "77559",
		},
		{
			Name: "defaults/nested-storage",
			Source: `type V=array[0..1] of Integer;
type T=record n:Integer; a:V; end;
type F=procedure(x:T=(n:2;a:[]));
procedure Pick(x:T=(n:1;a:[])); forward;
procedure Pick(x:T=(n:1;a:[0,0]));
begin Print(x.n); Print(x.a[0]); Print(x.a[1]); x.a[0]:=42; end;
var cb:F:=@Pick; Pick(); cb(); Pick(); cb();`,
			Output: "100200100200",
		},
		{
			Name: "defaults/enum-field",
			Source: `type E=(A,B);
type Choice=(First=2,Last=4);
type R=record n:Integer; e:E; c:Choice; end;
type F=procedure(x:R=(n:2));
procedure Pick(x:R=(n:1));
begin Print(x.n); Print(Ord(x.e)); Print(Ord(x.c)); end;
var cb:F:=@Pick; Pick(); cb(); cb((n:3;e:B;c:Last));`,
			Output: "102202314",
		},
		{
			Name: "defaults/array-storage",
			Source: `type V=array[1..2] of Integer;
type List=array of Integer;
procedure Pick(x:V=[]); forward;
procedure Pick(x:V=[0,0]); begin Print(x[1]); Print(x[2]); x[1]:=42; end;
procedure Dyn(x:List=[7]); forward;
procedure Dyn(x:List=[9]); begin Print(x[0]); end;
type C=class procedure Take(x:List=[8]); end;
procedure C.Take(x:List=[9]); begin Print(x[0]); end;
Pick(); Pick(); Dyn(); C.Create.Take();`, Output: "000078",
		},
		{
			Name: "defaults/member-scope",
			Source: `type Pair = array[0..1] of Integer;
const D=4;
type R=record const D=6; procedure Pick(x:Pair=[1,D]); end;
type T=class const D=7; procedure Pick(x:Pair=[1,D]); begin Print(x[1]); end; end;
type H=helper for Integer const D=8; procedure Pick(x:Pair=[1,D]); end;
procedure R.Pick(x: Pair); begin Print(x[1]); end;
procedure H.Pick(x: Pair); begin Print(x[1]); end;
procedure Call; const D=99; var item:R; var i:=1; begin
 item.Pick(); T.Create.Pick(); i.Pick(); H.Pick(i); item.Pick([1,D]);
end;
Call; Print(D);`, Output: "6788994",
		},
		{
			Name: "defaults/unit-scope",
			Units: map[string]string{"U.pas": `unit U;
interface
type Pair=array[0..1] of Integer;
const D=7;
procedure Pick(x:Pair=[1,D]);
implementation
procedure Pick(x:Pair); begin Print(x[1]); end;
end.`},
			Source: `uses U;
procedure Call; const D=99; begin Pick(); U.Pick(); U.Pick([1,D]); end;
Call;`, Output: "7799",
		},
		{
			Name: "defaults/composite",
			Source: `type Pair = array[0..1] of Integer;
type Item = record a:Pair; b:Integer; end;
const D=7;
procedure Pick(x:Item=(a:[1,D])); forward;
procedure Pick(x:Item); begin Print(x.a[1]); Print(x.b); x.a[1]:=42; end;
procedure Call; const D=99; begin Pick(); Pick(); Pick((a:[1,D];b:8)); end;
Call;`, Output: "7070998",
		},
	}
}
