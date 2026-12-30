//go:build llvm

package llvm

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/backend/llvm/toolchain"
	"github.com/llir/llvm/ir"
	"github.com/llir/llvm/ir/constant"
	"github.com/llir/llvm/ir/enum"
	"github.com/llir/llvm/ir/types"
	"github.com/llir/llvm/ir/value"
)

func nativeTestLayout() rt.Layout {
	return rt.Layout{Version: rt.Version, Types: []rt.Type{
		{}, {Kind: rt.Void}, {Kind: rt.Integer}, {Kind: rt.String},
		{Kind: rt.Class, Name: "Box", Fields: []rt.Field{{Type: 3}}, Interfaces: []rt.Implementation{{Type: 5}},
			Methods: []rt.Method{{Signature: 3, Slot: 5, Target: 4}}, Destructor: 2},
		{Kind: rt.Interface, Name: "IBox"}, {Kind: rt.ArrayKind, Elem: 5, Len: -1},
		{Kind: rt.Class, Name: "Exception"}, {Kind: rt.Class, Name: "EScriptError", Parent: 7},
	}, Functions: []rt.Function{
		{}, {Name: "main", Return: 1}, {Name: "Destroy", Params: []rt.ID{4}, Return: 1},
		{Name: "Get", Params: []rt.ID{5}, Return: 2, Abstract: true}, {Name: "Box.Get", Params: []rt.ID{4}, Return: 2},
	}}
}

// A standalone module exercises native -> Go -> native -> Go calls. It
// stores an interface in an array, recovers from a bounds error, then
// releases its last language owner by shrinking the array. Only the native
// destructor prints the string stored in the object.
func nativeProbe(t *testing.T, raise bool) *ir.Module {
	t.Helper()
	l := nativeTestLayout()
	data, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	m := ir.NewModule()
	api := declareRuntime(m)
	i := func(n int64) *constant.Int { return constant.NewInt(types.I32, n) }
	w := func(n int64) *constant.Int { return constant.NewInt(types.I64, n) }
	blob := func(name, s string) constant.Constant {
		g := m.NewGlobalDef(name, constant.NewCharArrayFromString(s))
		return constant.NewBitCast(g, types.I8Ptr)
	}
	cb := m.NewFunc("cb", types.I64, ir.NewParam("id", types.I32), ir.NewParam("args", types.I64Ptr))
	b := cb.NewBlock("entry")
	call := func(name string, args ...value.Value) *ir.InstCall { return b.NewCall(api[name], args...) }
	call("DWSEnter", cb.Params[0], i(2), b.NewAlloca(types.I64))
	self := b.NewLoad(types.I64, cb.Params[1])
	field := call("DWSField", i(1), self, i(4), i(0))
	call("DWSWrite", call("DWSLoad", i(2), field, i(3)))
	b.NewRet(call("DWSLeave", w(0), i(0)))

	main := m.NewFunc("main", types.I32)
	b = main.NewBlock("entry")
	marker := b.NewAlloca(types.I64)
	init := call("DWSInit", blob("layout", string(data)), w(int64(len(data))), constant.NewBitCast(cb, types.I8Ptr), w(toolchain.StackReserve))
	start, bad := main.NewBlock("start"), main.NewBlock("bad")
	b.NewCondBr(b.NewICmp(enum.IPredEQ, init, i(0)), start, bad)
	bad.NewRet(i(3))
	b = start
	call("DWSEnter", i(1), i(16), marker)
	o := call("DWSObject", i(1), i(4))
	call("DWSRetain", o)
	view := call("DWSCast", i(2), o, i(5), i(0))
	call("DWSRetain", view)
	target := call("DWSResolve", view, i(3), i(5), i(1))
	ok := main.NewBlock("dispatch")
	b.NewCondBr(b.NewICmp(enum.IPredEQ, target, i(4)), ok, bad)
	b = ok
	text := "a\x00😀"
	a := call("DWSText", i(3), blob("a", text), w(int64(len(text))))
	bang := call("DWSText", i(4), blob("b", "!"), w(1))
	msg := call("DWSConcat", i(5), a, bang)
	field = call("DWSField", i(6), o, i(4), i(0))
	call("DWSStore", field, i(3), msg)
	array := call("DWSArray", i(7), i(6), w(1))
	call("DWSRetain", array)
	at := call("DWSIndex", i(8), array, w(0))
	call("DWSStore", at, i(5), view)
	call("DWSRelease", view)
	call("DWSRelease", o)
	call("DWSSite", i(9), i(12))
	call("DWSIndex", i(9), array, w(1))
	caught := main.NewBlock("catch")
	b.NewCondBr(b.NewICmp(enum.IPredNE, call("DWSPending"), i(0)), caught, bad)
	b = caught
	ex := call("DWSTake", i(10))
	// A bounds fault uses a named built-in class. Check both the exact
	// handler and its ancestor through the actual archive ABI.
	bounds := main.NewBlock("bounds")
	both := b.NewAnd(call("DWSExceptionIs", ex, i(8)), call("DWSExceptionIs", ex, i(7)))
	b.NewCondBr(b.NewICmp(enum.IPredNE, both, i(0)), bounds, bad)
	b = bounds
	class := call("DWSClassOf", i(11), o)
	explicit := call("DWSException", i(12), class, bang)
	call("DWSRaise", explicit)
	e := call("DWSTake", i(13))
	matched := main.NewBlock("typed")
	b.NewCondBr(b.NewICmp(enum.IPredNE, call("DWSExceptionIs", e, i(4)), i(0)), matched, bad)
	b = matched
	call("DWSWrite", call("DWSExceptionClass", i(14), e))
	call("DWSWrite", call("DWSExceptionMessage", i(15), e))
	call("DWSResize", array, w(0))
	call("DWSRelease", array)
	if raise {
		call("DWSRaise", ex)
	}
	call("DWSLeave", w(0), i(0))
	b.NewRet(call("DWSFinish"))
	return m
}

func TestRuntimeLink(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	dir := t.TempDir()
	// An embedding application's workspace must not affect the runtime module.
	t.Setenv("GOWORK", filepath.Join(dir, "not-a-workspace"))
	t.Chdir(t.TempDir())
	archive, err := BuildRuntime(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, raise := range []bool{false, true} {
		exe, err := archive.Link(ctx, dir, nativeProbe(t, raise))
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.CommandContext(ctx, exe)
		cmd.Dir = t.TempDir()
		cmd.Env = []string{"PATH=" + cmd.Dir}
		var diagnostics strings.Builder
		cmd.Stderr = &diagnostics
		out, err := cmd.Output()
		if string(out) != "Box!a\x00😀!" {
			t.Fatalf("out = %q, err = %v, stderr %q", out, err, diagnostics.String())
		}
		if !raise {
			if err != nil || diagnostics.Len() != 0 {
				t.Fatal(err, diagnostics.String())
			}
		} else if err == nil || cmd.ProcessState.ExitCode() != 1 || !strings.Contains(diagnostics.String(), `"line":9,"column":12`) || !strings.Contains(diagnostics.String(), "Upper bound exceeded! Index 1") {
			t.Fatal(err, diagnostics.String())
		}
	}
	if _, err := BuildRuntime(ctx, filepath.Join(dir, "missing")); !os.IsNotExist(err) {
		t.Fatalf("missing root: %v", err)
	}
	cancel()
	if _, err := BuildRuntime(ctx, dir); err != context.Canceled {
		t.Fatalf("canceled: %v", err)
	}
}
