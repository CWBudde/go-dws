package jsexec

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/ir"
)

func printModule(s string) *ir.Module {
	m := new(ir.Module)
	fn := m.AddFunction("$program", ir.Void)
	printFn := m.AddFunction("Print", ir.Void)
	printFn.Builtin = true
	printFn.AddParam("s", ir.String)
	b := ir.NewBuilder(fn.AddBlock("entry"))
	b.Call(printFn, b.Const(ir.String, s))
	b.Return(nil)
	return m
}

func TestCompile_Artifacts(t *testing.T) {
	target := Target()
	if target.Name != "js" || target.HostFiles {
		t.Fatalf("unexpected target %+v", target)
	}
	t.Chdir(t.TempDir())
	if err := os.Mkdir("build", 0700); err != nil {
		t.Fatal(err)
	}
	// The relative build directory and the two run directories all differ.
	const want = "a\x00b\r\n𠀀"
	p, err := target.Compile(t.Context(), printModule(want), "build")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := target.Compile(t.Context(), printModule("other"), "build"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		res, err := p.Run(t.Context(), t.TempDir())
		if err != nil || res.Failure != nil || res.Output != want {
			t.Fatalf("got %+v, %v, want %q", res, err, want)
		}
	}
}

func TestCompile_Failure(t *testing.T) {
	m := printModule("")
	m.Functions[1].Name = "unavailable"
	target := Target()
	dir := t.TempDir()
	if p, err := target.Compile(t.Context(), m, dir); p != nil || !errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("unsupported program: %v, %v", p, err)
	}
	if p, err := target.Compile(t.Context(), nil, dir); p != nil || err == nil || errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("invalid graph: %v, %v", p, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if p, err := target.Compile(ctx, printModule(""), dir); p != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled: %v, %v", p, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatalf("failed compile left %v, %v", entries, err)
	}
}

func TestVerifyEmission(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, src := range []string{"", "  \t\n", "(() => { broken( })();"} {
		if err := verifyEmission([]byte(src)); err == nil {
			t.Fatalf("invalid emission %q scored", src)
		}
	}
	src, err := js.EmitForUJSCodeGen(printModule("ok"))
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyEmission(src); err != nil {
		t.Fatal(err)
	}
}

func TestCompileFixture_Transforms(t *testing.T) {
	const code = `
type TSpeaker = class
 procedure Speak; virtual; begin Print('voice'); end;
end;
procedure Never; begin Print('dead-routine'); end;
procedure Active; begin PrintLn(12346-5); PrintLn(HexToInt('FF')); end;
var o:=new TSpeaker; o.Speak; Active;`
	for _, p := range fixtureconfig.JavaScriptProfiles() {
		t.Run(p.Name, func(t *testing.T) {
			dir := t.TempDir()
			result := p.Analyze("SimpleScripts/test.pas", code)
			if _, err := CompileFixture(t.Context(), result, dir, p); err != nil {
				t.Fatal(err)
			}
			files, err := filepath.Glob(filepath.Join(dir, "*.js"))
			if err != nil || len(files) != 1 {
				t.Fatalf("generated files %v, %v", files, err)
			}
			src, err := os.ReadFile(files[0])
			if err != nil {
				t.Fatal(err)
			}
			for needle, want := range map[string]bool{
				".methods.set(":    !p.Devirtualize,
				"BigInt(parseInt(": p.InlineMagics,
				"12341n":           p.Optimize,
				"dead-routine":     !p.SmartLink,
				"fn_Active":        !p.Obfuscate,
			} {
				if bytes.Contains(src, []byte(needle)) != want {
					t.Errorf("want presence of %q = %t", needle, want)
				}
			}
		})
	}
}
