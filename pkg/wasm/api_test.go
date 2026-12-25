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
	var output string
	listener := js.FuncOf(func(_ js.Value, args []js.Value) any {
		output += args[0].String()
		return nil
	})
	t.Cleanup(listener.Release)
	dws.Call("on", "output", listener)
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
	if output != "42\n" {
		t.Fatalf("release cycles changed output to %q", output)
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

func TestWASMErrorContract(t *testing.T) {
	ctx, err := newContext()
	if err != nil {
		t.Fatal(err)
	}
	dws := ctx.jsObject()
	t.Cleanup(func() { dws.Call("dispose") })

	var calls []js.Value
	listener := js.FuncOf(func(_ js.Value, args []js.Value) any {
		calls = append(calls, args[0])
		return nil
	})
	t.Cleanup(listener.Release)
	if got := dws.Call("on", "error", listener); !got.IsNull() {
		t.Fatalf("on returned %v", got)
	}
	checkSuccess(t, dws.Call("eval", "PrintLn(42);"), len(calls))

	// The first diagnostic is a hint at 1:19. Only the error at 2:22 is relevant.
	const malformed = "procedure Before; cdecl; begin end;\nprocedure P; inline; export; begin Bad; end;"
	const failing = "PrintLn('before'); raise Exception.Create('stop');"
	program := dws.Call("compile", failing)
	for _, tc := range []struct {
		method, source, kind, output string
	}{
		{"compile", malformed, "CompileError", ""},
		{"eval", malformed, "CompileError", ""},
		{"run", failing, "RuntimeError", "before\n"},
		{"eval", failing, "RuntimeError", "before\n"},
	} {
		t.Run(tc.method+"/"+tc.kind, func(t *testing.T) {
			// Compare against the complete underlying Go error, including all diagnostics.
			_, want := ctx.engine.Eval(tc.source)
			if want == nil {
				t.Fatal("negative control unexpectedly succeeded")
			}
			arg := js.ValueOf(tc.source)
			if tc.method == "run" {
				arg = program
			}
			calls = nil
			got := dws.Call(tc.method, arg)
			if tc.method != "compile" {
				got = failedResultError(t, got, tc.output)
			}
			expectError(t, got, tc.kind)
			if len(calls) != 1 || !calls[0].Equal(got) {
				t.Errorf("got %d error callbacks, want one with the returned Error", len(calls))
			}
			checkScriptDiagnostic(t, got, tc.source, want)
		})
	}

	t.Run("invalid arguments", func(t *testing.T) {
		calls = nil
		for _, method := range []string{"compile", "eval"} {
			expectError(t, dws.Call(method), "ArgumentError")
			expectError(t, dws.Call(method, 123), "ArgumentError")
		}
		checkStaleProgram(t, dws, js.ValueOf(map[string]any{"id": 999}))
		if len(calls) != 0 {
			t.Fatalf("invalid calls triggered %d error callbacks", len(calls))
		}
	})

	t.Run("listener exception", func(t *testing.T) {
		dws.Call("on", "error", jsFunction("throw 'listener failed';"))
		result := dws.Call("eval", malformed)
		if result.Type() != js.TypeObject {
			t.Fatalf("listener exception replaced failed result with %v", result)
		}
		expectError(t, result.Get("error"), "CompileError")
	})

	t.Run("recovery", func(t *testing.T) {
		calls = nil
		dws.Call("on", "error", listener)
		dws.Call("on", "output", jsFunction("throw null;"))
		expectError(t, dws.Call("eval", "PrintLn(42);"), "InternalError")
		got := failedResultError(t, dws.Call("run", program), "before\n")
		expectError(t, got, "RuntimeError")
		if len(calls) != 1 || !calls[0].Equal(got) {
			t.Errorf("output exception changed the script error or event count (%d)", len(calls))
		}
	})

	t.Run("Go panic", func(t *testing.T) {
		checkBindingRecovery(t, ctx, dws)
	})
}

func checkSuccess(t *testing.T, good js.Value, events int) {
	t.Helper()
	if !good.Get("success").Truthy() || good.Get("output").String() != "42\n" || !good.Get("error").IsUndefined() || events != 0 {
		t.Fatalf("success control returned %v and %d error events", good, events)
	}
}

func expectError(t *testing.T, got js.Value, kind string) {
	t.Helper()
	if !got.InstanceOf(js.Global().Get("Error")) || got.Get("type").String() != kind || !got.Get("message").Truthy() {
		t.Fatalf("got %v, want Error of type %s with a message", got, kind)
	}
}

func failedResultError(t *testing.T, result js.Value, output string) js.Value {
	t.Helper()
	if !result.Get("success").Equal(js.ValueOf(false)) || result.Get("output").String() != output ||
		result.Get("executionTime").Type() != js.TypeNumber {
		t.Fatalf("bad failure result: %v, output %q", result, result.Get("output"))
	}
	return result.Get("error")
}

func checkScriptDiagnostic(t *testing.T, got js.Value, source string, want error) {
	t.Helper()
	if got.Get("message").String() != want.Error() {
		t.Errorf("message = %q, want %q", got.Get("message"), want)
	}
	if got.Get("type").String() == "CompileError" {
		if got.Get("source").String() != source || !got.Get("line").Equal(js.ValueOf(2)) || !got.Get("column").Equal(js.ValueOf(22)) {
			t.Errorf("got source %q at %v:%v, want malformed source at 2:22", got.Get("source"), got.Get("line"), got.Get("column"))
		}
	} else if !got.Get("line").IsUndefined() || !got.Get("column").IsUndefined() {
		t.Error("runtime error contains a fabricated location")
	}
}

func checkBindingRecovery(t *testing.T, ctx *Context, dws js.Value) {
	t.Helper()
	// Exercise recovery at the actual JS binding without relying on an engine bug.
	fail := func(*Context, []js.Value) any { panic("test panic") }
	ctx.bindMethod(dws, "panic", fail)
	expectError(t, dws.Call("panic"), "InternalError")
	ctx.bindMethod(dws, "init", fail)
	promise := dws.Call("init")
	if !promise.InstanceOf(js.Global().Get("Promise")) {
		t.Fatalf("init returned %v, want a rejected Promise", promise)
	}
	settled := make(chan js.Value, 1)
	onReject := js.FuncOf(func(_ js.Value, args []js.Value) any {
		settled <- args[0]
		return nil
	})
	defer onReject.Release()
	onResolve := js.FuncOf(func(_ js.Value, _ []js.Value) any {
		settled <- js.Undefined()
		return nil
	})
	defer onResolve.Release()
	promise.Call("then", onResolve, onReject)
	expectError(t, <-settled, "InternalError")
}
