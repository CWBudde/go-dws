package mathlib

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

func declaration(name string, result ir.Type, params ...ir.Type) *ir.Function {
	fn := &ir.Function{Name: name, Return: result, Builtin: true}
	for _, typ := range params {
		fn.AddParam("", typ)
	}
	return fn
}

func TestCallRejectsInvalidSignatures(t *testing.T) {
	for _, fn := range []*ir.Function{
		{Name: "random", Return: ir.Float},
		{Name: "odd", Return: ir.Bool, Builtin: true, Params: []*ir.Value{nil}},
		declaration("Math.sin", ir.Float, ir.Float),
		declaration("sin); fail(); //", ir.Float, ir.Float),
		declaration("Abs", ir.Float, ir.Int),
		declaration("Min", ir.Int, ir.Int, ir.Float),
		declaration("MaxInt", ir.Int, ir.Int),
		declaration("Factorial", ir.Int, ir.String),
		declaration("Random", ir.Int),
		declaration("RandG", ir.Float, ir.Float),
		declaration("RandG", ir.Float, ir.Int, ir.Int),
		declaration("LogN", ir.Float, ir.Float),
		declaration("ClampInt", ir.Int, ir.Int, ir.Int, ir.Float),
		declaration("TestBit", ir.Int, ir.Int, ir.Int),
		declaration("IsPrime", ir.Bool, ir.Float),
	} {
		if expr, ok := Call(fn, make([]string, len(fn.Params)), token.Position{}); ok || expr != "" {
			t.Errorf("%s emitted %q for unsupported signature", fn.Name, expr)
		}
	}
	if _, ok := Call(declaration("odd", ir.Bool, ir.Int), nil, token.Position{}); ok {
		t.Error("accepted a missing argument")
	}
}

