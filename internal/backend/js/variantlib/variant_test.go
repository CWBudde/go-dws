package variantlib

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/jsonvalue"
	"github.com/cwbudde/go-dws/pkg/token"
)

const (
	v = ir.Variant
	i = ir.Int
	b = ir.Bool
	s = ir.String
	f = ir.Float
)

func builtin(name string, result ir.Type, params ...ir.Type) *ir.Function {
	fn := &ir.Function{Name: name, Builtin: true, Return: result}
	for _, param := range params {
		fn.AddParam("", param)
	}
	return fn
}

func TestCall_Invalid(t *testing.T) {
	if _, ok := Call(builtin("vartype", i, v), nil, token.Position{}); ok {
		t.Error("accepted a missing argument")
	}
	for _, fn := range []*ir.Function{
		builtin("variant.add", v, i, i), builtin("variant.add", v, v), builtin("variant.add", b, v, v),
		builtin("variant.eq", v, v, v), builtin("variant.neg", v, s), builtin("variant.neg", v, v, v),
		builtin("variant.result", b, v), builtin("variant.box", v, s), builtin("variant.box", v, v, v),
		builtin("variant.assign", v, v), builtin("variant.assign", v, i, v),
		builtin("variant.index", v, v, b), builtin("variant.jsonparse", v, v), builtin("VarAsType", v, i, b),
		builtin("VarType", i, v, ir.Invalid), builtin("VarType", i, ir.FirstUser), builtin("VarType", b, v), builtin("VarType", i),
		builtin("VarIsNull", b, ir.Exception), builtin("variant.add); process.exit()", v, v, i),
		{Name: "vartype", Return: i, Params: []*ir.Value{{Type: i}}},
	} {
		if expr, ok := Call(fn, make([]string, len(fn.Params)), token.Position{}); ok || expr != "" {
			t.Errorf("accepted %s as %s", fn.Name, expr)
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
		{builtin("VaRiAnT.Add", v, v, i), "9007199254740993n", []string{"9007199254740992n", "1n"}},
		{builtin("variant.add", v, i, v), "-9223372036854775808n", []string{"9223372036854775807n", "1n"}},
		{builtin("variant.sub", v, v, v), "1.25", []string{"3n", "1.75"}},
		{builtin("variant.mul", v, f, v), "7.5", []string{"1.5", "5n"}},
		{builtin("variant.checkeddiv", v, v, i), "2.5", []string{"5n", "2n"}},
		{builtin("variant.div", v, i, v), "1.5", []string{"3n", "2n"}},
		{builtin("variant.intdiv", v, v, v), "-2n", []string{"-7n", "3n"}},
		{builtin("variant.mod", v, v, i), "-1n", []string{"-7n", "3n"}},
		{builtin("variant.mod", v, v, f), "1.5", []string{"7n", "2.75"}},
		{builtin("variant.shl", v, v, i), "0n", []string{"1n", "9223372036854775807n"}},
		{builtin("variant.shr", v, v, i), "-1n", []string{"-3n", "2n"}},
		{builtin("variant.neg", v, v), "-9223372036854775808n", []string{"-9223372036854775808n"}},
		{builtin("variant.add", v, v, s), "'True!'", []string{"true", "'!'"}},
		{builtin("variant.or", v, b, v), "true", []string{"false", "true"}},
		{builtin("variant.and", v, v, v), "2n", []string{"7n", "2n"}},
		{builtin("variant.xor", v, v, v), "true", []string{"true", "false"}},
		{builtin("variant.not", v, v), "false", []string{"1n"}},
		{builtin("variant.eq", b, v, s), "true", []string{"9007199254740993n", "'9007199254740993'"}},
		{builtin("variant.eq", b, v, i), "false", []string{"undefined", "0n"}},
		{builtin("variant.eq", b, v, v), "true", []string{"undefined", "null"}},
		{builtin("variant.ne", b, v, v), "true", []string{"1n", "'x'"}},
		{builtin("variant.lt", b, v, v), "true", []string{"'10'", "'2'"}},
		{builtin("variant.le", b, v, v), "false", []string{"'x'", "9n"}},
		{builtin("variant.gt", b, v, v), "true", []string{"'10'", "2n"}},
		{builtin("variant.ge", b, v, v), "true", []string{"5", "5n"}},
		{builtin("variant.strict", b, v, v), "false", []string{"'5'", "5n"}},
		{builtin("variant.strict", b, v, v), "true", []string{"5", "5n"}},
		{builtin("VarIsArray", b, v), "true", []string{"[]"}},
		{builtin("VarIsNull", b, v), "true", []string{"null"}},
		{builtin("VarIsEmpty", b, v), "false", []string{"null"}},
		{builtin("VarIsClear", b, v), "true", []string{"undefined"}},
		{builtin("VarIsStr", b, i), "false", []string{"3n"}},
		{builtin("VarIsNumeric", b, v), "false", []string{"true"}},
		{builtin("VarType", i, s), "256n", []string{"'a'"}},
		{builtin("VarType", i, v), "20n", []string{"5n"}},
		{builtin("VarType", i, f), "5n", []string{"5"}},
		{builtin("VarType", i, b), "11n", []string{"false"}},
		{builtin("VarToStr", s, v), "''", []string{"null"}},
		{builtin("VarToStr", s, v), "'False'", []string{"false"}},
		{builtin("VarAsType", v, i, i), "'123'", []string{"123n", "256n"}},
		{builtin("VarAsType", v, f, i), "1n", []string{"1.75", "3n"}},
		{builtin("VarAsType", v, s, i), "true", []string{"'false'", "11n"}},
		{builtin("VarToIntDef", i, s, i), "7n", []string{"'12x'", "7n"}},
		{builtin("VarToFloatDef", f, s, f), "1.25", []string{"'oops'", "1.25"}},
		{builtin("VarToFloat", f, s), "3.5", []string{"'3,5'"}},
		{builtin("IntToStr", s, v), "'0'", []string{"false"}},
		{builtin("FloatToStr", s, v), "'12.35'", []string{"'12.35'"}},
		{builtin("variant.jsonparse", v, s), "[123]", []string{"'[123]'"}},
		{builtin("variant.index", v, v, i), "undefined", []string{"[1]", "1n"}},
		{builtin("variant.index", v, v, s), "false", []string{"{a:false}", "'a'"}},
		{builtin("variant.index", v, v, s), "undefined", []string{"{}", "'constructor'"}},
	} {
		expr, ok := Call(tc.fn, tc.args, token.Position{Line: 2, Column: 7})
		if !ok {
			t.Errorf("rejected %s", tc.fn.Name)
			continue
		}
		fmt.Fprintf(&body, "assert.deepEqual(%s, %s, %q);\n", expr, tc.want, expr)
	}
	runChecks(t, body.String())
}

func TestCall_Errors(t *testing.T) {
	var body strings.Builder
	for _, tc := range []struct {
		fn   *ir.Function
		args []string
	}{
		{builtin("variant.shl", v, v, i), []string{"2n", "-1n"}},
		{builtin("variant.checkeddiv", v, v, i), []string{"7n", "0n"}},
		{builtin("variant.intdiv", v, v, i), []string{"7n", "0n"}},
		{builtin("variant.add", v, v, v), []string{"undefined", "2n"}},
		{builtin("variant.lt", b, v, v), []string{"undefined", "null"}},
		{builtin("variant.ge", b, i, v), []string{"1n", "$jsonNull"}},
		{builtin("variant.gt", b, v, i), []string{"null", "1n"}},
		{builtin("variant.sub", v, v, v), []string{"'bad'", "2n"}},
		{builtin("VarAsType", v, i, i), []string{"2n", "12345n"}},
		{builtin("VarToInt", i, s), []string{"'12x'"}},
		{builtin("variant.jsonparse", v, s), []string{"'{'"}},
	} {
		expr, ok := Call(tc.fn, tc.args, token.Position{Line: 2, Column: 7})
		if !ok {
			t.Errorf("rejected %s", tc.fn.Name)
			continue
		}
		fmt.Fprintf(&body, "assert.throws(() => %s, e => e instanceof $ScriptError && e.line === 2 && e.column === 7);\n", expr)
	}
	runChecks(t, body.String())
}

func TestJSONKinds(t *testing.T) {
	runChecks(t, `
const data = $variantJSON(1, 1, '{"items":[123.5,null,["v"]],"visible":false}');
const items = $variantIndex(data, "items");
assert.equal($variantArray(items), true);
assert.equal($variantNumeric($variantIndex(items, 0n)), true);
assert.equal($variantNull($variantIndex(items, 1n)), true);
assert.equal($variantString($variantIndex($variantIndex(items, 2n), 0n)), true);
assert.equal($variantEmpty($variantIndex(items, 3n)), true);
assert.equal($variantEmpty($variantIndex(data, "missing")), true);
assert.equal($variantDefined($variantIndex(data, "visible")), true);
assert.equal($variantIndex(items, "map"), undefined);
assert.equal($variantIndex(data, "__proto__"), undefined);
`)
}

func TestNativeVariantResult(t *testing.T) {
	runProfileChecks(t, true, `
const raw = $variantResult(7n);
assert.equal($variantNot(3, 5, raw), -8n);
assert.equal($variantNot(3, 5, $variantBox(raw)), false);
assert.equal($variantNot(3, 5, $variantAssign(raw, 2n)), -3n);
assert.equal($variantNot(3, 5, $variantAssign(2n, raw)), false);
assert.equal($variantLogicalNot(raw), false);
assert.equal($variantType(raw), 20n);
assert.equal($printText(raw), "7");
assert.equal($variantCompare("strict", 3, 5, raw, 7), false);
assert.equal($variantCompare("eq", 3, 5, raw, 7), true);
assert.equal($variantCompare("eq", 3, 5, $explicitUnassigned, 0n), false);
assert.equal($variantCompare("eq", 3, 5, undefined, 0n), true);
assert.equal($variantCompare("strict", 3, 5, undefined, $explicitUnassigned), true);
assert.equal($variantCompare("strict", 3, 5, undefined, $variantNil), false);
for (const [value, kind] of [[1.0, "FLOAT"], ["abc", "STRING"]]) {
  assert.throws(() => $variantNot(3, 5, $variantResult(value)),
    e => e instanceof $ScriptError && e.line === 3 && e.column === 5 &&
      e.message === "NOT operator requires Boolean or Integer operand, got " + kind);
}
`)
}

func runChecks(t *testing.T, body string) {
	t.Helper()
	runProfileChecks(t, false, body)
}

func runProfileChecks(t *testing.T, native bool, body string) {
	t.Helper()
	var source strings.Builder
	source.WriteString("const assert = require('node:assert/strict');\nclass $ScriptError extends Error {constructor(msg,line,column){super(msg); this.line=line; this.column=column;}}\n")
	for _, file := range []string{"../runtime.js", "../stringlib/runtime.js"} {
		script, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		source.Write(script)
		source.WriteByte('\n')
	}
	source.WriteString(Runtime(native))
	source.WriteString("\n" + body)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", "-")
	cmd.Stdin = strings.NewReader(source.String())
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("node: %v\n%s", err, out)
	}
}

