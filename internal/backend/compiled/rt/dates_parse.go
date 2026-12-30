package rt

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// ParseDateTime returns zero on failure. The StrTo*Def overloads instead
// return their default, and native StrTo* raises a located script error.
// Keep the success bit separate because midnight and 1899-12-30 are zero.
func dateParse(name string, hasDefault bool) Builtin {
	return func(r *Runtime, args []any) any {
		f := r.dateFormats()
		text := r.StringValue(args[0])
		if name == "parsedatetime" {
			value, _ := f.parse(text, r.StringValue(args[1]), r.dateUseUTC(args, 2))
			return value
		}
		zone := 1
		if hasDefault {
			zone++
		}
		utc := r.dateUseUTC(args, zone)
		for _, mask := range f.masks(name) {
			if value, ok := f.parse(mask, text, utc); ok {
				return value
			}
		}
		if hasDefault {
			return args[1]
		}
		r.Fail(fmt.Sprintf(`Date/time parsing error for "%s"`, text))
		return nil
	}
}

func (f *dateFormats) masks(name string) []Text {
	switch name {
	case "strtodate":
		return []Text{f.shortDate, f.longDate}
	case "strtotime":
		return []Text{f.shortTime, f.longTime}
	default:
		sep := TextOf(" ")
		return []Text{
			f.shortDate + sep + f.shortTime, f.shortDate + sep + f.longTime,
			f.longDate + sep + f.longTime, f.longDate + sep + f.shortTime,
			f.shortDate, f.longDate,
		}
	}
}

type dateParser struct {
	*dateFormats
	rest Text
	dateParts
	period byte
}

func (f *dateFormats) parse(mask, text Text, utc bool) (float64, bool) {
	s := dateScanner{rest: mask}
	p := dateParser{dateFormats: f, rest: text}
	for len(s.rest) >= 2 {
		code, literal := s.next()
		if code == "" {
			if !strings.HasPrefix(string(p.rest), string(literal)) {
				return 0, false
			}
			p.rest = p.rest[len(literal):]
		} else if !p.field(code, s.rest) {
			return 0, false
		}
	}
	return p.value(utc)
}

func (p *dateParser) value(utc bool) (float64, bool) {
	// DWScript accepts a single unconsumed trailing code unit.
	if p.rest.Len() > 1 || !p.validTime() || p.period != 0 && p.hour > 12 {
		return 0, false
	}
	value := p.fraction()
	if p.year != 0 || p.month != 0 || p.day != 0 {
		if !p.validDate() {
			return 0, false
		}
		value = dateValue(p.calendar(utc))
	} else if utc {
		now := time.Now()
		p.year, p.month, p.day = now.Year(), int(now.Month()), now.Day()
		value = math.Mod(dateValue(p.calendar(true)), 1)
	}
	if p.period == 'p' {
		value += 0.5
	}
	return value, true
}

func (p *dateParser) field(code string, remaining Text) bool {
	switch code {
	case "ampm", "am/pm", "a/p":
		am, pm := p.meridiem(code)
		if p.takeName(am) {
			p.period = 'a'
			return true
		}
		if p.takeName(pm) {
			p.period = 'p'
			return true
		}
		return false
	case "ddd", "dddd", "mmm", "mmmm":
		return p.takeCalendarName(code)
	case "uuu":
		return false
	}
	limit := dateDigitLimit(code, remaining)
	n, v := 0, 0
	for n < limit && dateDigit(p.rest.Ord()) {
		v = v*10 + int(p.rest.Ord()-'0')
		p.rest = p.rest[2:]
		n++
	}
	if n < len(code) {
		return false
	}
	if code == "yy" && n == 2 {
		current := time.Now().Year()
		v += current / 100 * 100
		if v > current+50 {
			v -= 100
		}
	}
	p.store(code[0], v)
	return true
}

func dateDigit(c int64) bool { return c >= '0' && c <= '9' }

func dateDigitLimit(code string, remaining Text) int {
	switch {
	case code == "z":
		return 3
	case len(code) == 1:
		return 2
	case code == "yy" && dateCode(remaining) == "" && !dateDigit(remaining.Ord()):
		return 4
	default:
		return len(code)
	}
}

func (p *dateParser) store(key byte, v int) {
	switch key {
	case 'y':
		p.year = v
	case 'm':
		p.month = v
	case 'd':
		p.day = v
	case 'h':
		p.hour = v
	case 'n':
		p.minute = v
	case 's':
		p.second = v
	case 'z':
		p.millis = v
	}
}

func (p *dateParser) takeName(name Text) bool {
	if len(p.rest) < len(name) || !sameIdentifier(p.rest[:len(name)].String(), name.String()) {
		return false
	}
	p.rest = p.rest[len(name):]
	return true
}

func (p *dateParser) takeCalendarName(code string) bool {
	month := code[0] == 'm'
	count := 7
	if month {
		count = 12
	}
	for i := range count {
		var name string
		if month {
			name = time.Month(i + 1).String()
		} else {
			name = time.Weekday(i).String()
		}
		if len(code) == 3 {
			name = name[:3]
		}
		if p.takeName(TextOf(name)) {
			if month {
				p.month = i + 1
			}
			return true
		}
	}
	return false
}
