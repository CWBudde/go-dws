package rt

import (
	"fmt"
	"math"
	"time"
)

// Only these library calls keep state between invocations. Each Runtime
// starts with the default date formats, local time and SetRandSeed(0).
type services struct {
	formats     *dateFormats
	randomState uint64
}

type dateFormats struct {
	shortDate, longDate Text
	shortTime, longTime Text
	am, pm              Text
	zone                int64
}

func (r *Runtime) dateFormats() *dateFormats {
	if r.formats == nil {
		r.formats = &dateFormats{
			shortDate: TextOf("yyyy-mm-dd"), longDate: TextOf("yyyy-mm-dd"),
			shortTime: TextOf("hh:nn"), longTime: TextOf("hh:nn:ss"),
			am: TextOf("AM"), pm: TextOf("PM"), zone: 1,
		}
	}
	return r.formats
}

// CalendarSettings is a UTF-8 snapshot of the script's FormatSettings.
// A backend using a host date library must observe the same assignments
// as compiled intrinsics such as DecodeDate.
type CalendarSettings struct {
	ShortDate, LongDate, ShortTime, LongTime string
	AM, PM                                   string
	Zone                                     int64
}

// Calendar returns the current execution's settings.
func (r *Runtime) Calendar() CalendarSettings {
	f := r.dateFormats()
	return CalendarSettings{ShortDate: f.shortDate.String(), LongDate: f.longDate.String(), ShortTime: f.shortTime.String(), LongTime: f.longTime.String(), AM: f.am.String(), PM: f.pm.String(), Zone: f.zone}
}

const (
	dateUnixEpoch = 25569
	secondsInDay  = 86400
	millisInDay   = 86400000
	dateMinSerial = -693594 // Exclusive. The first representable date is 0001-01-01.
	dateMaxSerial = 2146790052
	dateUTC       = 2
)

var calendarCalls = dateLibrary()

func (l *Layout) bindDate(f *Function) Builtin { return calendarCalls.bind(l, f) }

func dateLibrary() serviceTable {
	s := make(serviceTable)
	s.add("sleep", dateSleep, Void, Integer)
	s.optional("encodedate", dateEncodeDate, Float, Integer, Integer, Integer, Integer)
	s.add("encodetime", dateEncodeTime, Float, Integer, Integer, Integer, Integer)
	s.optional("encodedatetime", dateEncodeDateTime, Float, Integer, Integer, Integer, Integer, Integer, Integer, Integer, Integer)
	s.add("now", func(*Runtime, []any) any { return dateValue(time.Now()) }, Float)
	s.add("date", func(*Runtime, []any) any { return math.Trunc(dateValue(time.Now())) }, Float)
	s.add("time", func(*Runtime, []any) any { return math.Mod(dateValue(time.Now()), 1) }, Float)
	s.add("utcdatetime", func(*Runtime, []any) any { return dateValue(time.Now().UTC()) }, Float)
	dateUnixCalls(s)
	dateFields(s)
	dateArithmetic(s)
	dateStringCalls(s)
	return s
}

func dateSleep(r *Runtime, args []any) any {
	n := r.IntegerValue(args[0])
	const maxMillis = math.MaxInt64 / int64(time.Millisecond)
	if n > maxMillis {
		r.Fail(fmt.Sprintf("Sleep() delay exceeds the maximum of %d milliseconds, got %d", maxMillis, n))
	} else if n > 0 {
		time.Sleep(time.Duration(n) * time.Millisecond)
	}
	return nil
}

// TDateTime counts civil days since 1899-12-30. Its integer part truncates
// toward zero even before the epoch, and the time of day is always positive.
// Round to a millisecond before splitting so, e.g., a day can carry at 23:59.
func (r *Runtime) dateCivil(dt float64) (time.Time, bool) {
	if math.IsNaN(dt) || dt <= dateMinSerial || dt > dateMaxSerial {
		r.Fail("Invalid date/time")
		return time.Time{}, false
	}
	ms := int64(math.Round(dt * millisInDay))
	day := ms/millisInDay - dateUnixEpoch
	return time.UnixMilli(day*millisInDay + mathAbsInt(ms%millisInDay)).UTC(), true
}

// dateValue uses the wall clock in t's location. Midnight in UTC gives
// an exact day number, including dates outside time.Duration's range.
func dateValue(t time.Time) float64 {
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Unix()/secondsInDay + dateUnixEpoch
	ms := ((t.Hour()*60+t.Minute())*60+t.Second())*1000 + t.Nanosecond()/int(time.Millisecond)
	fraction := float64(ms) / millisInDay
	if day < 0 {
		return float64(day) - fraction
	}
	return float64(day) + fraction
}

// Interpret civil components as local time at an explicit zone boundary.
func dateLocal(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), time.Local)
}

