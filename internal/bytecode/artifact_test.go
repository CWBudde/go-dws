package bytecode

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
)

func artifact(t testing.TB, p *Program) []byte {
	t.Helper()
	data, err := p.MarshalBinary()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func listing(t testing.TB, p *Program) string {
	t.Helper()
	var out strings.Builder
	if err := p.Disassemble(&out); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestArtifactRoundTrip(t *testing.T) {
	for _, tc := range []struct{ name, src, out string }{
		{"literals", `PrintLn('a'#0'b😌'); PrintLn(1.25); PrintLn(-9223372036854775807-1); PrintLn(True);`, "a\x00b😌\n1.25\n-9223372036854775808\nTrue\n"},
		{"phi", `var s:=0; for var i:=1 to 5 do if Odd(i) then s+=i; PrintLn(s);`, "9\n"},
		{"closure", `type Fn=function:Integer; function Counter(x:Integer):Fn; begin Result:=lambda Inc(x); Result:=x end; end;
var f:=Counter(40); PrintLn(f()); PrintLn(f());`, "41\n42\n"},
		{"dispatch", `type I=interface function F:Integer; end;
type T=class(I) function F:Integer; begin Result:=42 end;
destructor Destroy; override; begin PrintLn('drop') end; end;
var i:I:=new T; PrintLn(i.F); i:=nil;`, "42\ndrop\n"},
		{"compound", `type Color=(Red=2,Blue=4); type R=record name:String; end;
var d:array[String] of R; d['test'].name:='x'; PrintLn(d['test'].name);
var colors:set of Color:=[Blue]; PrintLn(Red in colors); PrintLn(Blue.Name);`, "x\nFalse\nBlue\n"},
		{"regions", `try try raise Exception.Create('ouch'); finally PrintLn('cleanup') end; except on e:Exception do PrintLn(e.Message) end;`, "cleanup\nouch\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, tc.src)
			data := artifact(t, p)
			if !bytes.HasPrefix(data, []byte("DWC\x00\x02\x00\x00\x00")) {
				t.Fatal("missing 2.0 header")
			}
			if !bytes.Equal(data, artifact(t, compileSource(t, tc.src))) {
				t.Fatal("unstable compilation")
			}
			want := listing(t, p)
			q, err := ReadProgram(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if got := listing(t, q); got != want || !strings.Contains(got, "println") || !strings.Contains(got, "call") {
				t.Fatalf("disassembly mismatch:\n%s\nwant:\n%s", got, want)
			}
			if !bytes.Equal(data, artifact(t, q)) {
				t.Fatal("unstable encoding")
			}
			clear(data)
			for range 2 {
				checkOutput(t, q, tc.out)
			}
		})
	}
}

func TestArtifactOtherProcess(t *testing.T) {
	const key = "GODWS_LOAD_TEST_DWC"
	if os.Getenv(key) == "1" {
		data, err := os.ReadFile("app.dwc")
		if err != nil {
			t.Fatal(err)
		}
		p, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Run(t.Context(), ".")
		if err != nil || got.Output != "init\n42\nend\n" || got.Failure == nil || got.Failure.Diagnostic() != "Division by zero in Lib.Fail [line: 3, column: 46]\n [line: 2, column: 1]" {
			t.Fatalf("run %q, %+v, %v", got.Output, got.Failure, err)
		}
		if err := os.WriteFile("listing.txt", []byte(listing(t, p)), 0600); err != nil {
			t.Fatal(err)
		}
		return
	}
	dir := t.TempDir()
	var want string
	t.Run("compile", func(t *testing.T) {
		p := compileUnits(t, "uses Lib;\nFail;", map[string]string{"Lib": `unit Lib; interface procedure Fail;
implementation
procedure Fail; begin PrintLn(42); PrintLn(5 div 0) end;
initialization PrintLn('init');
finalization PrintLn('end'); end.`})
		want = listing(t, p)
		if err := os.WriteFile(filepath.Join(dir, "app.dwc"), artifact(t, p), 0600); err != nil {
			t.Fatal(err)
		}
	})
	// The compile subtest has already removed its source and unit directory.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestArtifactOtherProcess$")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), key+"=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("child: %v\n%s", err, out)
	}
	got, err := os.ReadFile(filepath.Join(dir, "listing.txt"))
	if err != nil || string(got) != want || !strings.Contains(want, "Lib.Fail") {
		t.Fatalf("listing %v\n%s", err, got)
	}
}

func TestArtifactVersions(t *testing.T) {
	data := artifact(t, compileSource(t, "PrintLn(42);"))
	for _, i := range []int{0, 4, 5, 6, 7} {
		bad := bytes.Clone(data)
		bad[i]++
		if p, err := Load(bad); err == nil || p != nil {
			t.Fatalf("accepted modified header byte %d", i)
		}
	}
	if _, err := ReadProgram(io.LimitReader(bytes.NewReader(data), 6)); err == nil {
		t.Fatal("accepted incomplete header")
	}
	if err := compileSource(t, "PrintLn(42);").Disassemble(partialWriter{err: io.ErrClosedPipe}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("listing error: %v", err)
	}
}

// A handwritten empty entry procedure pins the wire numbers independently
// of the encoder. Reordering the IR enums must not silently change DWC 2.
func TestArtifactVersionTwoLayout(t *testing.T) {
	const wire = "4457430002000000" + "010000000000000000000000" +
		"00" + "040000006d61696e" + "00000000" + "01000000" + "0000000000000000" +
		"0100000000000000" + "000000000000000000000000" + "00000000" +
		"03" + "00000000000000000000000000000000"
	data, err := hex.DecodeString(wire)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	checkOutput(t, p, "")
	if got := artifact(t, p); !bytes.Equal(got, data) {
		t.Fatalf("encoding %x", got)
	}
}

func TestArtifactFloatBits(t *testing.T) {
	m := &ir.Module{}
	b := ir.NewBuilder(m.AddFunction("main", ir.Void).AddBlock("entry"))
	for _, bits := range []uint64{1 << 63, 0x7ff80000000000fa, 0x7ff0000000000000} {
		b.Const(ir.Float, math.Float64frombits(bits))
	}
	b.Return(nil)
	p, err := Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	data := artifact(t, p)
	q, err := Load(data)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(artifact(t, q), data) {
		t.Fatal("floating-point payload changed")
	}
}
