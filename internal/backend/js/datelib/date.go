// Package datelib emits typed JavaScript calls for DWScript dates and times.
package datelib

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed runtime.js
var runtimeJS string

// Runtime returns the date/time helpers and per-execution format settings.
func Runtime() string { return runtimeJS }

type signature struct {
	helper     string
	params     []ir.Type
	minimum    int
	result     ir.Type
	positioned bool
}

var calls = signatures()

// Call emits an expression for a recognized builtin with a valid signature.
// Only fixed table entries supply JavaScript identifiers.
func Call(fn *ir.Function, args []string, pos token.Position) (string, bool) {
	if fn == nil || !fn.Builtin || len(fn.Params) != len(args) {
		return "", false
	}
	sig, ok := calls[ident.Normalize(fn.Name)]
	if !ok || !sig.matches(fn) {
		return "", false
	}
	operands := strings.Join(args, ", ")
	if sig.positioned {
		operands = fmt.Sprintf("%d, %d, ", pos.Line, pos.Column) + operands
	}
	return "$dt" + sig.helper + "(" + operands + ")", true
}

func (sig signature) matches(fn *ir.Function) bool {
	n := len(fn.Params)
	if fn.Return != sig.result || n < sig.minimum || n > len(sig.params) {
		return false
	}
	return slices.EqualFunc(fn.Params, sig.params[:n], func(p *ir.Value, t ir.Type) bool { return p != nil && p.Type == t })
}

func signatures() map[string]signature {
	const i, f, s = ir.Int, ir.Float, ir.String
	table := make(map[string]signature)
	add := func(names string, result ir.Type, minimum int, params ...ir.Type) {
		for name := range strings.FieldsSeq(names) {
			table[ident.Normalize(name)] = signature{helper: name, params: params, minimum: minimum, result: result}
		}
	}
	checked := func(names string, result ir.Type, minimum int, params ...ir.Type) {
		for name := range strings.FieldsSeq(names) {
			table[ident.Normalize(name)] = signature{helper: name, params: params, minimum: minimum, result: result, positioned: true}
		}
	}
	checked("Sleep", ir.Void, 1, i)
	checked("EncodeDate", f, 3, i, i, i, i)
	checked("EncodeTime", f, 4, i, i, i, i)
	checked("EncodeDateTime", f, 7, i, i, i, i, i, i, i, i)
	add("Now Date Time UTCDateTime", f, 0)
	add("LocalDateTimeToUTCDateTime UTCDateTimeToLocalDateTime", f, 1, f)
	add("IncYear IncMonth IncWeek IncDay IncHour IncMinute IncSecond IncMilliSecond", f, 1, f, i)
	add("DaysBetween HoursBetween MinutesBetween SecondsBetween", i, 2, f, f)
	checked("FormatDateTime", s, 2, s, f, i)
	checked("DateTimeToStr DateToStr TimeToStr", s, 1, f, i)
	add("DateToISO8601 DateTimeToRFC822", s, 1, f)
	add("DateTimeToISO8601", s, 1, f, s)
	add("StrToDate StrToDateTime StrToTime", f, 1, s, i)
	add("StrToDateDef StrToDateTimeDef StrToTimeDef", f, 2, s, f, i)
	add("ParseDateTime", f, 2, s, s, i)
	checked("ISO8601ToDateTime", f, 1, s)
	add("RFC822ToDateTime", f, 1, s)
	add("UnixTime UnixTimeMSec", i, 0)
	add("UnixTimeToDateTime", f, 1, f)
	add("UnixTimeMSecToDateTime UnixTimeToLocalDateTime", f, 1, i)
	add("DateTimeToUnixTime DateTimeToUnixTimeMSec LocalDateTimeToUnixTime", i, 1, f)
	add("YearOf MonthOf MonthOfYear DayOf DayOfMonth HourOf MinuteOf SecondOf", i, 1, f)
	add("DayOfWeek DayOfTheWeek DayOfYear WeekNumber DateToWeekNumber YearOfWeek DateToYearOfWeek", i, 1, f)
	add("IsLeapYear", ir.Bool, 1, i)
	add("FirstDayOfYear FirstDayOfNextYear FirstDayOfMonth FirstDayOfNextMonth FirstDayOfWeek", f, 1, f)
	add("Decode.Year Decode.Month Decode.Day MilliSecondOf", i, 1, f)
	for _, field := range []string{"ShortDateFormat", "LongDateFormat", "ShortTimeFormat", "LongTimeFormat", "TimeAMString", "TimePMString", "Zone"} {
		typ := ir.String
		if field == "Zone" {
			typ = ir.Int
		}
		add("FormatSettings."+field, typ, 0)
		add("FormatSettings.Set"+field, ir.Void, 1, typ)
	}
	return table
}
