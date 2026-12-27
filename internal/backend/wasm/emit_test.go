package wasm

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/testutil/nodeexec"
)

func checked(t *testing.T, src string) *ir.Module {
	t.Helper()
	r := frontend.CompileWithOptions(src, frontend.Options{Filename: "main.dws"})
	if r.HasFatalDiagnostics() {
		t.Fatal(r.Diagnostics)
	}
	m, err := lower.Lower(r)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func runScript(t *testing.T, src string) backend.Result {
	t.Helper()
	return runModule(t, checked(t, src))
}

func runModule(t *testing.T, m *ir.Module) backend.Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	prog, err := nodeexec.Target("wasm", Emit).Compile(ctx, m, dir)
	if err != nil {
		t.Fatal(err)
	}
	out, err := prog.Run(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestEmit_WebAssembly(t *testing.T) {
	m := checked(t, `procedure Bump(var a,b:Integer); begin a+=3; b+=a end;
 var i:=1; Bump(i,i); PrintLn(i);`)
	before := ir.Dump(m)
	binary, err := Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(binary.Module, []byte("\x00asm\x01\x00\x00\x00")) || !bytes.Contains(binary.Module, []byte{0xfb, 0}) || !bytes.Contains(binary.Module, []byte{0xfb, 5}) {
		t.Fatal("missing WasmGC cell allocation/store")
	}
	code, err := Emit(m)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Emit(m)
	if err != nil || ir.Dump(m) != before || !bytes.Equal(again, code) {
		t.Fatalf("unstable emission or changed input: %v", err)
	}
	if out := runModule(t, m); out.Output != "8\n" || out.Failure != nil {
		t.Fatalf("%+v", out)
	}
}

func TestEmit_Programs(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"empty", "", ""},
		{"short circuit", `function Side: Boolean; begin Print('side'); Result:=True end;
 PrintLn(False and Side()); PrintLn(True or Side()); PrintLn(True and Side());`, "False\nTrue\nsideTrue\n"},
		{"loops", `var n:=0; repeat Inc(n) until n=2; while n>0 do begin
 for var i:=4 downto 1 do begin if i=3 then continue; if i=1 then break; Print(i) end; Dec(n) end;`, "4242"},
		{"snapshot", `var n:=1; function Modify: Integer; begin n:=4; Result:=3 end; PrintLn(n+Modify()); PrintLn(n);`, "4\n4\n"},
		{"factorial", `function F(n:Integer):Integer; begin if n=0 then exit(1); Result:=n*F(n-1) end; PrintLn(F(10));`, "3628800\n"},
		{"text", `PrintLn(Copy('A😀B',2,2)); PrintLn(Length('A😀B'));`, "😀\n4\n"},
		{"floats", `var z:=0.0; PrintLn(0.1+0.2); PrintLn(1/3); PrintLn(1e20); PrintLn(-1e-7); PrintLn(2.5); PrintLn(3.0); Print(1/z); Print(' '); PrintLn(-1/z);
 PrintLn(z/z); PrintLn(-z); PrintLn(-1.0 mod 0.5); var v:Variant:=0.1; v:=v+0.2; PrintLn(v); PrintLn(FloatToStr(0.1+0.2));`, "0.3\n0.333333333333333\n1E20\n-1E-7\n2.5\n3\nINF -INF\nNAN\n-0\n0\n0.3\n0.3\n"},
		{"projected var", `procedure Bump(var a:Integer); begin a+=1 end; var a:array of Integer:=[3,4]; Bump(a[1]); PrintLn(a[1]);`, "5\n"},
		{"cleanup", `try try raise Exception.Create('error') finally PrintLn('cleanup') end except on e: Exception do PrintLn(e.Message) end;`, "cleanup\nerror\n"},
		{"catch", `function F(z:Integer):Integer; begin Result:=1 div z end; try PrintLn(F(0)) except PrintLn('caught') end; PrintLn(F(1));`, "caught\n1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out := runScript(t, tc.src)
			if out.Output != tc.want || out.Failure != nil {
				t.Fatalf("got %q, error %+v, want %q", out.Output, out.Failure, tc.want)
			}
		})
	}
}

func TestEmit_ScriptError(t *testing.T) {
	out := runScript(t, "var z:=0; Print('before');\nPrintLn(1 div z);")
	if out.Output != "before" || out.Failure == nil || out.Failure.Message != "Division by zero" || out.Failure.Line != 2 || out.Failure.Column < 1 {
		t.Fatalf("got %q, error %+v", out.Output, out.Failure)
	}
}

func TestEmit_Reject(t *testing.T) {
	m := new(ir.Module)
	f := m.AddFunction("main", ir.Void)
	if code, err := Emit(m); err == nil || code != nil {
		t.Fatal("invalid IR accepted")
	}
	ir.NewBuilder(f.AddBlock("entry")).Return(nil)
	m.AddFunction("unavailable", ir.Void).Builtin = true
	if code, err := Emit(m); !errors.Is(err, backend.ErrUnsupported) || code != nil {
		t.Fatal("unsupported builtin accepted", err)
	}
}

func TestEmit_EmptyExceptionMessage(t *testing.T) {
	out := runScript(t, "Print('abc'); raise Exception.Create('');")
	if out.Output != "abc" || out.Failure == nil || out.Failure.Message != "" || out.Failure.Column != 31 {
		t.Fatalf("got %q, error %+v", out.Output, out.Failure)
	}
}

func TestEmit_VirtualRecursion(t *testing.T) {
	out := runScript(t, `type T=class procedure Recur; virtual; end; var n:=0; procedure T.Recur; begin Inc(n); Recur end; var x:=new T; try x.Recur except on e:Exception do begin PrintLn(e.Message); PrintLn(n) end end;`)
	if out.Output != "Maximal recursion exceeded (1024)\n1024\n" || out.Failure != nil {
		t.Fatalf("got %q, error %+v", out.Output, out.Failure)
	}
}

func TestEmit_Limits(t *testing.T) {
	for _, test := range []string{"host", "user", "locals"} {
		t.Run(test, func(t *testing.T) {
			m := new(ir.Module)
			b := ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start"))
			if test == "locals" {
				for range 50001 {
					b.Const(ir.Bool, false)
				}
			} else {
				f := m.AddFunction("Print", ir.Void)
				if test == "host" {
					f.Builtin = true
				} else {
					ir.NewBuilder(f.AddBlock("start")).Return(nil)
				}
				var args []*ir.Value
				for range 1001 {
					f.AddParam("", ir.Int)
					args = append(args, b.Const(ir.Int, int64(1)))
				}
				b.Call(f, args...)
			}
			b.Return(nil)
			if data, err := Emit(m); !errors.Is(err, backend.ErrUnsupported) || data != nil {
				t.Errorf("got %d bytes, %v", len(data), err)
			}
		})
	}
}
