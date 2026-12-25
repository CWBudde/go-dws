//go:build js && wasm

package wasm

import (
	"syscall/js"
	"testing"
)

func TestReleaseProgram(t *testing.T) {
	ctx, err := newContext()
	if err != nil {
		t.Fatal(err)
	}
	dws := ctx.jsObject()
	t.Cleanup(func() {
		dws.Call("dispose")
		if len(ctx.programs) != 0 || len(ctx.funcRefs) != 0 {
			t.Errorf("dispose left %d programs and %d functions", len(ctx.programs), len(ctx.funcRefs))
		}
	})

	checkLive := func(want int) {
		t.Helper()
		if got := len(ctx.programs); got != want {
			t.Fatalf("live programs = %d, want %d", got, want)
		}
	}
	checkLive(0)
	survivor := dws.Call("compile", "PrintLn(42);")
	checkLive(1)
	checkSurvivor := func() {
		t.Helper()
		result := dws.Call("run", survivor)
		if !result.Get("success").Truthy() || result.Get("output").String() != "42\n" {
			t.Fatalf("surviving program failed: %v, output %q", result, result.Get("output"))
		}
	}
	checkSurvivor()
	if got := dws.Get("release").Type(); got != js.TypeFunction {
		t.Fatalf("typeof dws.release = %s, want function", got)
	}

	baseline := len(ctx.programs)
	lastID := survivor.Get("id").Int()
	for i := 0; i < 32; i++ {
		handle := dws.Call("compile", "PrintLn(99);")
		if !handle.Get("success").Truthy() {
			t.Fatalf("cycle %d: compile failed: %v", i, handle)
		}
		checkLive(baseline + 1)
		id := handle.Get("id").Int()
		if id <= lastID {
			t.Fatalf("cycle %d: program ID %d did not advance past %d", i, id, lastID)
		}
		lastID = id
		if got := dws.Call("release", handle); !got.IsNull() {
			t.Fatalf("cycle %d: release returned %v, want null", i, got)
		}
		checkLive(baseline)
		checkStaleProgram(t, dws, handle)
	}
	checkLive(baseline)
	if got := ctx.outputBuffer.String(); got != "42\n" {
		t.Fatalf("release cycles changed output to %q", got)
	}
	checkSurvivor()
}

func checkStaleProgram(t *testing.T, dws, handle js.Value) {
	t.Helper()
	for _, method := range []string{"run", "release"} {
		got := dws.Call(method, handle)
		if !got.InstanceOf(js.Global().Get("Error")) || got.Get("type").String() != "ProgramError" {
			t.Fatalf("%s on stale handle %v returned %v, want ProgramError", method, handle.Get("id"), got)
		}
	}
}
