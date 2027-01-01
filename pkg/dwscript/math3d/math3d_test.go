package math3d_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/math3d"
)

func TestVector(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"system.math3d"}}))
	if err != nil {
		t.Fatal(err)
	}
	if err := math3d.Register(e); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"zero", `var v:TVector; v.W:=8; PrintLn(VectorToStr(VectorNormalize(v))); PrintLn(v*v);`, "[0.00 0.00 0.00 0.00]\n0\n"},
		{"direction", `var v:=Vector(3,0,-4,9); PrintLn(VectorToStr(VectorNormalize(v)));
 PrintLn(VectorDotProduct(v, v)); PrintLn(v.W);`, "[0.60 0.00 -0.80 0.00]\n25\n9\n"},
		{"copy", `const v:TVector=(X:1; Y:2; Z:3; W:4); var a:=v; var b:=a; b.X:=10; a.W:=-8;
 PrintLn(VectorToStr(v)); PrintLn(VectorToStr(a)); PrintLn(VectorToStr(b));`, "[1.00 2.00 3.00 4.00]\n[1.00 2.00 3.00 -8.00]\n[10.00 2.00 3.00 4.00]\n"},
		{"default W", `const d=Vector(1,2,-3); PrintLn(VectorToStr(d)); PrintLn(Vector(1,2,3).W);`, "[1.00 2.00 -3.00 0.00]\n0\n"},
		{"scale", `var v:=Vector(1,2,-3,4);
 PrintLn(VectorToStr(VectorScale(v,2))); PrintLn(VectorToStr(VectorScale(0.5,v)));
 PrintLn(VectorToStr((v * 2.0) + (-0.5 * v)));`, "[2.00 4.00 -6.00 8.00]\n[0.50 1.00 -1.50 2.00]\n[1.50 3.00 -4.50 6.00]\n"},
		{"nested constant", `type R=record pos:TVector end; const c:R=(pos:Vector(1,2,3,4)); PrintLn(c.pos.W.ToString(1));`, "4.0\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := e.Eval(tc.source)
			if err != nil || r.Output != tc.want {
				t.Fatalf("got %+v, %v, want %q", r, err, tc.want)
			}
		})
	}
	for _, tc := range []struct{ source, problem string }{
		{"var x:= Vector(1,2,3,4) + 1;", "Invalid Operands"},
		{"var x:= Vector(1,2,3,4) * 'a';", "Invalid Operands"},
		{"var n:=1; const c=Vector(0, n, 0, 0);", "Constant expression expected"},
	} {
		if _, err := e.Compile(tc.source); err == nil || !strings.Contains(err.Error(), tc.problem) {
			t.Errorf("%s: %v, want %s", tc.source, err, tc.problem)
		}
	}
}
