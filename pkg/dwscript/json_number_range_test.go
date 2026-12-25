package dwscript

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestJSONNumberRange(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"JSON.Parse", "JSON.ParseUTF8", "ParseJSON"} {
		t.Run(method, func(t *testing.T) {
			const valid = `[1.25e2,-1e-2,-9223372036854775808,9223372036854775807,"1e400"]`
			const want = `[125,-0.01,-9223372036854775808,9223372036854775807,"1e400"]`
			result, err := engine.Eval(fmt.Sprintf("Print(JSON.Stringify(%s('%s')));", method, valid))
			if err != nil || !result.Success || result.Output != want {
				t.Fatalf("valid numbers: result=%+v err=%v, want %q", result, err, want)
			}
		})
	}

	for _, tt := range []struct{ method, input string }{
		{"JSON.Parse", "[1e400]"},
		{"JSON.ParseUTF8", "[1e400]"},
		{"ParseJSON", "[1e400]"},
		{"JSON.Parse", "-1e400"},
		{"JSON.Parse", `{"outer":[-1e400]}`},
		{"ParseJSON", `{"outer":[-1e400]}`},
		{"JSON.ParseFloatArray", "[1e400]"},
		{"JSON.ParseIntegerArray", "[1e400]"},
		{"JSON.ParseStringArray", "[1e400]"},
	} {
		t.Run(tt.method+"/"+tt.input, func(t *testing.T) {
			program, err := engine.Compile(fmt.Sprintf("Print(JSON.Stringify(%s('%s')));", tt.method, tt.input))
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			var runtimeErr *RuntimeError
			if !errors.As(err, &runtimeErr) || !strings.Contains(runtimeErr.Message, "JSON parse error:") ||
				!strings.Contains(runtimeErr.Message, "value out of range") || result.Success || result.Output != "" {
				t.Fatalf("result=%+v err=%v, want JSON range error and no output", result, err)
			}
		})
	}
}

func TestParseJSONDiagnostics(t *testing.T) {
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	// The standalone builtin decodes only the first value and reports syntax positions.
	result, err := engine.Eval("Print(JSON.Stringify(ParseJSON('[1e2] [2]')));")
	if err != nil || !result.Success || result.Output != "[100]" {
		t.Fatalf("first value: result=%+v err=%v, want [100]", result, err)
	}
	_, err = engine.Eval("Print(ParseJSON('[1,]'));")
	var runtimeErr *RuntimeError
	if !errors.As(err, &runtimeErr) || !strings.Contains(runtimeErr.Message, "JSON parse error: invalid JSON at line 1, column 5:") {
		t.Fatalf("syntax error = %v, want JSON parse error with position", err)
	}
}
