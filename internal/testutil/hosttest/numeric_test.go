package hosttest

import (
	"strings"
	"testing"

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

func runNumeric(d driver) result {
	suite, _, _ := strings.Cut(d.name, "/")
	lib := numericLibraries[suite]
	e, err := offline([]string{lib.name})
	if err == nil {
		err = lib.register(e)
	}
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestNumericDrivers(t *testing.T) {
	for _, d := range allDrivers(t) {
		suite, _, _ := strings.Cut(d.name, "/")
		if _, ok := numericLibraries[suite]; !ok {
			continue
		}
		if suite == "BigInteger" {
			switch d.name {
			case "BigInteger/basic_add", "BigInteger/basic_mul_mod", "BigInteger/negate", "BigInteger/float_cast",
				"BigInteger/bitlength", "BigInteger/bitset", "BigInteger/bittest", "BigInteger/popcnt",
				"BigInteger/blob", "BigInteger/blob_format", "BigInteger/blob_format2":
			default:
				continue
			}
		}
		t.Run(d.name, func(t *testing.T) {
			if got := runNumeric(d); got.state != matched {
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
			compiler, err := offline(nil)
			if err != nil {
				t.Fatal(err)
			}
			if err = lib.register(compiler); err != nil {
				t.Fatal(err)
			}
			allowed, err := offline([]string{lib.name})
			if err != nil {
				t.Fatal(err)
			}
			if err = lib.register(allowed); err != nil {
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
