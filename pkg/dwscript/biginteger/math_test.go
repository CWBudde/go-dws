package biginteger_test

import (
	"bytes"
	"io"
	"sync/atomic"
	"testing"

	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/biginteger"
	"github.com/cwbudde/go-dws/pkg/platform"
)

func TestBigIntegerMath(t *testing.T) {
	checkScripts(t, []scriptCase{
		{"inverse", `var a:=BigInteger(-3); PrintLn(ModInv(a,BigInteger(-11)));
PrintLn(a.ModInv(BigInteger(6))); PrintLn(a);`, "7\n0\n-3\n"},
		{"power", `var a:=BigInteger(-3); var m:=BigInteger(-11);
PrintLn(ModPow(a,3,m)); PrintLn(a.ModPow(BigInteger(-1),m));
PrintLn(a.ModPow(BigInteger('18446744073709551616'),m));
PrintLn(a); PrintLn(m);`, "6\n7\n3\n-3\n-11\n"},
		{"prime", `PrintLn(BigInteger(-5).IsPrime); PrintLn(BigInteger(0).IsPrime);
PrintLn(BigInteger(1).IsPrime); PrintLn(IsPrime(BigInteger(2)));
PrintLn(BigInteger(359).IsPrime(15)); PrintLn(BigInteger(561).IsPrime);
PrintLn(IsPrime(29)); PrintLn(Odd(9)); PrintLn(Odd(BigInteger(-3))); PrintLn(BigInteger(-4).IsOdd);`,
			"False\nFalse\nFalse\nTrue\nTrue\nFalse\nTrue\nTrue\nTrue\nFalse\n"},
		{"round limits", `PrintLn(BigInteger(359).IsPrime(0)); PrintLn(BigInteger(359).IsPrime(256));`, "True\nTrue\n"},
		{"degenerate limit", `PrintLn(RandomBigInteger(BigInteger(-2))); PrintLn(RandomBigInteger(BigInteger(0))); PrintLn(RandomBigInteger(BigInteger(1)));`, "0\n0\n0\n"},
		{"independent", `SetRandSeed(12); var a:=Random; SetRandSeed(12);
var x:=RandomBigInteger(BigInteger(1000)); PrintLn(Random=a); PrintLn((x>=0) and (x<1000));`, "True\nTrue\n"},
	})
	checkErrors(t, engine(t), []struct{ expr, problem string }{
		{"BigInteger(1).ModInv(BigInteger(0))", "Division by zero"},
		{"BigInteger(3).ModPow(3,BigInteger(0))", "Division by zero"},
		{"BigInteger(2).ModPow(-1,BigInteger(4))", "no modular inverse"},
		{"BigInteger(3).IsPrime(-1)", "invalid primality check count"},
		{"BigInteger(3).IsPrime(257)", "invalid primality check count"},
		{"BigInteger(3).IsPrime(High(Integer))", "invalid primality check count"},
	})
}

type randomPlatform struct {
	platform.Platform
	data  []byte
	calls atomic.Int32
}

func (p *randomPlatform) NewBigIntegerRandomSource() io.Reader {
	p.calls.Add(1)
	if p.data == nil {
		return nil
	}
	return bytes.NewReader(p.data)
}

func randomEngine(t *testing.T, data []byte, grant bool) (*dwscript.Engine, *randomPlatform) {
	t.Helper()
	p := &randomPlatform{Platform: hostplatform.Default(), data: data}
	var policy dwscript.Capabilities
	if grant {
		policy.HostUnits = []string{"System.BigIntegers"}
	}
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(policy), dwscript.WithPlatform(p))
	if err != nil {
		t.Fatal(err)
	}
	if err := biginteger.Register(e); err != nil {
		t.Fatal(err)
	}
	return e, p
}

func TestBigIntegerRandomSource(t *testing.T) {
	missing, _ := randomEngine(t, nil, true)
	checkErrors(t, missing, []struct{ expr, problem string }{
		{"RandomBigInteger(BigInteger(4))", "missing BigInteger random source"},
	})
	compiler, denied := randomEngine(t, []byte{9}, false)
	p, err := compiler.Compile(`function Draw:BigInteger; begin Result:=RandomBigInteger(BigInteger(256)); end;
PrintLn(Draw()); PrintLn(Draw()); PrintLn(RandomBigInteger(BigInteger(10)));
try PrintLn(Draw()); except PrintLn('read failed'); end;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := compiler.Run(p); err == nil || denied.calls.Load() != 0 {
		t.Fatalf("denied: %v, calls %d", err, denied.calls.Load())
	}
	for _, tc := range []struct {
		want string
		data []byte
	}{
		{want: "0\n255\n7\nread failed\n", data: []byte{0, 255, 15, 7}},
		{want: "13\n2\n9\nread failed\n", data: []byte{13, 2, 9}},
	} {
		e, source := randomEngine(t, tc.data, true)
		const runs = 4
		done := make(chan struct{}, runs)
		for range runs {
			go func() {
				defer func() { done <- struct{}{} }()
				r, err := e.Run(p)
				if err != nil || r.Output != tc.want {
					t.Errorf("run: %+v, %v, want %q", r, err, tc.want)
				}
			}()
		}
		for range runs {
			<-done
		}
		if got := source.calls.Load(); got != runs {
			t.Errorf("created %d sources for %d runs", got, runs)
		}
	}
	if denied.calls.Load() != 0 {
		t.Error("used compiler's source")
	}
}
