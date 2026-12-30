package js

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/token"
)

// Exercise emitted expressions in one Node process. Object.is distinguishes
// signed zero, BigInt and Number, and tests NaN without converting it to text.
func runScalarChecks(t *testing.T, body string) {
	t.Helper()
	const harness = `
"use strict";
const $checked = true;
class $ScriptError extends Error {
  constructor(msg, line, column) { super(msg); this.line = line; this.column = column; }
}
let output = "";
function $write(s) { output += s; }
function check(got, want) {
  if (!Object.is(got, want)) throw new Error("got " + String(got) + ", want " + String(want));
}
function fault(run, want) {
  try { run(); } catch (e) {
    if (!(e instanceof $ScriptError)) throw e;
    check(e.message, want);
    check(e.line, 4);
    check(e.column, 9);
    return;
  }
  throw new Error("expected error " + want);
}
`
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-")
	cmd.Stdin = strings.NewReader(harness + runtimeJS + "\n" + body)
	if output, err := cmd.CombinedOutput(); err != nil || len(output) != 0 {
		t.Fatalf("node: %v\n%s", err, output)
	}
}

func TestScalarExpressions(t *testing.T) {
	var body strings.Builder
	for _, tc := range []struct {
		x, y, want string
		from, to   ir.Type
		op         ir.Op
	}{
		{"9223372036854775807n", "1n", "-9223372036854775808n", ir.Int, ir.Int, ir.OpAdd},
		{"0n", "-9223372036854775808n", "-9223372036854775808n", ir.Int, ir.Int, ir.OpSub},
		{"4611686018427387904n", "4n", "0n", ir.Int, ir.Int, ir.OpMul},
		{"-9223372036854775808n", "-1n", "-9223372036854775808n", ir.Int, ir.Int, ir.OpIntDiv},
		{"-5n", "3n", "-1n", ir.Int, ir.Int, ir.OpIntDiv},
		{"-5n", "3n", "-2n", ir.Int, ir.Int, ir.OpMod},
		{"-9223372036854775808n", "", "-9223372036854775808n", ir.Int, ir.Int, ir.OpNeg},
		{"3n", "6n", "2n", ir.Int, ir.Int, ir.OpAnd},
		{"3n", "6n", "7n", ir.Int, ir.Int, ir.OpOr},
		{"3n", "6n", "5n", ir.Int, ir.Int, ir.OpXor},
		{"3n", "", "-4n", ir.Int, ir.Int, ir.OpNot},
		{"1n", "63n", "-9223372036854775808n", ir.Int, ir.Int, ir.OpShl},
		{"1n", "9223372036854775807n", "0n", ir.Int, ir.Int, ir.OpShl},
		{"-5n", "1n", "-3n", ir.Int, ir.Int, ir.OpShr},
		{"-5n", "9223372036854775807n", "-1n", ir.Int, ir.Int, ir.OpShr},
		{"true", "false", "false", ir.Bool, ir.Bool, ir.OpAnd},
		{"false", "true", "true", ir.Bool, ir.Bool, ir.OpOr},
		{"true", "false", "true", ir.Bool, ir.Bool, ir.OpXor},
		{"true", "", "false", ir.Bool, ir.Bool, ir.OpNot},
		{"0", "0", "NaN", ir.Float, ir.Float, ir.OpDiv},
		{"1", "-0", "-Infinity", ir.Float, ir.Float, ir.OpDiv},
		{"1", "2", "0.5", ir.Float, ir.Float, ir.OpCheckedDiv},
		{"0", "", "-0", ir.Float, ir.Float, ir.OpNeg},
		{"1", "2", "3", ir.Float, ir.Float, ir.OpAdd},
		{"NaN", "NaN", "false", ir.Float, ir.Bool, ir.OpEq},
		{"NaN", "NaN", "true", ir.Float, ir.Bool, ir.OpNe},
		{"'abc'", "'abd'", "true", ir.String, ir.Bool, ir.OpLt},
		{"NaN", "1", "false", ir.Float, ir.Bool, ir.OpLe},
		{"9007199254740993n", "9007199254740992n", "true", ir.Int, ir.Bool, ir.OpGt},
		{"2n", "2n", "true", ir.Int, ir.Bool, ir.OpGe},
		{"'a'", "'b'", "'ab'", ir.String, ir.String, ir.OpAdd},
		{`'𠀀\0x'`, "", "4n", ir.String, ir.Int, ir.OpLen},
		{"true", "", "1n", ir.Bool, ir.Int, ir.OpConvert},
		{"0n", "", "false", ir.Int, ir.Bool, ir.OpConvert},
		{"2n", "", "2", ir.Int, ir.Float, ir.OpConvert},
		{"2.5", "", "2n", ir.Float, ir.Int, ir.OpConvert},
		{"9007199254740993n", "", "9007199254740993n", ir.Int, ir.Variant, ir.OpConvert},
		{"'  -9007199254740993kg'", "", "-9007199254740993n", ir.Variant, ir.Int, ir.OpConvert},
		{"' +.15e2kg'", "", "15", ir.Variant, ir.Float, ir.OpConvert},
		{"' yEs '", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'no'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'001'", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'-2'", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1e-2'", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'0.0'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'2kg'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1e9999'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'0x10'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'0x1p0'", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'-0X_1.FP+1_0'", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'0x1.fp+2kg'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1_2.5e1'", "", "true", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1__2'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1.5p2'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1e_1'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'1e1_'", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"'0'.repeat(100000) + '42'", "", "42n", ir.Variant, ir.Int, ir.OpConvert},
		{"false", "", "'False'", ir.Variant, ir.String, ir.OpConvert},
		{"undefined", "", "0n", ir.Variant, ir.Int, ir.OpConvert},
		{"undefined", "", "0", ir.Variant, ir.Float, ir.OpConvert},
		{"undefined", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"undefined", "", "''", ir.Variant, ir.String, ir.OpConvert},
		{"null", "", "0n", ir.Variant, ir.Int, ir.OpConvert},
		{"null", "", "0", ir.Variant, ir.Float, ir.OpConvert},
		{"null", "", "false", ir.Variant, ir.Bool, ir.OpConvert},
		{"null", "", "''", ir.Variant, ir.String, ir.OpConvert},
		{"5n", "0n", "!Division by zero", ir.Int, ir.Int, ir.OpIntDiv},
		{"5n", "0n", "!Division by zero", ir.Int, ir.Int, ir.OpMod},
		{"5", "-0", "!Division by zero", ir.Float, ir.Float, ir.OpCheckedDiv},
		{"5n", "-1n", "!negative shift amount", ir.Int, ir.Int, ir.OpShl},
		{"5n", "-1n", "!negative shift amount", ir.Int, ir.Int, ir.OpShr},
		{"'9223372036854775808'", "", "!cannot convert string '9223372036854775808' to Integer", ir.Variant, ir.Int, ir.OpConvert},
		{"'bad'", "", "!cannot convert string 'bad' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'1e+kg'", "", "!cannot convert string '1e+kg' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'2e-'", "", "!cannot convert string '2e-' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'1_2.5e1kg'", "", "125", ir.Variant, ir.Float, ir.OpConvert},
		{"'1.5p2kg'", "", "6", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1.fp+2kg'", "", "7.75", ir.Variant, ir.Float, ir.OpConvert},
		{"'-0X_1.Ap+0_2kg'", "", "-6.5", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1p-1074'", "", "Number.MIN_VALUE", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1.000000000000000001p-1075'", "", "Number.MIN_VALUE", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1p-1075'", "", "0", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1.' + '0'.repeat(100000) + '1p2'", "", "4", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1p'", "", "!cannot convert string '0x1p' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'0x1'", "", "!cannot convert string '0x1' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'1P2'", "", "!cannot convert string '1P2' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'1p1_0'", "", "!cannot convert string '1p1_0' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'1p9223372036854775808'", "", "!cannot convert string '1p9223372036854775808' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'1e_1'", "", "!cannot convert string '1e_1' to Float", ir.Variant, ir.Float, ir.OpConvert},
		{"'0.5p1024'", "", "2 ** 1023", ir.Variant, ir.Float, ir.OpConvert},
		{"'2p-1075'", "", "Number.MIN_VALUE", ir.Variant, ir.Float, ir.OpConvert},
		{"'5e-324'", "", "Number.MIN_VALUE", ir.Variant, ir.Float, ir.OpConvert},
		{"'0.' + '0'.repeat(323) + '5p2097'", "", "2 ** 1023", ir.Variant, ir.Float, ir.OpConvert},
		{"'1__0'", "", "!cannot convert string '1__0' to Float", ir.Variant, ir.Float, ir.OpConvert},
	} {
		in := &ir.Instr{Op: tc.op, Pos: token.Position{Line: 4, Column: 9}, Result: &ir.Value{Type: tc.to}}
		args := []string{tc.x}
		if tc.y != "" {
			args = append(args, tc.y)
		}
		for range args {
			in.Args = append(in.Args, &ir.Value{Type: tc.from})
		}
		code, err := expression(in, args)
		if err != nil {
			t.Fatalf("%s %v: %v", tc.op, args, err)
		}
		scalarCheck(&body, code, tc.want)
	}
	body.WriteString(`
const huge = "9".repeat(100000);
fault(() => $integer(huge, 4, 9), "cannot convert string '" + huge + "' to Integer");`)
	runScalarChecks(t, body.String())
}

func scalarCheck(body *strings.Builder, code, want string) {
	if msg, fail := strings.CutPrefix(want, "!"); fail {
		fmt.Fprintf(body, "fault(() => %s, %q);\n", code, msg)
	} else {
		fmt.Fprintf(body, "check(%s, %s);\n", code, want)
	}
}

func TestScalarBuiltins(t *testing.T) {
	var body strings.Builder
	for _, tc := range []struct {
		name, args, want string
		params           []ir.Type
		ret              ir.Type
	}{
		{"Pi", "", "Math.PI", nil, ir.Float},
		{"Sqr", "4294967296n", "0n", []ir.Type{ir.Int}, ir.Int},
		{"Sqr", "1.5", "2.25", []ir.Type{ir.Float}, ir.Float},
		{"Sqrt", "9", "3", []ir.Type{ir.Float}, ir.Float},
		{"Sqrt", "-1", "!Sqrt() of negative number (-1.000000)", []ir.Type{ir.Float}, ir.Float},
		{"Trunc", "-2.9", "-2n", []ir.Type{ir.Float}, ir.Int},
		{"Round", "-2.5", "-2n", []ir.Type{ir.Float}, ir.Int},
		{"Round", "-3.5", "-4n", []ir.Type{ir.Float}, ir.Int},
		{"IsNaN", "NaN", "true", []ir.Type{ir.Float}, ir.Bool},
		{"Chr", "131072n", "'𠀀'", []ir.Type{ir.Int}, ir.String},
		{"Chr", "-1n", "!Invalid codepoint: -1", []ir.Type{ir.Int}, ir.String},
		{"Chr", "1114112n", "!Invalid codepoint: 1114112", []ir.Type{ir.Int}, ir.String},
		{"Ord", "'𠀀'", "131072n", []ir.Type{ir.String}, ir.Int},
		{"Ord", "''", "0n", []ir.Type{ir.String}, ir.Int},
		{"Ord", "true", "1n", []ir.Type{ir.Bool}, ir.Int},
		{"IntToStr", "9007199254740993n", "'9007199254740993'", []ir.Type{ir.Int}, ir.String},
		{"BoolToStr", "false", "'False'", []ir.Type{ir.Bool}, ir.String},
		{"FloatToStr", "123.4,-1n", "'120'", []ir.Type{ir.Float, ir.Int}, ir.String},
		{"FloatToStr", "-125,-1n", "'-130'", []ir.Type{ir.Float, ir.Int}, ir.String},
		{"FloatToStr", "2,1000000000n", "'2'", []ir.Type{ir.Float, ir.Int}, ir.String},
		{"FloatToStr", "1.5,2n", "'1.50'", []ir.Type{ir.Float, ir.Int}, ir.String},
		{"FloatToStr", "1.125,2n", "'1.12'", []ir.Type{ir.Float, ir.Int}, ir.String},
		{"FloatToStr", "-2.5,0n", "'-2'", []ir.Type{ir.Float, ir.Int}, ir.String},
		{"FloatToStr", "123456789012344.5", "'123456789012344'", []ir.Type{ir.Float}, ir.String},
		{"FloatToStr", "1/3", "'0.333333333333333'", []ir.Type{ir.Float}, ir.String},
		{"FloatToStr", "1e-5", "'1E-5'", []ir.Type{ir.Float}, ir.String},
		{"FloatToStr", "1e-4", "'0.0001'", []ir.Type{ir.Float}, ir.String},
		{"FloatToStr", "1e15", "'1E15'", []ir.Type{ir.Float}, ir.String},
		{"FloatToStr", "1e14", "'100000000000000'", []ir.Type{ir.Float}, ir.String},
		{"String", "true", "'True'", []ir.Type{ir.Variant}, ir.String},
		{"Variant.Truthy", "'no'", "true", []ir.Type{ir.Variant}, ir.Bool},
		{"Variant.Truthy", "NaN", "true", []ir.Type{ir.Variant}, ir.Bool},
		{"Copy", "'abc',0n", "''", []ir.Type{ir.String, ir.Int}, ir.String},
		{"String.Copy", "'abc',0n,1n", "'a'", []ir.Type{ir.String, ir.Int, ir.Int}, ir.String},
		{"Copy", "'a𠀀b',2n,2n", "'𠀀'", []ir.Type{ir.String, ir.Int, ir.Int}, ir.String},
		{"Copy", "'abc',2n,9223372036854775807n", "'bc'", []ir.Type{ir.String, ir.Int, ir.Int}, ir.String},
		{"Copy", "'abc',2n,-1n", "''", []ir.Type{ir.String, ir.Int, ir.Int}, ir.String},
		{"Copy", "'abc',9223372036854775807n", "''", []ir.Type{ir.String, ir.Int}, ir.String},
		{"Print", `'a\0b',false,2n,NaN,Infinity,-Infinity,undefined`, "undefined", []ir.Type{ir.String, ir.Bool, ir.Int, ir.Float, ir.Float, ir.Float, ir.Variant}, ir.Void},
		{"pRintLn", "", "undefined", nil, ir.Void},
		{"PrintLn", "'end'", "undefined", []ir.Type{ir.String}, ir.Void},
	} {
		fn := &ir.Function{Name: tc.name, Return: tc.ret, Builtin: true}
		for _, typ := range tc.params {
			fn.AddParam("", typ)
		}
		var args []string
		if tc.args != "" {
			args = strings.Split(tc.args, ",")
		}
		code, err := builtin(fn, args, token.Position{Line: 4, Column: 9})
		if err != nil {
			t.Fatalf("%s %v: %v", tc.name, args, err)
		}
		scalarCheck(&body, code, tc.want)
	}
	body.WriteString(`check(output, "a\0bFalse2NaNInfinity-Infinity\nend\n");`)
	runScalarChecks(t, body.String())
}

func TestScalarRejectUnsupported(t *testing.T) {
	for _, tc := range []struct {
		name   string
		params []ir.Type
		ret    ir.Type
	}{
		{"notBuiltin", nil, ir.Void},
		{"Copy", []ir.Type{ir.String, ir.Int, ir.Bool}, ir.String},
		{"Pi", nil, ir.Int},
		{"Chr", []ir.Type{ir.Float}, ir.String},
		{"Print", []ir.Type{ir.Exception}, ir.Void},
		{"PrintLn", nil, ir.Bool},
		{"FloatToStr", []ir.Type{ir.Float, ir.Float}, ir.String},
		{"String", []ir.Type{ir.FirstUser}, ir.String},
	} {
		fn := &ir.Function{Name: tc.name, Return: tc.ret, Builtin: true}
		for _, typ := range tc.params {
			fn.AddParam("", typ)
		}
		if code, err := builtin(fn, make([]string, len(fn.Params)), token.Position{}); code != "" || !errors.Is(err, backend.ErrUnsupported) || !strings.Contains(err.Error(), tc.name) {
			t.Errorf("%s emitted %q, err %v", tc.name, code, err)
		}
	}
	in := &ir.Instr{Op: ir.OpEq, Result: &ir.Value{Type: ir.Bool}, Args: []*ir.Value{{Type: ir.Variant}, {Type: ir.Variant}}}
	if code, err := expression(in, []string{"x", "y"}); code != "" || !errors.Is(err, backend.ErrUnsupported) {
		t.Errorf("variant equality emitted %q, err %v", code, err)
	}
}

func TestPrintVariant(t *testing.T) {
	runScalarChecks(t, `
check($printText(undefined), "");
check($printText(null), "Null");
check($printText(JSON.parse("[123]")), "[123]");
check($printText(JSON.parse('{"inline":true}')), '{"inline":true}');
`)
}