// Compare the native writer against the evaluator's serialization contract.
// JSON.parse by an external JS binding keeps ordinary JavaScript spellings.
func TestNativeJSONText(t *testing.T) {
	documents := []string{
		`["\u0000\u0001\u000b\u001a\u001f\b\t\r\f\n","\"\\\/","\\u000a","\\\\у","/"]`,
		`{"ab/":["ÿĀ","á🙂","😃/☃"],"a\u000b":{"\u000e":false,"é/":true}}`,
		`{"\ud800":["\ud800","\udfff"],"x":"\ud83d\udc27"}`,
		`{"5":1,"/":2,"1":null,"5":4,"/":"\\/"}`,
		`[0,-0,-0.00,1.0,0.0001,1e-5,1.0000000000000002,2.500001,1.234567890123455]`,
		`[-9223372036854775808,9223372036854775807,9223372036854775808,-9223372036854775809,9007199254740993]`,
		`[1.234567890123456e18,1e19,-1e20,1e50,5e-324,1.7976931348623157e308]`,
	}
	var body strings.Builder
	for _, doc := range documents {
		v, err := jsonvalue.Parse(doc)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintf(&body, "assert.equal($variantText($nativeJSON(1,1,%q)), %q);\n", doc, jsonvalue.Stringify(v))
	}
	body.WriteString(`assert.equal($variantText($variantJSON(1,1,'["🐧/",1e-5]')), '["🐧/",0.00001]');`)
	runChecks(t, body.String())
}

