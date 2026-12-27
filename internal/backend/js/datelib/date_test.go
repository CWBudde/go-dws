package datelib

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower/datetime"
	"github.com/cwbudde/go-dws/pkg/token"
)

func decl(name string, result ir.Type, params ...ir.Type) *ir.Function {
	fn := &ir.Function{Name: name, Builtin: true, Return: result}
	for _, typ := range params {
		fn.AddParam("", typ)
	}
	return fn
}

func TestCallRejectsInvalidSignatures(t *testing.T) {
	for _, fn := range []*ir.Function{
		{Name: "now", Return: ir.Float},
		decl("Now", ir.Int),
		decl("EncodeDate", ir.Float, ir.Int, ir.Int),
		decl("formatsettings.setzone", ir.Void, ir.String),
		decl("formatsettings.__proto__", ir.String),
		decl("YearOf", ir.Int, ir.String),
		decl("YearOf(); fail()", ir.Int, ir.Float),
		decl("Sleep", ir.Int, ir.Int),
	} {
		if expr, ok := Call(fn, make([]string, len(fn.Params)), token.Position{}); ok || expr != "" {
			t.Errorf("%s emitted %q", fn.Name, expr)
		}
	}
}

// Exercise every helper, including both arities of each optional argument.
// The JS backend accepts the concrete IR types produced by date/time lowering.
func TestSignatures(t *testing.T) {
	var body strings.Builder
	inputs := map[ir.Type]string{ir.Int: "1n", ir.Float: "25569", ir.String: "'1970-01-01'"}
	outputs := map[ir.Type]string{ir.Int: "bigint", ir.Float: "number", ir.String: "string", ir.Bool: "boolean", ir.Void: "undefined"}
	for name, sig := range calls {
		for n := sig.minimum; n <= len(sig.params); n++ {
			if !strings.Contains(name, ".") && name != "millisecondof" {
				result, params, ok := datetime.Signature(name, n)
				if !ok || !sig.matches(decl(name, result, params...)) {
					t.Errorf("incompatible signature for %s/%d", name, n)
				}
			}
			fn := decl(name, sig.result, sig.params[:n]...)
			args := make([]string, n)
			for k, param := range fn.Params {
				args[k] = inputs[param.Type]
			}
			expr, ok := Call(fn, args, token.Position{})
			if !ok {
				t.Fatalf("missing implementation of %s/%d", name, n)
			}
			fmt.Fprintf(&body, "check(%q, typeof (%s), %q);\n", expr, expr, outputs[sig.result])
		}
	}
	runNode(t, body.String())
}

