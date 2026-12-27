package rt

import (
	"math"
	"testing"
	"time"
)

// Use the same type IDs for all math and date tests, including malformed
// declarations that could not come from normal source-language lowering.
func serviceRuntime(t *testing.T) *Runtime {
	t.Helper()
	l := Layout{Version: Version, Types: []Type{{}, {Kind: Void}, {Kind: Boolean}, {Kind: Integer}, {Kind: Float}, {Kind: String}, {Kind: Variant}}}
	r, err := New(l, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.At = Position{Line: 4, Column: 11, Routine: "Test"}
	return r
}

func serviceCall(t *testing.T, r *Runtime, name string, result Kind, args ...any) any {
	t.Helper()
	f := Function{Name: name, Return: ID(result), Builtin: true}
	for _, v := range args {
		var k Kind
		switch v.(type) {
		case Text:
			k = String
		case int64:
			k = Integer
		case float64:
			k = Float
		default:
			k = Variant
		}
		f.Params = append(f.Params, ID(k))
	}
	call := r.Bind(&f)
	if call == nil {
		t.Fatalf("unsupported function %+v", f)
	}
	return call(r, args)
}

func TestDatesFormatState(t *testing.T) {
	r := serviceRuntime(t)
	other := serviceRuntime(t)
	serviceCall(t, r, "formatsettings.setshortdateformat", Void, TextOf("ddd mmm yyyy"))
	if got := serviceCall(t, r, "datetostr", String, 42000.0); got != TextOf("Sat Dec 2014") {
		t.Errorf("custom date = %v", got)
	}
	if got := serviceCall(t, other, "datetostr", String, 42000.0); got != TextOf("2014-12-27") {
		t.Errorf("default date in separate execution = %v", got)
	}
}

func TestDatesSignatures(t *testing.T) {
	r := serviceRuntime(t)
	for _, f := range []Function{
		{Name: "now", Return: ID(Integer)},
		{Name: "encodedate", Return: ID(Float), Params: []ID{ID(Integer), ID(Integer)}},
		{Name: "encodetime", Return: ID(Float), Params: []ID{ID(Integer), ID(Integer), ID(Integer)}},
		{Name: "incmonth", Return: ID(Float), Params: []ID{ID(Float), ID(Float)}},
		{Name: "formatsettings.setzone", Return: ID(Void), Params: []ID{ID(String)}},
		{Name: "formatsettings.unknown", Return: ID(String)},
		{Name: "sleep", Return: ID(Integer), Params: []ID{ID(Integer)}},
		{Name: "unknown", Return: ID(Float)},
	} {
		if r.bindDate(&f) != nil {
			t.Errorf("accepted %+v", f)
		}
	}
}

func TestDatesCalendar(t *testing.T) {
	r := serviceRuntime(t)
	for _, tc := range []struct {
		want   any
		name   string
		args   []any
		result Kind
	}{
		{0.0, "encodedate", []any{int64(1899), int64(12), int64(30)}, Float},
		{-693593.0, "encodedate", []any{int64(1), int64(1), int64(1)}, Float},
		{0.5, "encodetime", []any{int64(12), int64(0), int64(0), int64(0)}, Float},
		{-1.5, "encodedatetime", []any{int64(1899), int64(12), int64(29), int64(12), int64(0), int64(0), int64(0)}, Float},
		{int64(1899), "decode.year", []any{0.0}, Integer},
		{int64(12), "decode.month", []any{0.0}, Integer},
		{int64(30), "decode.day", []any{0.0}, Integer},
		{int64(31), "decode.day", []any{1 - 0.1/86400000}, Integer},
		{int64(12), "hourof", []any{-1.5}, Integer},
		{int64(567), "millisecondof", []any{44000.0 + 567.0/86400000}, Integer},
		{int64(6), "dayoftheweek", []any{0.0}, Integer},
		{int64(7), "dayofweek", []any{0.0}, Integer},
		{true, "isleapyear", []any{int64(2000)}, Boolean},
		{false, "isleapyear", []any{int64(1900)}, Boolean},
		{int64(52), "weeknumber", []any{40545.0}, Integer},
		{int64(2010), "yearofweek", []any{40545.0}, Integer},
		{43524.0625, "incmonth", []any{43496.0625}, Float},
		{43496.0, "incday", []any{43497.0, int64(-1)}, Float},
		{int64(1), "daysbetween", []any{100.0, 98.5}, Integer},
		{int64(36), "hoursbetween", []any{100.0, 98.5}, Integer},
		{int64(90), "minutesbetween", []any{100.0, 100.0625}, Integer},
		{int64(5400), "secondsbetween", []any{100.0, 100.0625}, Integer},
		{int64(0), "datetimetounixtime", []any{25569.0}, Integer},
		{int64(43200000), "datetimetounixtimemsec", []any{25569.5}, Integer},
		{25569.5, "unixtimemsectodatetime", []any{int64(43200000)}, Float},
		{25569.5, "unixtimetodatetime", []any{43200.0}, Float},
		{nil, "sleep", []any{int64(0)}, Void},
	} {
		got := serviceCall(t, r, tc.name, tc.result, tc.args...)
		if err := r.Take(); err != nil || got != tc.want {
			t.Errorf("%s%v = %v, %v; want %v", tc.name, tc.args, got, err, tc.want)
		}
	}
}

func TestDatesFormatsAndParsing(t *testing.T) {
	r := serviceRuntime(t)
	serviceCall(t, r, "formatsettings.settimepmstring", Void, TextOf("Late"))
	lone := Text("\xd8\x3d")
	for _, tc := range []struct {
		want   any
		name   string
		args   []any
		result Kind
	}{
		{TextOf("2014 ") + lone, "formatdatetime", []any{TextOf("yyyy '") + lone + TextOf("'"), 42000.0}, String},
		{TextOf("1010 44!"), "formatdatetime", []any{TextOf(`h""h n''n!""`), 42000.0 + 604.0/1440}, String},
		{TextOf("Saturday Dec 2014 12:00:00.000"), "formatdatetime", []any{TextOf("dddd mmm yyyy hh:mm:ss.zzz"), 42000.5}, String},
		{TextOf("14y hh 06:00 pm"), "formatdatetime", []any{TextOf("yyy \"hh\" hh:nn am/pm"), 42000.75}, String},
		{TextOf("12/00 Late"), "formatdatetime", []any{TextOf("h/nn ampm"), 42000.0}, String},
		{TextOf("12/00 AM"), "formatdatetime", []any{TextOf("h/nn ampm"), 42000.5}, String},
		{TextOf("6 Late"), "formatdatetime", []any{TextOf("h ampm"), 42000.75}, String},
		{TextOf("Sat 27 Dec 2014"), "formatdatetime", []any{TextOf("DDD DD MMM YYYY"), 42000.75}, String},
		{TextOf("1899-12-30T00:00Z"), "datetimetoiso8601", []any{0.0}, String},
		{TextOf("1899-12-30T00:00:00Z"), "datetimetoiso8601", []any{0.0, TextOf("sec")}, String},
		{TextOf("1899-12-29T12:00Z"), "datetimetoiso8601", []any{-1.5}, String},
		{TextOf("1970-01-01T00:00:00.000Z"), "datetimetoiso8601", []any{25569.0, TextOf("msec")}, String},
		{TextOf("Sat, 30 Dec 1899 00:00:00 GMT"), "datetimetorfc822", []any{0.0}, String},
		{45292.0 + 45296.0/86400, "rfc822todatetime", []any{TextOf("01 Jan 24 12:34:56 +0000")}, Float},
		{45292.0 + 45296.0/86400, "rfc822todatetime", []any{TextOf("01 Jan 24 12:34:56 GMT")}, Float},
		{25569.0, "rfc822todatetime", []any{TextOf("01 Jan 1970 01:00:00 +0100")}, Float},
		{25569.0, "iso8601todatetime", []any{TextOf("1970-01-01T02:00:00+02:00")}, Float},
		{25569.0, "iso8601todatetime", []any{TextOf("19700101t020000+0200")}, Float},
		{25569.0, "iso8601todatetime", []any{TextOf("1970-01-01 0200+02")}, Float},
		{25569.0 + 72.0/86400000, "iso8601todatetime", []any{TextOf("1970-01-01T00:00:00.072099z")}, Float},
		{0.0, "iso8601todatetime", []any{TextOf("")}, Float},
		{36161.0, "parsedatetime", []any{TextOf("dd/mm/yy"), TextOf("01/01/99")}, Float},
		{42000.0, "parsedatetime", []any{TextOf("yy-m-d"), TextOf("2014-12-27")}, Float},
		{42000.75, "parsedatetime", []any{TextOf("d mmmm yyyy h ampm"), TextOf("27 december 2014 6 LATE")}, Float},
		{0.0, "parsedatetime", []any{TextOf("yyyy-mm-dd"), TextOf("bad")}, Float},
		{42000.0, "strtodatedef", []any{TextOf("2014-12-27!"), 42.0}, Float},
		{42.0, "strtodatedef", []any{TextOf("2014-12-27!!"), 42.0}, Float},
		{42.0, "strtodatetimedef", []any{TextOf("2023-02-29"), 42.0}, Float},
		{0.0, "strtotimedef", []any{TextOf("00:00:00"), 42.0}, Float},
		{43496.0625, "strtodatetime", []any{TextOf("2019-01-31 01:30:00")}, Float},
	} {
		got := serviceCall(t, r, tc.name, tc.result, tc.args...)
		if err := r.Take(); err != nil || got != tc.want {
			t.Errorf("%s%v = %v, %v; want %v", tc.name, tc.args, got, err, tc.want)
		}
	}
}

func TestDatesLocalUTC(t *testing.T) {
	r := serviceRuntime(t)
	if got := serviceCall(t, r, "formatsettings.zone", Integer); got != int64(1) {
		t.Fatalf("default zone = %v", got)
	}
	serviceCall(t, r, "formatsettings.setzone", Void, int64(2))
	serviceCall(t, r, "formatsettings.setshortdateformat", Void, TextOf("dd mmm yyyy"))
	for _, month := range []time.Month{time.January, time.July} {
		local := time.Date(2019, month, 11, 12, 30, 0, 0, time.Local)
		text := TextOf(local.Format("02 Jan 2006 15:04:05"))
		dt := serviceCall(t, r, "strtodatetime", Float, text)
		if got := serviceCall(t, r, "datetimetounixtime", Integer, dt); got != local.Unix() {
			t.Errorf("%v timestamp = %v, want %d", text, got, local.Unix())
		}
		if got := serviceCall(t, r, "datetimetostr", String, dt); got != text {
			t.Errorf("%v roundtrip = %v", text, got)
		}
		wall := serviceCall(t, r, "utcdatetimetolocaldatetime", Float, dt)
		if got := serviceCall(t, r, "localdatetimetoutcdatetime", Float, wall); got != dt {
			t.Errorf("%v UTC = %v, want %v", text, got, dt)
		}
		if got := serviceCall(t, r, "datetimetostr", String, wall, int64(1)); got != text {
			t.Errorf("explicit local = %v, want %v", got, text)
		}
	}
}

func TestDatesErrors(t *testing.T) {
	r := serviceRuntime(t)
	for _, tc := range []struct {
		name, message string
		args          []any
		result        Kind
	}{
		{"encodedate", "EncodeDate() invalid date: 2023-02-29", []any{int64(2023), int64(2), int64(29)}, Float},
		{"encodetime", "EncodeTime() invalid time: 24:00:00.000", []any{int64(24), int64(0), int64(0), int64(0)}, Float},
		{"strtodate", `Date/time parsing error for "x"`, []any{TextOf("x")}, Float},
		{"iso8601todatetime", "Unexpected character (121) instead of digit", []any{TextOf("2017-01-0y")}, Float},
		{"iso8601todatetime", `"-" expected after month`, []any{TextOf("2017-01y01")}, Float},
		{"iso8601todatetime", `"T" expected after date`, []any{TextOf("2017-01-01y01:02:03")}, Float},
		{"iso8601todatetime", `Unexpected ":" after minutes`, []any{TextOf("20170101T0102:03")}, Float},
		{"iso8601todatetime", "Unexpected character (58) instead of digit", []any{TextOf("20170101T0102+05:00")}, Float},
		{"iso8601todatetime", "Invalid argument to time encode", []any{TextOf("2017-01-01T24:61")}, Float},
		{"iso8601todatetime", "Invalid argument to date encode", []any{TextOf("2023-02-29")}, Float},
		{"iso8601todatetime", `":" expected after minutes`, []any{TextOf("20170101T01:0203")}, Float},
		{"iso8601todatetime", `":" expected after offset hours`, []any{TextOf("2017-01-01T01:02+0500")}, Float},
		{"iso8601todatetime", "Unsupported or invalid ISO8601 format", []any{TextOf("20170101T0102y")}, Float},
		{"formatdatetime", "Invalid date/time", []any{TextOf("yyyy"), math.NaN()}, String},
		{"incmonth", "Invalid date/time", []any{42000.0, int64(math.MinInt64)}, Float},
		{"decode.year", "Invalid date/time", []any{math.Inf(1)}, Integer},
		{"sleep", "Sleep() delay exceeds the maximum of 9223372036854 milliseconds, got 9223372036855", []any{int64(9223372036855)}, Void},
	} {
		got := serviceCall(t, r, tc.name, tc.result, tc.args...)
		if err := r.Take(); err == nil || err.Message != tc.message || err.Position != r.At || got != nil {
			t.Errorf("%s%v = %v, %+v; want %q at %+v", tc.name, tc.args, got, err, tc.message, r.At)
		}
	}
}