func (r *Runtime) dateUseUTC(args []any, i int) bool {
	var zone int64
	if i < len(args) {
		zone = r.IntegerValue(args[i])
	}
	if zone == 0 {
		zone = r.dateFormats().zone
	}
	return zone == dateUTC
}

type dateParts struct {
	year, month, day             int
	hour, minute, second, millis int
}

func (p dateParts) validDate() bool {
	return p.year >= 1 && p.year <= 9999 && p.month >= 1 && p.month <= 12 && p.day > 0 &&
		p.day <= time.Date(p.year, time.Month(p.month)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func (p dateParts) validTime() bool {
	return p.hour >= 0 && p.hour < 24 && p.minute >= 0 && p.minute < 60 &&
		p.second >= 0 && p.second < 60 && p.millis >= 0 && p.millis < 1000
}

func (p dateParts) calendar(utc bool) time.Time {
	loc := time.UTC
	if utc {
		loc = time.Local
	}
	return time.Date(p.year, time.Month(p.month), p.day, p.hour, p.minute, p.second, p.millis*int(time.Millisecond), loc).UTC()
}

func (p dateParts) fraction() float64 {
	return float64(((p.hour*60+p.minute)*60+p.second)*1000+p.millis) / millisInDay
}

func (r *Runtime) dateArgs(args []any) dateParts {
	return dateParts{year: int(r.IntegerValue(args[0])), month: int(r.IntegerValue(args[1])), day: int(r.IntegerValue(args[2]))}
}

func (r *Runtime) timeArgs(p *dateParts, args []any) {
	p.hour = int(r.IntegerValue(args[0]))
	p.minute = int(r.IntegerValue(args[1]))
	p.second = int(r.IntegerValue(args[2]))
	p.millis = int(r.IntegerValue(args[3]))
}

func dateEncodeDate(r *Runtime, args []any) any {
	p := r.dateArgs(args)
	if !p.validDate() {
		r.Fail(fmt.Sprintf("EncodeDate() invalid date: %d-%02d-%02d", p.year, p.month, p.day))
		return nil
	}
	return dateValue(p.calendar(r.dateUseUTC(args, 3)))
}

func dateEncodeTime(r *Runtime, args []any) any {
	var p dateParts
	r.timeArgs(&p, args)
	if !p.validTime() {
		r.Fail(fmt.Sprintf("EncodeTime() invalid time: %02d:%02d:%02d.%03d", p.hour, p.minute, p.second, p.millis))
		return nil
	}
	return p.fraction()
}

func dateEncodeDateTime(r *Runtime, args []any) any {
	p := r.dateArgs(args)
	r.timeArgs(&p, args[3:])
	if !p.validDate() || !p.validTime() {
		r.Fail("EncodeDateTime() invalid date/time")
		return nil
	}
	return dateValue(p.calendar(r.dateUseUTC(args, 7)))
}

func dateUnixCalls(s serviceTable) {
	s.add("unixtime", func(*Runtime, []any) any { return time.Now().Round(time.Second).Unix() }, Integer)
	s.add("unixtimemsec", func(*Runtime, []any) any { return time.Now().UnixMilli() }, Integer)
	s.add("unixtimetodatetime", mathUnary(func(t float64) float64 { return t/secondsInDay + dateUnixEpoch }), Float, Float)
	s.add("unixtimemsectodatetime", mathUnary(func(t int64) float64 { return float64(t)/millisInDay + dateUnixEpoch }), Float, Integer)
	s.add("datetimetounixtime", mathUnary(func(dt float64) int64 { return dateUnix(dt, secondsInDay) }), Integer, Float)
	s.add("datetimetounixtimemsec", mathUnary(func(dt float64) int64 { return dateUnix(dt, millisInDay) }), Integer, Float)
	s.add("unixtimetolocaldatetime", func(r *Runtime, args []any) any {
		t, ok := r.dateCivil(r.NumberValue(args[0])/secondsInDay + dateUnixEpoch)
		if !ok {
			return nil
		}
		return dateValue(t.Local())
	}, Float, Integer)
	s.add("localdatetimetounixtime", dateField(false, func(t time.Time) int64 {
		return dateUnix(dateValue(dateLocal(t).UTC()), secondsInDay)
	}), Integer, Float)
	s.add("localdatetimetoutcdatetime", dateField(false, func(t time.Time) float64 { return dateValue(dateLocal(t).UTC()) }), Float, Float)
	s.add("utcdatetimetolocaldatetime", dateField(false, func(t time.Time) float64 { return dateValue(t.Local()) }), Float, Float)
}

func dateUnix(dt float64, scale int64) int64 {
	return mathTrunc(math.Round(dt*float64(scale))) - dateUnixEpoch*scale
}

// Some date-part routines accept zero as today's date. DecodeDate,
// DecodeTime and the weekday routines instead observe the actual epoch.
func dateField[T any](today bool, read func(time.Time) T) Builtin {
	return func(r *Runtime, args []any) any {
		dt := r.NumberValue(args[0])
		if today && dt == 0 {
			dt = math.Trunc(dateValue(time.Now()))
		}
		t, ok := r.dateCivil(dt)
		if !ok {
			return nil
		}
		return read(t)
	}
}

func dateFields(s serviceTable) {
	part := func(names string, today bool, read func(time.Time) int) {
		s.add(names, dateField(today, func(t time.Time) int64 { return int64(read(t)) }), Integer, Float)
	}
	month := func(t time.Time) int { return int(t.Month()) }
	part("decode.year", false, time.Time.Year)
	part("decode.month", false, month)
	part("decode.day", false, time.Time.Day)
	part("hourof", false, time.Time.Hour)
	part("minuteof", false, time.Time.Minute)
	part("secondof", false, time.Time.Second)
	part("millisecondof", false, func(t time.Time) int { return t.Nanosecond() / int(time.Millisecond) })
	part("dayofweek", false, func(t time.Time) int { return int(t.Weekday()) + 1 })
	part("dayoftheweek", false, dateWeekday)
	part("yearof", true, time.Time.Year)
	part("monthof monthofyear", true, month)
	part("dayof dayofmonth", true, time.Time.Day)
	part("dayofyear", true, time.Time.YearDay)
	part("weeknumber datetoweeknumber", true, func(t time.Time) int { _, w := t.ISOWeek(); return w })
	part("yearofweek datetoyearofweek", true, func(t time.Time) int { y, _ := t.ISOWeek(); return y })
	s.add("isleapyear", mathUnary(func(y int64) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }), Boolean, Integer)
	first := func(name string, day func(time.Time) time.Time) {
		s.add(name, dateField(true, func(t time.Time) float64 { return math.Trunc(dateValue(day(t))) }), Float, Float)
	}
	first("firstdayofyear", func(t time.Time) time.Time { return t.AddDate(0, 0, 1-t.YearDay()) })
	first("firstdayofnextyear", func(t time.Time) time.Time { return time.Date(t.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC) })
	first("firstdayofmonth", func(t time.Time) time.Time { return t.AddDate(0, 0, 1-t.Day()) })
	first("firstdayofnextmonth", func(t time.Time) time.Time { return t.AddDate(0, 1, 1-t.Day()) })
	first("firstdayofweek", func(t time.Time) time.Time { return t.AddDate(0, 0, 1-dateWeekday(t)) })
}

func dateWeekday(t time.Time) int {
	return (int(t.Weekday())+6)%7 + 1
}

func dateArithmetic(s serviceTable) {
	s.optional("incyear", dateShiftMonths(12), Float, Float, Integer)
	s.optional("incmonth", dateShiftMonths(1), Float, Float, Integer)
	s.optional("incweek", func(r *Runtime, args []any) any {
		return r.NumberValue(args[0]) + 7*float64(dateCount(r, args))
	}, Float, Float, Integer)
	for name, scale := range map[string]float64{
		"incday": 1, "inchour": 24, "incminute": 1440, "incsecond": secondsInDay, "incmillisecond": millisInDay,
	} {
		s.optional(name, func(r *Runtime, args []any) any {
			return r.NumberValue(args[0]) + float64(dateCount(r, args))/scale
		}, Float, Float, Integer)
	}
	for name, scale := range map[string]float64{"daysbetween": 1, "hoursbetween": 24, "minutesbetween": 1440, "secondsbetween": secondsInDay} {
		s.add(name, mathBinary(func(a, b float64) int64 { return mathTrunc(math.Abs(a-b) * scale) }), Integer, Float, Float)
	}
}

func dateCount(r *Runtime, args []any) int64 {
	if len(args) == 1 {
		return 1
	}
	return r.IntegerValue(args[1])
}

func dateShiftMonths(months int64) Builtin {
	return func(r *Runtime, args []any) any {
		t, ok := r.dateCivil(r.NumberValue(args[0]))
		if !ok {
			return nil
		}
		n := dateCount(r, args)
		// Reject impossible spans before multiplication or time.Date
		// can wrap. The destination's last day clips, e.g., January 31.
		const limit = (dateMaxSerial - dateMinSerial) / 28
		if n < -limit/months || n > limit/months {
			r.Fail("Invalid date/time")
			return nil
		}
		last := t.AddDate(0, int(n*months)+1, -t.Day())
		dt := dateValue(last.AddDate(0, 0, min(0, t.Day()-last.Day())))
		if dt <= dateMinSerial || dt > dateMaxSerial {
			r.Fail("Invalid date/time")
			return nil
		}
		return dt
	}
}