func TestCallRuntime(t *testing.T) {
	const f, i, s, b = ir.Float, ir.Int, ir.String, ir.Bool
	var body strings.Builder
	for _, tc := range []struct {
		fn         *ir.Function
		args, want string
	}{
		{decl("EncodeDate", f, i, i, i), "1899n,12n,30n", "0"},
		{decl("EncodeDate", f, i, i, i), "1970n,1n,1n", "25569"},
		{decl("EncodeDate", f, i, i, i), "1n,1n,1n", "-693593"},
		{decl("Decode.Year", i, f), "0", "1899n"},
		{decl("MilliSecondOf", i, f), "44000 + 567 / 86400000", "567n"},
		{decl("EncodeTime", f, i, i, i, i), "12n,0n,0n,0n", "0.5"},
		{decl("EncodeDateTime", f, i, i, i, i, i, i, i), "1899n,12n,29n,12n,0n,0n,0n", "-1.5"},
		{decl("DateTimeToISO8601", s, f), "-1.5", "'1899-12-29T12:00Z'"},
		{decl("DateTimeToISO8601", s, f, s), "25569,'msec'", "'1970-01-01T00:00:00.000Z'"},
		{decl("ISO8601ToDateTime", f, s), "'1970-01-01T02:00:00+02:00'", "25569"},
		{decl("DateTimeToRFC822", s, f), "0", "'Sat, 30 Dec 1899 00:00:00 GMT'"},
		{decl("RFC822ToDateTime", f, s), "'01 Jan 1970 01:00:00 +0100'", "25569"},
		{decl("FormatDateTime", s, s, f), "'dddd mmm yyyy hh:mm:ss.zzz',42000.5", "'Saturday Dec 2014 12:00:00.000'"},
		{decl("FormatDateTime", s, s, f), "'yyy \"hh\" hh:nn am/pm',42000.75", "'14y hh 06:00 pm'"},
		{decl("FormatDateTime", s, s, f), "'uuu',43496", "'UTC+1'"},
		{decl("FormatDateTime", s, s, f), "'uuu',43600", "'UTC+2'"},
		{decl("ParseDateTime", f, s, s), "'dd/mm/yy','01/01/99'", "36161"},
		{decl("ParseDateTime", f, s, s), "'yy-m-d','2014-12-27'", "42000"},
		{decl("StrToDate", f, s), "'invalid'", "0"},
		{decl("StrToDateTimeDef", f, s, f), "'2023-02-29',99", "99"},
		{decl("StrToTimeDef", f, s, f), "'00:00:00',99", "0"},
		{decl("IncMonth", f, f), "43496.0625", "43524.0625"},
		{decl("dAyOfWeEk", i, f), "0", "7n"},
		{decl("DayOfTheWeek", i, f), "0", "6n"},
		{decl("IsLeapYear", b, i), "1900n", "false"},
		{decl("IsLeapYear", b, i), "2000n", "true"},
		{decl("WeekNumber", i, f), "40545", "52n"},
		{decl("YearOfWeek", i, f), "40545", "2010n"},
		{decl("DateTimeToUnixTime", i, f), "25569", "0n"},
		{decl("UnixTimeMSecToDateTime", f, i), "43200000n", "25569.5"},
		{decl("UTCDateTimeToLocalDateTime", f, f), "43496", "43496 + 1/24"},
		{decl("LocalDateTimeToUTCDateTime", f, f), "43496 + 1/24", "43496"},
		{decl("FormatSettings.Zone", i), "", "1n"},
		{decl("FormatSettings.SetShortDateFormat", ir.Void, s), "'dd mmm yyyy'", "undefined"},
		{decl("DateToStr", s, f), "25569", "'01 Jan 1970'"},
		{decl("StrToDateTime", f, s), "'01 Jan 1970 12:00'", "25569.5"},
		{decl("FormatSettings.SetZone", ir.Void, i), "2n", "undefined"},
		{decl("DateTimeToStr", s, f), "43496", "'31 Jan 2019 01:00:00'"},
		{decl("Sleep", ir.Void, i), "0n", "undefined"},
	} {
		expr := emitCall(t, tc.fn, tc.args)
		fmt.Fprintf(&body, "check(%q,%s,%s);\n", expr, expr, tc.want)
	}
	for _, tc := range []struct {
		fn         *ir.Function
		args, want string
	}{
		{decl("EncodeDate", f, i, i, i), "2023n,2n,29n", "EncodeDate() invalid date: 2023-02-29"},
		{decl("EncodeTime", f, i, i, i, i), "24n,0n,0n,0n", "EncodeTime() invalid time: 24:00:00.000"},
		{decl("FormatDateTime", s, s, f), "'yyyy',200000000", "Invalid date/time"},
		{decl("ISO8601ToDateTime", f, s), "'bad'", "Invalid ISO8601"},
		{decl("ISO8601ToDateTime", f, s), "'2017-02-29'", "Invalid ISO8601"},
		{decl("Sleep", ir.Void, i), "9223372036855n", "Sleep() delay exceeds the maximum of 9223372036854 milliseconds, got 9223372036855"},
	} {
		fmt.Fprintf(&body, "fault(()=>%s,%q);\n", emitCall(t, tc.fn, tc.args), tc.want)
	}
	runNode(t, body.String())
}

func emitCall(t *testing.T, fn *ir.Function, args string) string {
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
	cmd.Env = append(os.Environ(), "TZ=Europe/Berlin")
	cmd.Stdin = strings.NewReader(harness + string(scalar) + "\n" + Runtime() + "\n" + body)
	if output, err := cmd.CombinedOutput(); err != nil || len(output) != 0 {
		t.Fatalf("node: %v\n%s", err, output)
	}
}
