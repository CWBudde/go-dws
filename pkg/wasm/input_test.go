//go:build js && wasm

package wasm

import (
	"strings"
	"syscall/js"
	"testing"
)

func TestWASMInputCallback(t *testing.T) {
	ctx, err := newContext()
	if err != nil {
		t.Fatal(err)
	}
	dws := ctx.jsObject()
	t.Cleanup(func() { dws.Call("dispose") })

	var failures []js.Value
	listener := js.FuncOf(func(_ js.Value, args []js.Value) any {
		failures = append(failures, args[0])
		return nil
	})
	t.Cleanup(listener.Release)
	dws.Call("on", "error", listener)
	checkSuccess(t, dws.Call("eval", "PrintLn(42);"), len(failures))

	const source = "Print('before:'); PrintLn(ReadLine());"
	program := dws.Call("compile", source)
	if !program.Get("success").Truthy() {
		t.Fatalf("ReadLine compile failed: %s", program.Get("message"))
	}

	for _, tc := range []struct {
		name, body, detail string
	}{
		{"missing", "", "no input callback"},
		{"invalid result", "return 42;", "string"},
		{"throwing getter", "return {get then() { throw 'unsafe'; }};", "string"},
		{"exception", "throw new Error('device failed');", "device failed"},
		{"fulfilled", "return Promise.resolve('late');", "Promise"},
		{"rejected", "return Promise.reject('failed');", "Promise"},
		{"pending", "return new Promise(() => {});", "Promise"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.body != "" {
				dws.Call("on", "input", jsFunction(tc.body))
			}
			failures = nil
			failure := failedResultError(t, dws.Call("run", program), "before:")
			expectError(t, failure, "RuntimeError")
			message := failure.Get("message").String()
			if !strings.Contains(message, "input") || !strings.Contains(message, tc.detail) {
				t.Errorf("error %q lacks input detail %q", message, tc.detail)
			}
			if len(failures) != 1 || !failures[0].Equal(failure) {
				t.Errorf("got %d error callbacks, want one with the returned Error", len(failures))
			}
		})
	}

	t.Run("init empty", func(t *testing.T) {
		dws.Call("init", map[string]any{"onInput": jsFunction("return '';")})
		checkInputOutput(t, dws.Call("run", program), "before:\n")
	})

	t.Run("nested eval", func(t *testing.T) {
		var nested js.Value
		var prompts []js.Value
		read := js.FuncOf(func(_ js.Value, args []js.Value) any {
			prompts = append(prompts, args...)
			nested = dws.Call("eval", "PrintLn('inner');")
			return "outer"
		})
		t.Cleanup(read.Release)
		dws.Call("on", "input", read)
		outer := dws.Call("eval", source)
		if len(prompts) != 1 || !prompts[0].Equal(js.ValueOf("")) {
			t.Fatalf("input arguments = %v, want one empty prompt", prompts)
		}
		checkInputOutput(t, nested, "inner\n")
		checkInputOutput(t, outer, "before:outer\n")
	})
}

func checkInputOutput(t *testing.T, result js.Value, want string) {
	t.Helper()
	if !result.Get("success").Truthy() || result.Get("output").String() != want {
		t.Fatalf("output %q, error %v, want %q", result.Get("output"), result.Get("error"), want)
	}
}