func TestCallRuntime(t *testing.T) {
	const (
		i = ir.Int
		f = ir.Float
		b = ir.Bool
		v = ir.Variant
	)
	var body strings.Builder
	for _, tc := range []struct {
		fn         *ir.Function
		args, want string
	}{
		{declaration("aBs", i, i), "-9223372036854775808n", "-9223372036854775808n"},
		{declaration("Float.Mod", f, f, f), "-1,0.5", "0"},
		{declaration("Abs", f, f), "-0", "0"},
		{declaration("Abs", v, v), "-3n", "3n"},
		{declaration("Round", i, v), "2.5", "2n"},
		{declaration("Round", i, v), "9007199254740993n", "9007199254740993n"},
		{declaration("Min", v, i, v), "4n,3.5", "3.5"},
		{declaration("Max", v, v, v), "5n,4n", "5n"},
		{declaration("Min", f, f, f), "NaN,-0", "-0"},
		{declaration("Min", i, i, i), "9007199254740993n,9007199254740992n", "9007199254740992n"},
		{declaration("Max", f, i, f), "2n,1.25", "2"},
		{declaration("CompareNum", i, i, f), "9007199254740993n,9007199254740992", "0n"},
		{declaration("CompareNum", i, f, f), "NaN,1", "1n"},
		{declaration("MaxInt", i), "", "2147483647n"},
		{declaration("MinInt", i), "", "-9223372036854775808n"},
		{declaration("ClampInt", i, i, i, i), "1n,5n,2n", "5n"},
		{declaration("PopCount", i, i), "-1n", "64n"},
		{declaration("Unsigned32", i, i), "-1n", "4294967295n"},
		{declaration("TestBit", b, i, i), "-1n,63n", "true"},
		{declaration("TestBit", b, i, i), "-1n,64n", "false"},
		{declaration("TestBit", b, i, i), "-1n,-1n", "false"},
		{declaration("Odd", b, i), "-3n", "true"},
		{declaration("Sign", i, f), "NaN", "0n"},
		{declaration("Gcd", i, i, i), "-42n,56n", "14n"},
		{declaration("Lcm", i, i, i), "0n,0n", "0n"},
		{declaration("Lcm", i, i, i), "9223372036854775807n,2n", "-2n"},
		{declaration("LeastFactor", i, i), "-1n", "0n"},
		{declaration("LeastFactor", i, i), "49n", "7n"},
		{declaration("IsPrime", b, i), "1n", "false"},
		{declaration("IsPrime", b, i), "17n", "true"},
		{declaration("Factorial", i, i), "20n", "2432902008176640000n"},
		{declaration("IntPower", f, f, i), "2,-3n", "0.125"},
		{declaration("IntPower", f, f, i), "-1,9007199254740993n", "-1"},
		{declaration("Power", f, f, f), "1,NaN", "1"},
		{declaration("Power", f, f, f), "-1,Infinity", "1"},
		{declaration("Frac", f, f), "-2.5", "-0.5"},
		{declaration("Floor", i, f), "-1.5", "-2n"},
		{declaration("Ceil", i, f), "Infinity", "-9223372036854775808n"},
		{declaration("LogN", f, f, f), "2,8", "3"},
		{declaration("ArcTan2", f, f, f), "0,-1", "Math.PI"},
		{declaration("Haversine", f, f, f, f, f), "0,0,0,180", "6371*Math.PI"},
		{declaration("IsInfinite", b, f), "NaN", "false"},
		{declaration("IsInfinite", b, f), "-Infinity", "true"},
		{declaration("SetRandSeed", ir.Void, i), "1234n", "undefined"},
		{declaration("RandSeed", i), "", "1234n"},
		{declaration("RandomInt", i, i), "1000000n", "47687n"},
		{declaration("RandomInt", i, i), "1000000n", "125347n"},
		{declaration("RandomInt", i, i), "1000000n", "903103n"},
		{declaration("SetRandSeed", ir.Void, i), "-1n", "undefined"},
		{declaration("RandSeed", i), "", "-1n"},
		{declaration("SetRandSeed", ir.Void, i), "88172645463325252n", "undefined"},
		{declaration("RandSeed", i), "", "0n"},
		{declaration("RandG", f, f, f), "7,0", "7"},
	} {
		expr := emit(t, tc.fn, tc.args)
		fmt.Fprintf(&body, "check(%q, %s, %s);\n", expr, expr, tc.want)
	}
	for _, tc := range []struct {
		fn            *ir.Function
		args, message string
	}{
		{declaration("Abs", v, v), "true", "Abs() expects Integer or Float, got VARIANT"},
		{declaration("Round", i, v), "'bad'", "Round() expects Integer or Float as argument, got STRING"},
		{declaration("Round", i, v), "$variantNil", "Round() expects Integer or Float as argument, got NIL"},
		{declaration("Max", v, v, i), "true,3n", "Max() expects Integer or Float arguments, got BOOLEAN and INTEGER"},
		{declaration("Factorial", i, i), "-1n", "Factorial() expects non-negative integer, got -1"},
		{declaration("Factorial", i, i), "21n", "Factorial() overflow: 21! is too large for Integer"},
		{declaration("Ln", f, f), "-2", "Ln() of non-positive number (-2.000000)"},
		{declaration("LogN", f, f, f), "1,2", "LogN() base must be positive and not equal to 1, got 1.000000"},
		{declaration("LogN", f, f, f), "1,-1", "LogN() second argument must be positive, got -1.000000"},
		{declaration("CoTan", f, f), "0", "CoTan() undefined at x=0.000000 (division by zero)"},
		{declaration("ArcTanh", f, f), "-1", "ArcTanh() argument must be in (-1, 1), got -1.000000"},
		{declaration("ArcSin", f, f), "2", "ArcSin() argument must be in [-1, 1], got 2.000000"},
		{declaration("RandomInt", i, i), "0n", "RandomInt() expects max > 0, got 0"},
	} {
		fmt.Fprintf(&body, "fault(() => %s, %q);\n", emit(t, tc.fn, tc.args), tc.message)
	}
	runNode(t, body.String())
}

func emit(t *testing.T, fn *ir.Function, args string) string {
	t.Helper()
	var actual []string
	if args != "" {
		actual = strings.Split(args, ",")
	}
	expr, ok := Call(fn, actual, token.Position{Line: 4, Column: 9})
	if !ok {
		t.Fatalf("unsupported call %s(%s)", fn.Name, args)
	}
	return expr
}

func runNode(t *testing.T, body string) {
	t.Helper()
	const harness = `
"use strict";
class $ScriptError extends Error {
  constructor(msg, line, column) { super(msg); this.line = line; this.column = column; }
}
function check(expr, got, want) {
  if (!Object.is(got, want)) throw new Error(expr + " got " + String(got) + ", want " + String(want));
}
function fault(run, want) {
  try { run(); } catch (e) {
    if (!(e instanceof $ScriptError) || e.line !== 4 || e.column !== 9 || e.message !== want) throw e;
    return;
  }
  throw new Error("expected error " + want);
}
`
	scalar, err := os.ReadFile("../runtime.js")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-")
	cmd.Stdin = strings.NewReader(harness + string(scalar) + "\n" + Runtime() + "\n" + body)
	if output, err := cmd.CombinedOutput(); err != nil || len(output) != 0 {
		t.Fatalf("node: %v\n%s", err, output)
	}
}
