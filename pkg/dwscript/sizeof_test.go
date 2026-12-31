package dwscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestSizeOfSpecial(t *testing.T) {
	// TCornerCasesTests.SizeOfSpecial measures Variant slots.
	const upstream = `Print(SizeOf(1));
Print(SizeOf("hello"));
var t : array [0..1] of Integer;
Print(SizeOf(t));`
	for _, tt := range []struct{ name, source, want string }{
		{"upstream", upstream, "112"},
		{"unevaluated", `var calls := 0;
function F: Integer; begin Inc(calls); Result := 9 end;
Print(sIzEoF(F())); Print(calls); Print(F()); Print(calls);`, "1091"},
		{"control", `var t: array [0..1] of Integer; Print(Length(t));`, "2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkSizeOfOutput(t, tt.source, tt.want)
		})
	}
}

func TestSizeOfUncheckedNeverEvaluates(t *testing.T) {
	engine, err := New(WithOutput(nil), WithTypeCheck(false))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`function F: Integer; begin Print('called'); Result := 1 end;
Print(SizeOf(F()));`)
	if err == nil || !strings.Contains(err.Error(), "SizeOf requires a statically checked operand") || result == nil || result.Output != "" {
		t.Fatalf("run = %+v, error = %v", result, err)
	}
}

func checkSizeOfOutput(t *testing.T, source, want string) {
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
