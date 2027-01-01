package js_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
)

func emitWith(t *testing.T, m *ir.Module, opts js.Options) string {
	t.Helper()
	code, err := js.EmitWithOptions(m, opts)
	if err != nil {
		t.Fatal(err)
	}
	return string(code)
}

func TestEmitWithOptions_RepeatedEmissions(t *testing.T) {
	m := checked(t, `
procedure Never; begin Print('dead-routine'); end;
procedure Active; begin PrintLn(12346-5); end;
Active;`, "")
	before := ir.Dump(m)
	plain := emit(t, m)
	options := []js.Options{
		{}, {Optimize: true}, {SmartLink: true}, {Obfuscate: true},
		{OptimizeForSize: true}, {InlineMagics: true}, {Devirtualize: true},
		{Optimize: true, SmartLink: true, Obfuscate: true, OptimizeForSize: true},
	}
	codes := make(map[js.Options]string)
	for _, o := range options {
		code := emitWith(t, m, o)
		execute(t, code, ".js", "12341\n", "")
		codes[o] = code
	}
	if plain != codes[js.Options{}] {
		t.Fatal("zero options changed the default artifact")
	}
	for i := len(options) - 1; i >= 0; i-- {
		o := options[i]
		if again := emitWith(t, m, o); again != codes[o] || ir.Dump(m) != before {
			t.Fatalf("changed artifact or module after %+v", o)
		}
	}
	for _, tc := range []struct {
		needle  string
		enabled js.Options
		present bool
	}{
		{"12341n", js.Options{Optimize: true}, true},
		{"dead-routine", js.Options{SmartLink: true}, false},
		{"fn_Active", js.Options{Obfuscate: true}, false},
	} {
		if strings.Contains(plain, tc.needle) == tc.present || strings.Contains(codes[tc.enabled], tc.needle) != tc.present {
			t.Errorf("%+v did not change %q", tc.enabled, tc.needle)
		}
	}
	if len(codes[js.Options{OptimizeForSize: true}]) >= len(plain) {
		t.Error("whitespace reduction did not shorten the script")
	}
}

func TestEmitWithOptions_DeadUnsupported(t *testing.T) {
	m := new(ir.Module)
	entry := ir.NewBuilder(m.AddFunction("start", ir.Void).AddBlock("entry"))
	unused := m.AddFunction("unused", ir.Void)
	body := ir.NewBuilder(unused.AddBlock("body"))
	body.Call(intrinsic(m, "absent", ir.Void))
	body.Return(nil)
	entry.Return(nil)
	before := ir.Dump(m)
	for _, opts := range []js.Options{{}, {SmartLink: true}, {Optimize: true}, {SmartLink: true}, {Obfuscate: true}} {
		code, err := js.EmitWithOptions(m, opts)
		if opts.SmartLink {
			if err != nil || bytes.Contains(code, []byte("fn_unused")) {
				t.Fatalf("dead code kept: %v", err)
			}
			execute(t, string(code), ".mjs", "", "")
		} else if !errors.Is(err, backend.ErrUnsupported) || code != nil {
			t.Fatalf("missing unsupported builtin or partial output: %v", err)
		}
		if ir.Dump(m) != before {
			t.Fatal("linking mutated the input")
		}
	}
	live := new(ir.Module)
	b := ir.NewBuilder(live.AddFunction("start", ir.Void).AddBlock("entry"))
	b.Call(intrinsic(live, "absent", ir.Void))
	b.Return(nil)
	if code, err := js.EmitWithOptions(live, js.Options{SmartLink: true}); code != nil || !errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("lost reachable builtin: %v", err)
	}
	// The entire input must pass verification even if a body is dead.
	unused.Blocks[0].Term = nil
	if code, err := js.EmitWithOptions(m, js.Options{SmartLink: true}); code != nil || err == nil || errors.Is(err, backend.ErrUnsupported) {
		t.Fatalf("accepted malformed input: %v", err)
	}
}

func TestEmitWithOptions_Host(t *testing.T) {
	m := checked(t, `type T = class(IInterface)
  destructor Destroy; override; begin PrintLn('released'); end;
end;
var x: IInterface := new T;
var v: Variant := x;
PrintLn(v);
PrintLn(1 div 0);`, "")
	const fault = "{\"message\":\"Division by zero\",\"line\":7,\"column\":11}\n"
	upstream, err := js.EmitForUJSCodeGen(m)
	if err != nil {
		t.Fatal(err)
	}
	execute(t, string(upstream), ".js", "[]\nreleased\n", fault)
	for _, opts := range []js.Options{{}, {Optimize: true, SmartLink: true, Obfuscate: true, OptimizeForSize: true}} {
		execute(t, emitWith(t, m, opts), ".js", "TInterfaceSymbol\nreleased\n", fault)
	}
}

func TestEmitWithOptions_Concurrent(t *testing.T) {
	m := checked(t, "procedure P; begin PrintLn(43-1); end; P;", "")
	before := ir.Dump(m)
	// All goroutines use the very same verified graph.
	for _, opts := range []js.Options{{}, {Optimize: true}, {SmartLink: true, Obfuscate: true}, {Optimize: true, OptimizeForSize: true}} {
		want := emitWith(t, m, opts)
		t.Run("emit", func(t *testing.T) {
			t.Parallel()
			for range 3 {
				if emitWith(t, m, opts) != want || ir.Dump(m) != before {
					t.Fatalf("concurrent emission changed %+v", opts)
				}
			}
		})
	}
}
