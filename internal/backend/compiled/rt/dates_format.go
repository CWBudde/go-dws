package rt

import (
	"fmt"
	"math"
	"strings"
	"time"
)

func dateStringCalls(s serviceTable) {
	for name, get := range map[string]func(*dateFormats) *Text{
		"shortdateformat": func(f *dateFormats) *Text { return &f.shortDate },
		"longdateformat":  func(f *dateFormats) *Text { return &f.longDate },
		"shorttimeformat": func(f *dateFormats) *Text { return &f.shortTime },
		"longtimeformat":  func(f *dateFormats) *Text { return &f.longTime },
		"timeamstring":    func(f *dateFormats) *Text { return &f.am },
		"timepmstring":    func(f *dateFormats) *Text { return &f.pm },
	} {
		s.add("formatsettings."+name, func(r *Runtime, _ []any) any { return *get(r.dateFormats()) }, String)
		s.add("formatsettings.set"+name, func(r *Runtime, args []any) any {
			*get(r.dateFormats()) = r.StringValue(args[0])
			return nil
		}, Void, String)
	}
	s.add("formatsettings.zone", func(r *Runtime, _ []any) any { return r.dateFormats().zone }, Integer)
	s.add("formatsettings.setzone", func(r *Runtime, args []any) any {
		r.dateFormats().zone = r.IntegerValue(args[0])
		return nil
	}, Void, Integer)
	for _, name := range []string{"datetostr", "timetostr", "datetimetostr"} {
		s.optional(name, dateFormat(name), String, Float, Integer)
	}
	s.optional("formatdatetime", dateFormat("formatdatetime"), String, String, Float, Integer)
	for _, name := range []string{"strtodate", "strtotime", "strtodatetime"} {
		s.optional(name, dateParse(name, false), Float, String, Integer)
		s.optional(name+"def", dateParse(name, true), Float, String, Float, Integer)
	}
	s.optional("parsedatetime", dateParse("parsedatetime", false), Float, String, String, Integer)
	s.add("datetoiso8601", dateField(false, func(t time.Time) Text { return TextOf(t.Format(time.DateOnly)) }), String, Float)
	s.optional("datetimetoiso8601", dateISOText, String, Float, String)
	s.add("iso8601todatetime", dateParseISO, Float, String)
	s.add("datetimetorfc822", dateField(false, func(t time.Time) Text { return TextOf(t.Format("Mon, 02 Jan 2006 15:04:05 GMT")) }), String, Float)
	s.add("rfc822todatetime", dateParseRFC, Float, String)
}

func dateFormat(name string) Builtin {
	return func(r *Runtime, args []any) any {
		f := r.dateFormats()
		var mask Text
		switch name {
		case "formatdatetime":
			mask, args = r.StringValue(args[0]), args[1:]
		case "datetostr":
			mask = f.shortDate
		case "timetostr":
			mask = f.longTime
		case "datetimetostr":
			mask = f.shortDate + TextOf(" ") + f.longTime
		}
		if mask == "" {
			return Text("")
		}
		dt := r.NumberValue(args[0])
		// FormatDateTime has a stricter lower bound than DecodeDate.
		if dt < -693592 {
			r.Fail("Invalid date/time")
			return nil
		}
		t, ok := r.dateCivil(dt)
		if !ok {
			return nil
		}
		if r.dateUseUTC(args, 1) && math.Abs(dt) >= 1 {
			t = t.Local()
		}
		return f.format(r, mask, t)
	}
}

// Scan the UTF-16 mask directly. Literals, including unpaired code units,
// never pass through a UTF-8 conversion. Formatting and parsing share the
// rule that an m or mm following an hour denotes minutes.
type dateScanner struct {
	rest     Text
	previous byte
}

func (s *dateScanner) next() (code string, literal Text) {
	c := s.rest.Ord()
	if c == '"' || c == '\'' {
		quote := s.rest[:2]
		s.rest = s.rest[2:]
		end := s.rest.Pos(quote, 1)
		if end == 0 {
			literal, s.rest = s.rest, ""
		} else {
			literal, s.rest = s.rest[:2*(end-1)], s.rest[2*end:]
		}
		return "", literal
	}
	code = dateCode(s.rest)
	if code == "" {
		literal, s.rest = s.rest[:2], s.rest[2:]
		return "", literal
	}
	s.rest = s.rest[2*len(code):]
	if s.previous == 'h' && (code == "m" || code == "mm") {
		code = "nn"[:len(code)]
	}
	s.previous = code[0]
	return code, ""
}