func TestNativeJSON(t *testing.T) {
	expr, ok := Call(builtin("variant.nativeparse", v, s), []string{"text"}, token.Position{Line: 3, Column: 7})
	if !ok {
		t.Fatal("native JSON.Parse rejected")
	}
	if _, ok := Call(builtin("variant.nativeparse", v, v), []string{"text"}, token.Position{}); ok {
		t.Fatal("untyped JSON.Parse accepted")
	}
	runChecks(t, `
const parse = text => `+expr+`;
const native = parse('[null, 9007199254740993, {"a":false}, ["ok"]]');
assert.equal($variantText(native), '[null,9007199254740993,{"a":false},["ok"]]');
assert.equal($printText(parse("null")), "null");
assert.equal($printText($variantJSON(1,1,"null")), "Null");
assert.equal($variantText(parse("null")), "null");
assert.equal($variantType(native[0]), 1n);
assert.equal($variantNull(native[0]), true);
const compare = (op, x, y) => $variantCompare(op, 3, 7, x, y);
assert.equal(compare("eq", native[0], null), true);
assert.equal(compare("eq", native, parse($variantText(native))), true);
assert.equal(compare("ne", native, parse('[null,9007199254740992,{"a":false},["ok"]]')), true);
assert.equal(compare("eq", $variantJSON(1,1,"{}"), $variantJSON(1,1,"{}")), false);
assert.equal(compare("strict", $variantJSON(1,1,"[]"), $variantJSON(1,1,"[]")), false);
assert.equal($variantType($lengthMember(native,"length")), 5n);
assert.equal($variantType($lengthMember(native[3][0],"length")), 5n);
assert.equal($variantType($lengthMember("ok","length")), 20n);
assert.equal($variantType($lengthMember($variantJSON(1,1,"[]"),"length")), 20n);
assert.equal($truthy(native[0]), false);
assert.equal($scalar($variantIndex(native, 1n)), 9007199254740993n);
assert.equal($variantIndex(native, 4n), undefined);
const flag = $variantIndex(native[2], "a");
assert.equal($scalar(flag), false);
assert.equal($variantType(flag), 11n);
assert.equal($isJSONValue(flag), true);
assert.throws(() => $variantInt(4, 9, flag),
  e => e instanceof $ScriptError && e.line === 4 && e.column === 9 && e.message === "cannot convert JSON to Integer");
assert.equal($variantIndex(native[2], "constructor"), undefined);
assert.equal($variantIndex(native[0], "toJSON"), undefined);
assert.equal($scalar($variantIndex(parse('{"__proto__":1}'), "__proto__")), 1n);
assert.equal($variantString($scalar(native[3][0])), true);
assert.equal(parse("   "), undefined);
for (const text of ["{","1e9999","[1e9999]","true trailing"]) {
  assert.throws(() => parse(text), e => e instanceof $ScriptError && e.line === 3 && e.column === 7);
}
// Diagnostics quote the script's document, not the keys renamed to keep order.
for (const text of ['{"name":}', '{"a long name":1,"b":2,}', '{"\\x":1}']) {
  let want;
  try { JSON.parse(text); } catch (e) { want = "JSON parse error: " + e.message; }
  assert.throws(() => parse(text), e => e instanceof $ScriptError && e.message === want);
}
`)
}
