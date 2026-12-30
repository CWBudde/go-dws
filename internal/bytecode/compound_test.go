package bytecode

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
)

func TestRegisterCompoundValues(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"format settings", `PrintLn(FormatSettings.ShortDateFormat); FormatSettings.ShortDateFormat:='dd.mm.yyyy'; PrintLn(DateToStr(EncodeDate(2019,12,18)));`, "yyyy-mm-dd\n18.12.2019\n"},
		{"negative zero", `var x:=-2.0; PrintLn(x mod 1.0); PrintLn(-0.0);`, "0\n-0\n"},
		{"nested", `type R=record n:Integer; end;
type Fixed=array[2..3] of R;
type Shared=array of R;
var a:Fixed; a[2].n:=1; var b:=a; b[2].n:=2; PrintLn(a[2].n); PrintLn(b[2].n);
var r1:R; r1.n:=1; var r2:=r1; r2.n:=3; PrintLn(r1.n); PrintLn(r2.n);
var x:Shared; x.SetLength(1); x[0].n:=1; var y:=x; y[0].n:=4; PrintLn(x[0].n);
var d:array[String] of R; d['test'].n:=5; var e:=d; e['test'].n:=6; PrintLn(d['test'].n); PrintLn(e.Length);`, "1\n2\n1\n3\n4\n6\n1\n"},
		{"set", `type Color=(red=1,Blue=12); type TSet=set of Color; var s:TSet:=[red]; var t:=s; s.Include(Blue); Exclude(s,red); PrintLn(Blue in s); PrintLn(Blue in t); PrintLn(s=t); for var c in s do begin PrintLn(c.Name);PrintLn(Ord(c));end;`, "True\nFalse\nFalse\nBlue\n12\n"},
		{"variant", `var a:Variant; PrintLn(VarIsEmpty(a)); a:=Null; PrintLn(VarIsNull(a)); PrintLn(a);
a:=41; var b:=a; a:=a+1; PrintLn(a); PrintLn(b); PrintLn(a=42); PrintLn(VarToStr(a));
var aNil:Variant:=nil; PrintLn(aNil);`, "True\nTrue\nNull\n42\n41\nTrue\n42\nnil\n"},

		{"shared map", `var a:array[String] of Integer; a['x']:=41; var b:=a; Inc(b['x']); PrintLn(a.Keys[0]); PrintLn(a['x']); PrintLn(a.Delete('x')); PrintLn(b.Length);`, "x\n42\nTrue\n0\n"},
		{"resized", `var a:array of Integer; a.Add(1); var b:=a; b.Add(42); PrintLn(a.Length); PrintLn(a[1]);`, "2\n42\n"},
		{"nil", `type TMy=class end; type A=TMy; var c:A; PrintLn(c=nil); type I=interface end; var o:I; PrintLn(o=nil);`, "True\nTrue\n"},
		{"runes", `var s:='😌'; var a:=s.Split(''); PrintLn(Length(a)); PrintLn(a[0]);`, "1\n😌\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, tc.source)
			for range 2 {
				checkOutput(t, p, tc.want)
			}
		})
	}
}

func TestRegisterBounds(t *testing.T) {
	p := compileSource(t, "var a:array[2..3] of Integer; PrintLn(1); PrintLn(a[4]);")
	got, err := p.Run(t.Context(), t.TempDir())
	want := backend.Failure{Message: "Upper bound exceeded! Index 4", Line: 1, Column: 54}
	if err != nil || got.Output != "1\n" || got.Failure == nil || *got.Failure != want {
		t.Fatalf("got %q, %+v, %v", got.Output, got.Failure, err)
	}
}
