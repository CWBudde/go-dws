package stringlib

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

func builtin(name string, result ir.Type, params ...ir.Type) *ir.Function {
	fn := &ir.Function{Name: name, Return: result, Builtin: true}
	for _, param := range params {
		fn.AddParam("", param)
	}
	return fn
}

func TestCall_Invalid(t *testing.T) {
	if _, ok := Call(builtin("Trim", ir.String, ir.String), nil, token.Position{}); ok {
		t.Error("accepted a missing argument")
	}
	for _, fn := range []*ir.Function{
		builtin("StrFind", ir.String, ir.String, ir.String),
		builtin("StrFind", ir.Int, ir.String, ir.Int),
		builtin("StrFind", ir.Int, ir.String),
		builtin("Trim", ir.String, ir.String, ir.Int),
		builtin("StrFind);throw Error(", ir.Int, ir.String, ir.String),
		{Name: "UpperCase", Return: ir.String, Params: []*ir.Value{{Type: ir.String}}},
	} {
		if expr, ok := Call(fn, make([]string, len(fn.Params)), token.Position{}); ok || expr != "" {
			t.Errorf("accepted %#v as %q", fn, expr)
		}
	}
}

func TestCall(t *testing.T) {
	var body strings.Builder
	for _, tc := range []struct {
		fn   *ir.Function
		want string
		args []string
	}{
		{builtin("sTrFiNd", ir.Int, ir.String, ir.String), "3n", []string{"'😀abc'", "'a'"}},
		{builtin("StrFind", ir.Int, ir.String, ir.String), "0n", []string{"'abc'", "''"}},
		{builtin("PosEx", ir.Int, ir.String, ir.String, ir.Int), "2n", []string{"'aa'", "'aaaa'", "2n"}},
		{builtin("StrBetween", ir.String, ir.String, ir.String, ir.String), "'cd'", []string{"'abcd'", "'b'", "''"}},
		{builtin("StrContains", ir.Bool, ir.String, ir.String), "true", []string{"''", "''"}},
		{builtin("StrBeginsWith", ir.Bool, ir.String, ir.String), "false", []string{"'abc'", "''"}},
		{builtin("StrMatches", ir.Bool, ir.String, ir.String), "true", []string{"'file.txt'", "'f*e.???'"}},
		{builtin("StrMatches", ir.Bool, ir.String, ir.String), "false", []string{"'abc'", "'a.c'"}},
		{builtin("StrReplace", ir.String, ir.String, ir.String, ir.String, ir.Int), "'$&aa'", []string{"'aaaa'", "'aa'", "'$&'", "1n"}},
		{builtin("Trim", ir.String, ir.String, ir.Int, ir.Int), "'abc'", []string{"'abcde'", "-1n", "2n"}},
		{builtin("CharAt", ir.String, ir.String, ir.Int), "''", []string{"'abc'", "0n"}},
		{builtin("SubString", ir.String, ir.String, ir.Int, ir.Int), "'ab'", []string{"'abc'", "1n", "3n"}},
		{builtin("StripAccents", ir.String, ir.String), "'ec'", []string{"'éç'"}},
		// FunctionsString/case.jstxt applies Unicode case conversion even for
		// the ASCII builtins. The AST interpreter leaves these accents alone.
		{builtin("ASCIIUpperCase", ir.String, ir.String), "'ÉRIC'", []string{"'éric'"}},
		{builtin("ASCIILowerCase", ir.String, ir.String), "'éric'", []string{"'ÉRIC'"}},
		{builtin("IntToBin", ir.String, ir.Int, ir.Int), "'1'.repeat(64)", []string{"-1n", "3n"}},
		{builtin("IntToHex", ir.String, ir.Int, ir.Int), "'F'.repeat(16)", []string{"-1n", "3n"}},
		{builtin("StrToInt", ir.Int, ir.String, ir.Int), "-9223372036854775808n", []string{"'-8000000000000000'", "16n"}},
		{builtin("StrToIntDef", ir.Int, ir.String, ir.Int), "9n", []string{"'9223372036854775808'", "9n"}},
		{builtin("StrToFloatDef", ir.Float, ir.String, ir.Float), "9.5", []string{"'2.4x'", "9.5"}},
		{builtin("StrToBool", ir.Bool, ir.String), "true", []string{"'000123'"}},
		{builtin("StrToHtmlAttribute", ir.String, ir.String), "'&#60;&#62;&#233;'", []string{"'<>é'"}},
		{builtin("StrToXML", ir.String, ir.String, ir.Int), "'a&#11;b'", []string{"'a\\vb'", "1n"}},
	} {
		expr, ok := Call(tc.fn, tc.args, token.Position{Line: 3, Column: 7})
		if !ok {
			t.Errorf("rejected %s", tc.fn.Name)
			continue
		}
		fmt.Fprintf(&body, "assert.strictEqual(%s, %s);\n", expr, tc.want)
	}
	runChecks(t, body.String())
}