func dateCode(mask Text) string {
	if len(mask) < 2 || mask[0] != 0 {
		return ""
	}
	if mask[1] == 'a' && len(mask) <= 10 {
		switch marker := mask.String(); marker {
		case "ampm", "am/pm", "a/p":
			return marker
		}
	}
	if strings.HasPrefix(string(mask), "\x00u\x00u\x00u") {
		return "uuu"
	}
	c := mask[1] | 0x20
	n := 1
	for n < 4 && 2*n+1 < len(mask) && mask[2*n] == 0 && mask[2*n+1]|0x20 == c {
		n++
	}
	return dateRun(c, n)
}

func dateRun(c byte, n int) string {
	switch c {
	case 'd':
		return "dddd"[:n]
	case 'm':
		return "mmmm"[:n]
	case 'y':
		return "yyyy"[:n&^1]
	case 'h':
		return "hh"[:min(n, 2)]
	case 'n':
		return "nn"[:min(n, 2)]
	case 's':
		return "ss"[:min(n, 2)]
	case 'z':
		if n >= 3 {
			return "zzz"
		}
		return "z"
	default:
		return ""
	}
}

// Only the last hour preceding a trailing AM/PM marker changes to 12-hour
// time. Locate that token without building a list proportional to the mask.
func dateTwelveHour(mask Text) int {
	if !strings.HasSuffix(string(mask), "\x00m") && !strings.HasSuffix(string(mask), "\x00p") {
		return 0
	}
	s := dateScanner{rest: mask}
	hour := 0
	for len(s.rest) >= 2 {
		start := len(s.rest)
		code, _ := s.next()
		switch code {
		case "h", "hh":
			hour = start
		case "ampm", "am/pm", "a/p":
			return hour
		}
	}
	return 0
}

func (f *dateFormats) format(r *Runtime, mask Text, t time.Time) any {
	hour := dateTwelveHour(mask)
	var out textBuilder
	s := dateScanner{rest: mask}
	for len(s.rest) >= 2 && !out.overflow {
		twelve := len(s.rest) == hour
		code, literal := s.next()
		if code != "" {
			literal = f.render(code, t, twelve)
		}
		out.add(literal)
	}
	return out.result(r)
}

func (f *dateFormats) meridiem(code string) (Text, Text) {
	switch code {
	case "am/pm":
		return TextOf("am"), TextOf("pm")
	case "a/p":
		return TextOf("a"), TextOf("p")
	default:
		return f.am, f.pm
	}
}

func (f *dateFormats) render(code string, t time.Time, twelve bool) Text {
	switch code {
	case "ampm", "am/pm", "a/p":
		am, pm := f.meridiem(code)
		// DWScript uses AM from hour 1 through 12 inclusive.
		if t.Hour() >= 1 && t.Hour() <= 12 {
			return am
		}
		return pm
	case "ddd":
		return TextOf(t.Weekday().String()[:3])
	case "dddd":
		return TextOf(t.Weekday().String())
	case "mmm":
		return TextOf(t.Month().String()[:3])
	case "mmmm":
		return TextOf(t.Month().String())
	case "uuu":
		return dateOffset(t)
	default:
		return TextOf(fmt.Sprintf("%0*d", len(code), dateNumber(code, t, twelve)))
	}
}

func dateNumber(code string, t time.Time, twelve bool) int {
	switch code {
	case "yy":
		return t.Year() % 100
	case "yyyy":
		return t.Year()
	case "m", "mm":
		return int(t.Month())
	case "d", "dd":
		return t.Day()
	case "h", "hh":
		if twelve {
			return (t.Hour()+11)%12 + 1
		}
		return t.Hour()
	case "n", "nn":
		return t.Minute()
	case "s", "ss":
		return t.Second()
	default:
		return t.Nanosecond() / int(time.Millisecond)
	}
}

func dateOffset(t time.Time) Text {
	_, offset := dateLocal(t).Zone()
	minutes := int(math.Round(float64(offset) / 60))
	sign := "+"
	if minutes < 0 {
		minutes = -minutes
		sign = "-"
	}
	s := fmt.Sprintf("UTC%s%d", sign, minutes/60)
	if minutes%60 != 0 {
		s += fmt.Sprintf(":%02d", minutes%60)
	}
	return TextOf(s)
}
