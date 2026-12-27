//go:build llvm

package llvm

import (
	"context"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestNativeExecution(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	lib, err := BuildRuntime(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	type nativeCase struct{ name, source, want string }
	cases := []nativeCase{
		{"phi", "", "yx\n"},
		{"stack", "procedure F(n:Integer); begin F(n+1); end; try F(1) except PrintLn('caught') end;", "caught\n"},
		{"stack message", "procedure F(n:Integer); begin F(n+1); end; try F(1) except on E:Exception do PrintLn(E.ClassName+': '+E.Message) end;", "EScriptStackOverflow: Maximal recursion exceeded (1024)\n"},
		{"scratch stack", "procedure F(n:Integer); begin if n<0 then PrintLn(" + strings.Repeat("1,", 1023) + "1); F(n+1); end; try F(1) except PrintLn('caught') end;", "caught\n"},
		{"spill stack", "procedure F(n:Integer); begin if n<0 then begin " + strings.Repeat("PrintLn(n+1);", 1300) + " end; F(n+1); end; try F(1) except PrintLn('caught') end;", "caught\n"},
		{"variant assignment", "type R=array[0..1] of Integer; var a:R; a[0]:=42; var v:Variant:=1; v:=a; a[0]:=7; PrintLn(VarIsArray(v)); var b:=R(v);PrintLn(b[0]);", "True\n42\n"},
		{"variant bounds", "type Pair=array[1..2] of Integer; var a:Pair; a[1]:=42; a[2]:=7; var v:Variant:=a; PrintLn(v[1]); PrintLn(v[2]); try PrintLn(v[0]); except PrintLn('caught') end;", "42\n7\ncaught\n"},
		{"map key mismatch", "var a:array[String] of Integer; a['a']:=0; a['b']:=1; var v:Variant:=a; var b:array[Integer] of Integer; try b:=v; b[1]:=42; PrintLn(b.Keys.Sort[0]); except PrintLn('caught') end;", "caught\n"},
		{"nested missing", "type R=record xs:array of Integer; end; var m:array[String] of R; m['a'].xs.Add(1);PrintLn(m.Length); PrintLn(m['a'].xs.Length);", "1\n1\n"},
		{"pop transfer", "type C=class n:Integer; end; var a:array of C; a.Add(new C); a.Copy.Pop; PrintLn(a[0].n);", "0\n"},
		{"managed argument", `type Item=class n:Integer; destructor Destroy; override; begin PrintLn('drop') end; end;
var x:Item; var a:array of Item;
function B:Item; begin x:=nil; PrintLn('finish'); Result:=nil; end;
x:=new Item; x.n:=42; a.Add(x,B()); PrintLn(a[0].n); a.Clear;`, "finish\n42\ndrop\n"},
		{"managed receiver", `type Item=class n:Integer; destructor Destroy; override; begin PrintLn('drop') end; end;
var a:array of Item;
function B:Integer; begin a:=[]; PrintLn('finish'); Result:=1; end;
a.Add(new Item); a.SetLength(B()); PrintLn(a.Length);`, "finish\ndrop\n0\n"},
		{"record snapshot", "type R=record x:Integer; end; var a:R; function Change:Integer; begin a.x:=2; Result:=3 end; procedure P(v:R;j:Integer);begin PrintLn(v.x);end; a.x:=1; P(a,Change());", "1\n"},
		{"array snapshot", "type R=record n:Integer; end; var rec:R; var a:array of R; function B:R; begin rec.n:=2; Result.n:=3; end; rec.n:=1; a.Add(rec,B()); PrintLn(a[0].n);", "1\n"},
		{"arithmetic", `function F(a,b: Integer): Integer;
 begin Result := (a div b) + (a mod b); end;
 PrintLn(F(19,3)); PrintLn(F(-19,3)); PrintLn(F(-9223372036854775807-1,-1));
 PrintLn(1 shl 64); PrintLn(-2 shr 70); PrintLn(9007199254740993+2);`, "7\n-7\n-9223372036854775808\n0\n-1\n9007199254740995\n"},
		{"reference", `procedure Bump(var a,b:Integer); begin a+=3; b+=a end;
 var i:=1; Bump(i,i); PrintLn(i);`, "8\n"},
		{"loop", `var s:=''; for var i:=1 to 5 do s+=IntToStr(i); PrintLn(s);`, "12345\n"},
		{"unwind", `function D(d:Integer): Integer; begin Result:=30 div d;end;
 try try PrintLn(D(0)) finally PrintLn('finally') end except PrintLn('caught') end;`, "finally\ncaught\n"},
		{"closure", `type TInc = function(x: Integer): Integer;
 function PlusOne(x: Integer): Integer; begin Result := x+1 end;
 var f:TInc:=@PlusOne; PrintLn(f(41));`, "42\n"},
	}
	for _, tc := range equivalence.NativeJSON() {
		cases = append(cases, nativeCase{"json/" + tc.Name, tc.Source, tc.Output})
	}
	for _, tc := range append(equivalence.NativeVariants(), equivalence.StoredVariant()) {
		cases = append(cases, nativeCase{"variants/" + tc.Name, tc.Source, tc.Output})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var m *ir.Module
			if tc.source == "" {
				m = rotate()
			} else {
				m = checked(t, tc.source)
			}
			mod, err := Compile(m)
			if err != nil {
				t.Fatal(err)
			}
			exe, err := lib.Link(ctx, dir, mod)
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.CommandContext(ctx, exe)
			cmd.Dir = t.TempDir()
			out, err := cmd.CombinedOutput()
			if err != nil || string(out) != tc.want {
				t.Fatalf("exit %v, got %q want %q", err, out, tc.want)
			}
		})
	}
}
