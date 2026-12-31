package dwscript

import (
	"fmt"
	"testing"
)

func checkBothModesOutput(t *testing.T, source, want string) {
	t.Helper()
	for _, strict := range []bool{false, true} {
		t.Run(fmt.Sprintf("compatibility=%t", strict), func(t *testing.T) {
			engine, err := New(WithOutput(nil), WithDWScriptCompatibility(strict))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil {
				t.Fatal(err)
			}
			if !result.Success || result.Output != want {
				t.Fatalf("run = %+v, want output %q", result, want)
			}
		})
	}
}