func TestCall_Errors(t *testing.T) {
	var body strings.Builder
	for _, tc := range []struct {
		fn      *ir.Function
		message string
		args    []string
	}{
		{builtin("StrToInt", ir.Int, ir.String), `"abc" is not a valid integer value`, []string{"'abc'"}},
		{builtin("StrToInt", ir.Int, ir.String, ir.Int), `"z" is not a valid 64bit integer value in base 35`, []string{"'z'", "35n"}},
		{builtin("StrToInt", ir.Int, ir.String, ir.Int), "Invalid base for string to integer conversion (1)", []string{"'1'", "1n"}},
		{builtin("IntToStr", ir.String, ir.Int, ir.Int), "IntToStr() base must be between 2 and 36, got 37", []string{"1n", "37n"}},
		{builtin("HexToInt", ir.Int, ir.String), `"!" is not a valid hexadecimal number`, []string{"'!'"}},
		{builtin("StrToXML", ir.String, ir.String, ir.Int), "Unsupported character #11", []string{"'a\\vb'", "2n"}},
		{builtin("StringOfString", ir.String, ir.String, ir.Int), "Invalid string length", []string{"'x'", "9223372036854775807n"}},
		{builtin("PadLeft", ir.String, ir.String, ir.Int), "Invalid string length", []string{"'a'", "9223372036854775807n"}},
	} {
		expr, ok := Call(tc.fn, tc.args, token.Position{Line: 3, Column: 7})
		if !ok {
			t.Errorf("rejected %s", tc.fn.Name)
			continue
		}
		fmt.Fprintf(&body, "assert.throws(() => %s, {message:%q, line:3, column:7});\n", expr, tc.message)
	}
	runChecks(t, body.String())
}

func TestRuntime(t *testing.T) {
	runChecks(t, `
const ref = {value: 2};
assert.equal($strTryFloat("2x", ref), false);
assert.equal(ref.value, 2);
assert.equal($strTryFloat(".25", ref), true);
assert.equal(ref.value, .25);
assert.equal($strTryInt("ff", 16n, ref), true);
assert.equal($strTryInt("123x", ref), false);
assert.equal($strTryInt("123", 1n, ref), false);
assert.equal(ref.value, 255n);
assert.equal($strVarToFloatDef(undefined, 2.5), 2.5);
assert.equal($strVarToFloatDef(null, 2.5), 0);
assert.equal($strVarToFloatDef("3,5", 2.5), 3.5);
const cells = (...values) => values.map(value => ({value}));
assert.equal($strFormat("%3.3d %s %.2f %%", cells(7n, "ok", 1.25)), "007 ok 1.25 %");
assert.equal($strFormat("%+05d/%x/%d", cells(-2n, 255n, 9007199254740993n)), "-0002/ff/9007199254740993");
assert.throws(() => $strFormat("%d", cells("1")), {message: "[sprintf] expecting number but found string"});
assert.throws(() => $strFormat("%d", cells(null)), {message: "[sprintf] expecting number but found null"});
assert.throws(() => $strFormat("%d", cells([1n])), {message: "[sprintf] expecting number but found array"});
assert.throws(() => $strFormat("%f", []), $ScriptError);
assert.equal($strReplaceMacros("a<x><y>", cells("x", "$&"), "<", ">"), "a$&<y>");
`)
}

func runChecks(t *testing.T, body string) {
	t.Helper()
	core, err := os.ReadFile("../runtime.js")
	if err != nil {
		t.Fatal(err)
	}
	const harness = `
"use strict";
const assert = require("node:assert/strict");
class $ScriptError extends Error {
  constructor(msg,line,column) {super(msg); this.line=line; this.column=column;}
}
`
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-")
	cmd.Stdin = strings.NewReader(harness + string(core) + "\n" + Runtime() + "\n" + body)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
}
