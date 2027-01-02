package hosttest

import (
	"fmt"
	"io"
	"maps"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

// UdwsFunctionsTests runs with strict hints. The public embedding API
// additionally reports every lowercase reference to a TVector field.
func vectorCaseHints() string {
	var hints []string
	for _, p := range []struct {
		field        string
		line, column int
	}{
		{"x", 16, 15}, {"y", 17, 15}, {"z", 21, 16}, {"z", 22, 16},
		{"y", 34, 23}, {"y", 34, 47}, {"y", 35, 11}, {"x", 36, 28},
		{"x", 36, 54}, {"x", 37, 14}, {"x", 37, 28}, {"x", 37, 47},
		{"x", 39, 36}, {"y", 39, 43}, {"x", 44, 38}, {"y", 44, 45},
	} {
		hints = append(hints, fmt.Sprintf("Hint: %q does not match case of declaration (%q) [line: %d, column: %d]",
			p.field, strings.ToUpper(p.field), p.line, p.column))
	}
	return strings.Join(hints, "\n")
}

func TestNumericCompatibility(t *testing.T) {
	checks := ordinaryControls(t, controlGroup{"FunctionsMath", 40}, controlGroup{"OperatorOverloadPass", 8}, controlGroup{"OperatorOverloadFail", 6})
	names := slices.Sorted(maps.Keys(numericLibraries))
	if len(names) != 3 {
		t.Fatalf("expected three numeric libraries, got %v", names)
	}
	for mask := range 1 << len(names) {
		var enabled []string
		for i, suite := range names {
			if mask&(1<<i) != 0 {
				enabled = append(enabled, numericLibraries[suite].name)
			}
		}
		t.Run(fmt.Sprintf("%03b_%s", mask, strings.Join(enabled, "+")), func(t *testing.T) {
			// FunctionsMath/random calls Randomize. Grant just a fixed clock
			// alongside the selected units. No network or file access is needed.
			e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil),
				dwscript.WithPlatform(fixtureconfig.NewScriptClock()),
				dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: enabled, Clock: true}))
			if err != nil {
				t.Fatal(err)
			}
			for i, suite := range names {
				if mask&(1<<i) != 0 {
					if err := numericLibraries[suite].register(e); err != nil {
						t.Fatal(err)
					}
				}
			}
			for _, c := range checks {
				t.Run(c.name, func(t *testing.T) { c.check(t, e) })
			}
		})
	}
}

type controlledPlatform struct {
	*fixtureconfig.ScriptClock
	seed byte
}

func (p controlledPlatform) NewBigIntegerRandomSource() io.Reader {
	return rand.NewChaCha8([32]byte{p.seed})
}

func TestNumericRandomDrivers(t *testing.T) {
	lib := numericLibraries["BigInteger"]
	for _, name := range []string{"random", "rabin_miller"} {
		d := fixture(t, "BigInteger/"+name)
		for _, seed := range []byte{0, 1, 42, 255} {
			t.Run(fmt.Sprintf("%s/seed_%d", name, seed), func(t *testing.T) {
				e, err := lib.engine(seed, lib.name)
				if err != nil {
					t.Fatal(err)
				}
				if got := execute(d, e); got.state != matched {
					t.Fatalf("%s: %s", got.state, got.detail)
				}
			})
		}
	}
}

func TestNumericRoutineReferences(t *testing.T) {
	for _, tc := range []struct{ suite, signature, name, input, want string }{
		{"FunctionsMathComplex", "function(n:Integer):Integer", "Abs", "-3", "3\n"},
		{"FunctionsMathComplex", "function(n:Float):Float", "Abs", "-0.5", "0.5\n"},
		{"BigInteger", "function(n:Integer):Boolean", "Odd", "3", "True\n"},
		{"BigInteger", "function(n:Integer):Boolean", "IsPrime", "29", "True\n"},
	} {
		// Odd and IsPrime require @ in the ordinary language.
		forms := []string{"@"}
		if tc.suite == "FunctionsMathComplex" {
			forms = append(forms, "")
		}
		for _, addr := range forms {
			for _, enabled := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s%s_%s_%t", addr, tc.name, tc.signature, enabled), func(t *testing.T) {
					lib := numericLibraries[tc.suite]
					e, err := offline([]string{lib.name})
					if err != nil {
						t.Fatal(err)
					}
					if enabled {
						if err := lib.register(e); err != nil {
							t.Fatal(err)
						}
					}
					source := fmt.Sprintf("type F=%s; var fn:F:=%s%s; PrintLn(fn(%s));", tc.signature, addr, tc.name, tc.input)
					r, err := e.Eval(source)
					if err != nil || r.Output != tc.want {
						t.Fatalf("%s: %+v, %v, want %q", source, r, err, tc.want)
					}
				})
			}
		}
	}
}

func TestInferredNumericCallbacks(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		e, err := offline([]string{"System.MathComplex", "System.BigIntegers"})
		if err != nil {
			t.Fatal(err)
		}
		if enabled {
			for _, suite := range []string{"FunctionsMathComplex", "BigInteger"} {
				if err = numericLibraries[suite].register(e); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, tc := range []struct{ source, want string }{
			{"var f:=Abs; PrintLn(f(-3));", "3\n"},
			{"var f:=@Abs; PrintLn(f(-1.5));", "1.5\n"},
			{"var f:=@Odd; PrintLn(f(5));", "True\n"},
			{"var f:=@IsPrime; PrintLn(f(13));", "True\n"},
			{"function Apply(f:function(x:Integer):Integer):Integer; begin Result:=f(-42) end; PrintLn(Apply(Abs));", "42\n"},
			{"function Abs(n:Integer):Integer; overload; begin Result:=9 end; type F=function(n:Integer):Integer; var cb:F:=@Abs; PrintLn(cb(1));", "9\n"},
		} {
			if r, err := e.Eval(tc.source); err != nil || r.Output != tc.want {
				t.Errorf("enabled=%t %s: %+v, %v, want %q", enabled, tc.source, r, err, tc.want)
			}
		}
		if enabled {
			const src = `type F=function(n:TComplex):Float; var fn:F:=Abs; PrintLn(fn(Complex(3,4)));
type G=function(n:BigInteger):Boolean; var test:G:=@Odd; PrintLn(test(BigInteger(5)));`
			if r, err := e.Eval(src); err != nil || r.Output != "5\nTrue\n" {
				t.Errorf("script overloads: %+v, %v", r, err)
			}
		}
	}
}
