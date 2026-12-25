package rt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func textIntToStr(r *Runtime, a textArgs) any {
	n, base := a.number(0, 0), a.number(1, 10)
	if base < 2 || base > 36 {
		r.Fail(fmt.Sprintf("IntToStr() base must be between 2 and 36, got %d", base))
		return nil
	}
	return TextOf(strconv.FormatInt(n, int(base)))
}

func textRadix(name string) textOp {
	base := 16
	if name == "inttobin" {
		base = 2
	}
	return func(r *Runtime, a textArgs) any {
		n, width := a.number(0, 0), a.number(1, 0)
		digits := strings.ToUpper(strconv.FormatUint(uint64(n), base))
		if base == 2 && n < 0 {
			return TextOf(digits)
		}
		return padUnits(r, TextOf(digits), width, "\x000", true)
	}
}

func textByteSize(_ *Runtime, a textArgs) any {
	units := [...]string{"B", "kB", "MB", "GB", "TB"}
	n, i := float64(a.number(0, 0)), 0
	for math.Abs(n) >= 1024 && i < len(units)-1 {
		n /= 1024
		i++
	}
	return TextOf(strconv.FormatFloat(n, 'f', min(i, 2), 64) + " " + units[i])
}

func parseTextInt(s string, base int64, allowPrefix bool) (int64, bool) {
	if base < 2 || base > 36 {
		return 0, false
	}
	s = strings.TrimSpace(s)
	if allowPrefix && base == 16 {
		switch {
		case strings.HasPrefix(s, "0x"), strings.HasPrefix(s, "0X"):
			s = s[2:]
		case strings.HasPrefix(s, "$"):
			s = s[1:]
		}
	}
	n, err := strconv.ParseInt(s, int(base), 64)
	return n, err == nil
}

func textToInt(r *Runtime, a textArgs) any {
	s, base := a.text(0).String(), a.number(1, 10)
	if base < 2 || base > 36 {
		r.Fail(fmt.Sprintf("Invalid base for string to integer conversion (%d)", base))
		return nil
	}
	if n, ok := parseTextInt(s, base, true); ok {
		return n
	}
	if len(a) == 1 {
		r.Fail(fmt.Sprintf("%q is not a valid integer value", s))
	} else {
		r.Fail(fmt.Sprintf("%q is not a valid 64bit integer value in base %d", s, base))
	}
	return nil
}

func textToIntDef(r *Runtime, a textArgs) any {
	base := a.number(2, 10)
	if base < 2 || base > 36 {
		r.Fail(fmt.Sprintf("StrToIntDef() base must be between 2 and 36, got %d", base))
		return nil
	}
	if n, ok := parseTextInt(a.text(0).String(), base, false); ok {
		return n
	}
	return a[1]
}

func textHexToInt(r *Runtime, a textArgs) any {
	s := a.text(0).String()
	if n, ok := parseTextInt(s, 16, true); ok {
		return n
	}
	r.Fail(fmt.Sprintf("%q is not a valid hexadecimal number", s))
	return nil
}

func textToBool(_ *Runtime, a textArgs) any {
	s := strings.TrimSpace(a.text(0).String())
	switch strings.ToUpper(s) {
	case "YES", "Y", "TRUE", "T":
		return true
	case "NO", "N", "FALSE", "F":
		return false
	}
	if n, ok := parseTextInt(s, 10, false); ok {
		return n != 0
	}
	if len(a) == 2 {
		return a[1]
	}
	return false
}

func textToFloat(r *Runtime, a textArgs) any {
	s := a.text(0).String()
	if n, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return n
	}
	if len(a) == 2 {
		return a[1]
	}
	r.Fail(fmt.Sprintf("%q is not a valid floating point value", s))
	return nil
}

func textVarToFloatDef(r *Runtime, a textArgs) any {
	switch x := variantPayload(a[0]).(type) {
	case variantNil:
		return float64(0)
	case Text:
		s := strings.Replace(strings.TrimSpace(x.String()), ",", ".", 1)
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return n
		}
	case Null, int64, float64, bool:
		return r.NumberValue(x)
	}
	return a[1]
}

func (l *Layout) bindTextParse(f *Function) Builtin {
	// Both parsers require source text and a final writable argument.
	// Validate the arity here before inspecting the destination type.
	if len(f.Params) < 2 {
		return nil
	}
	addr := f.Params[len(f.Params)-1]
	if !l.kind(addr, Address) {
		return nil
	}
	elem := l.TypeKind(l.Types[addr].Elem)
	switch f.Name {
	case "trystrtoint":
		if elem == Integer && (l.signature(f, Boolean, String, Address) || l.signature(f, Boolean, String, Integer, Address)) {
			return textTryInt
		}
	case "trystrtofloat":
		if elem == Float && l.signature(f, Boolean, String, Address) {
			return textTryFloat
		}
	}
	return nil
}

func textTryInt(r *Runtime, args []any) any {
	base := int64(10)
	if len(args) == 3 {
		base = textArgs(args).number(1, 10)
	}
	n, ok := parseTextInt(textArgs(args).text(0).String(), base, false)
	if !ok {
		return false
	}
	return assignParsedNumber(r, args[len(args)-1], n)
}

func textTryFloat(r *Runtime, args []any) any {
	n, err := strconv.ParseFloat(strings.TrimSpace(textArgs(args).text(0).String()), 64)
	if err != nil {
		return false
	}
	return assignParsedNumber(r, args[1], n)
}

func assignParsedNumber(r *Runtime, addr, value any) any {
	// A var argument may refer to a projected field or array slot.
	ref := as[*Cell](addr)
	r.Assign(ref, value)
	if r.Failed() {
		return nil
	}
	return true
}
