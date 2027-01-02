package hosttest

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/biginteger"
	"github.com/cwbudde/go-dws/pkg/dwscript/math3d"
	"github.com/cwbudde/go-dws/pkg/dwscript/mathcomplex"
)

type numericLibrary struct {
	register func(*dwscript.Engine) error
	name     string
}

var numericLibraries = map[string]numericLibrary{
	"BigInteger":           {biginteger.Register, "System.BigIntegers"},
	"FunctionsMathComplex": {mathcomplex.Register, "System.MathComplex"},
	"FunctionsMath3D":      {math3d.Register, "System.Math3D"},
}

// Use a reproducible stream for the upstream statistical assertion. Each
// Run still gets a fresh reader, including both runs of the host gate.
func (lib numericLibrary) engine(seed byte, grants ...string) (*dwscript.Engine, error) {
	e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil),
		dwscript.WithPlatform(controlledPlatform{fixtureconfig.NewScriptClock(), seed}),
		dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: grants}))
	if err != nil {
		return nil, err
	}
	return e, lib.register(e)
}

func runNumeric(d driver) result {
	suite, _, _ := strings.Cut(d.name, "/")
	lib := numericLibraries[suite]
	e, err := lib.engine(0, lib.name)
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestNumericDrivers(t *testing.T) {
	for _, d := range allDrivers(t) {
		suite, _, _ := strings.Cut(d.name, "/")
		lib, ok := numericLibraries[suite]
		if !ok {
			continue
		}
		t.Run(d.name, func(t *testing.T) {
			// Use an ungranted compiler and a distinct, granted runner.
			// TestHostSuites checks the same drivers on a single engine.
			compiler, err := lib.engine(1)
			if err != nil {
				t.Fatal(err)
			}
			runner, err := lib.engine(42, lib.name)
			if err != nil {
				t.Fatal(err)
			}
			if got := executeOn(d, compiler, runner); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

func TestNumericScalarControl(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		lib := numericLibraries["FunctionsMathComplex"]
		e, err := offline([]string{lib.name})
		if err != nil {
			t.Fatal(err)
		}
		if enabled {
			if err := lib.register(e); err != nil {
				t.Fatal(err)
			}
		}
		d := driver{name: "scalar", source: "var x: Integer := Abs(-7); PrintLn(x); PrintLn(Abs(-0.25)); PrintLn(Abs(-3) div 2);", want: "7\n0.25\n1\n"}
		if got := execute(d, e); got.state != matched {
			t.Errorf("enabled=%t: %+v", enabled, got)
		}
	}
}

// A compiled program can be reused only with the same unit installed and
// granted on the running engine. Check denial before the first side effect.
func TestNumericGrants(t *testing.T) {
	for suite, lib := range numericLibraries {
		t.Run(suite, func(t *testing.T) {
			compiler, err := lib.engine(1)
			if err != nil {
				t.Fatal(err)
			}
			allowed, err := lib.engine(42, lib.name)
			if err != nil {
				t.Fatal(err)
			}
			absent, err := offline([]string{lib.name})
			if err != nil {
				t.Fatal(err)
			}
			p, err := compiler.Compile("Print('ran');")
			if err != nil {
				t.Fatal(err)
			}
			for _, e := range []*dwscript.Engine{compiler, absent} {
				if r, err := e.Run(p); err == nil || !strings.Contains(err.Error(), lib.name) || r != nil && r.Output != "" {
					t.Fatalf("denied: %+v, %v", r, err)
				}
			}
			if r, err := allowed.Run(p); err != nil || r.Output != "ran" {
				t.Fatalf("allowed: %+v, %v", r, err)
			}
		})
	}
}

func TestNumericMathDiagnostics(t *testing.T) {
	for _, suite := range []string{"FunctionsMath3D", "FunctionsMathComplex"} {
		lib := numericLibraries[suite]
		e, err := lib.engine(0, lib.name)
		if err != nil {
			t.Fatal(err)
		}
		d := driver{name: suite + "/control", setup: "UdwsFunctionsTests.pas", source: "var a:=1; PrintLn(--a);", want: "1\n"}
		if got := execute(d, e); got.state != mismatch {
			t.Errorf("%s unexpected compiler warning ignored: %+v", suite, got)
		}
		d.want = "Errors >>>>\nWarning: Operator \"--\" is ambiguous [line: 1, column: 21]\nResult >>>>\n1\n"
		if got := execute(d, e); got.state != matched {
			t.Errorf("%s expected compiler warning: %+v", suite, got)
		}
		if suite != "FunctionsMath3D" {
			continue
		}
		d.name = "FunctionsMath3D/death_star"
		d.source = "PrintLn(1);"
		d.want = "1\n"
		if got := execute(d, e); got.state != mismatch {
			t.Errorf("missing embedding hints: %+v", got)
		}
	}
}
