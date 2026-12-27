package rt

import (
	"fmt"
	"strings"
	"time"
)

func dateISOText(r *Runtime, args []any) any {
	t, ok := r.dateCivil(r.NumberValue(args[0]))
	if !ok {
		return nil
	}
	var precision string
	if len(args) == 2 {
		precision = r.StringValue(args[1]).String()
	}
	layout := "2006-01-02T15:04"
	if precision == "msec" {
		layout += ":05.000"
	} else if precision == "sec" || t.Second() != 0 {
		layout += ":05"
	}
	return TextOf(t.Format(layout + "Z"))
}

// ISO8601ToDateTime accepts basic and extended dates independently of the
// clock's separator. The clock fixes the offset syntax. Scan explicitly so
// a bad digit, separator or date raises its own script-visible diagnostic.
type dateISOReader struct {
	rest    Text
	failure string
}

func (p *dateISOReader) take(c int64) bool {
	if p.rest.Ord() != c {
		return false
	}
	p.rest = p.rest[2:]
	return true
}

func (p *dateISOReader) reject(message string) {
	if p.failure == "" {
		p.failure = message
	}
}

func (p *dateISOReader) digits(n int) int {
	v := 0
	for range n {
		c := p.rest.Ord()
		if !dateDigit(c) {
			p.reject(fmt.Sprintf("Unexpected character (%d) instead of digit", c))
			return 0
		}
		v = v*10 + int(c-'0')
		p.rest = p.rest[2:]
	}
	return v
}

func (p *dateISOReader) calendar() dateParts {
	var d dateParts
	d.year = p.digits(4)
	dash := p.take('-')
	d.month = p.digits(2)
	if dash && !p.take('-') {
		p.reject(`"-" expected after month`)
	}
	d.day = p.digits(2)
	if !d.validDate() {
		p.reject("Invalid argument to date encode")
	}
	return d
}

func (p *dateISOReader) fraction() int {
	v := p.digits(1)
	n := 1
	for n < 6 && dateDigit(p.rest.Ord()) {
		v = v*10 + p.digits(1)
		n++
	}
	for n < 3 {
		v *= 10
		n++
	}
	for n > 3 {
		v /= 10
		n--
	}
	return v
}

func (p *dateISOReader) clock(d *dateParts) bool {
	if !p.take('T') && !p.take('t') && !p.take(' ') {
		p.reject(`"T" expected after date`)
	}
	d.hour = p.digits(2)
	colon := p.take(':')
	d.minute = p.digits(2)
	if c := p.rest.Ord(); c == ':' || dateDigit(c) {
		if colon && !p.take(':') {
			p.reject(`":" expected after minutes`)
		}
		if !colon && c == ':' {
			p.reject(`Unexpected ":" after minutes`)
		}
		d.second = p.digits(2)
		if p.take('.') {
			d.millis = p.fraction()
		}
	}
	if !d.validTime() {
		p.reject("Invalid argument to time encode")
	}
	return colon
}

func (p *dateISOReader) offset(colon bool) time.Duration {
	if p.take('Z') || p.take('z') || len(p.rest) == 0 {
		return 0
	}
	sign := 1
	if p.take('-') {
		sign = -1
	} else if !p.take('+') {
		return 0
	}
	h, m := p.digits(2), 0
	if c := p.rest.Ord(); c == ':' || dateDigit(c) {
		if colon && !p.take(':') {
			p.reject(`":" expected after offset hours`)
		}
		m = p.digits(2)
	}
	return time.Duration(sign*(h*60+m)) * time.Minute
}

func dateParseISO(r *Runtime, args []any) any {
	p := dateISOReader{rest: r.StringValue(args[0])}
	if p.rest == "" {
		return 0.0
	}
	parts := p.calendar()
	var offset time.Duration
	if p.failure == "" && p.rest != "" {
		colon := p.clock(&parts)
		offset = p.offset(colon)
	}
	if p.rest != "" {
		p.reject("Unsupported or invalid ISO8601 format")
	}
	if p.failure != "" {
		r.Fail(p.failure)
		return nil
	}
	return dateValue(parts.calendar(false).Add(-offset))
}

func dateParseRFC(r *Runtime, args []any) any {
	text := r.StringValue(args[0]).String()
	if _, rest, ok := strings.Cut(text, ","); ok {
		text = strings.TrimSpace(rest)
	}
	text, _, _ = strings.Cut(text, " (")
	for _, layout := range []string{
		"02 Jan 2006 15:04:05 -0700", "02 Jan 2006 15:04:05 MST",
		"02 Jan 2006 15:04 -0700", "02 Jan 2006 15:04 MST",
		"02 Jan 06 15:04:05 -0700", "02 Jan 06 15:04:05 MST",
		time.RFC822Z, time.RFC822, "Mon Jan 02 2006 15:04:05 GMT-0700",
	} {
		if t, err := time.ParseInLocation(layout, text, time.UTC); err == nil {
			return dateValue(t.UTC())
		}
	}
	return 0.0
}
