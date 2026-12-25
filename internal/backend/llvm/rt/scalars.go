package rt

import "fmt"

var scalarCalls = scalarLibrary()

func (l *Layout) bindScalar(f *Function) Builtin { return scalarCalls.bind(l, f) }

func scalarLibrary() serviceTable {
	s := make(serviceTable)
	for _, k := range []Kind{Integer, Float, Boolean, String, Variant} {
		s.add("string", func(r *Runtime, args []any) any { return r.StringValue(args[0]) }, String, k)
	}
	for _, k := range []Kind{Integer, Variant} {
		s.add("inttostr", integerString, String, k)
	}
	for _, k := range []Kind{Boolean, Variant} {
		s.add("booltostr", func(r *Runtime, a []any) any { return r.StringValue(booleanValue(a[0])) }, String, k)
		s.add("ord", scalarOrdinal, Integer, k)
	}
	for _, k := range []Kind{Float, Variant} {
		s.optional("floattostr", floatString, String, k, Integer)
	}
	s.add("currentstacktrace", func(r *Runtime, _ []any) any { return TextOf(r.trace(r.At)) }, String)
	return s
}

func scalarOrdinal(r *Runtime, a []any) any {
	switch v := variantPayload(a[0]).(type) {
	case Text:
		return v.Ord()
	case bool, int64, float64:
		return r.IntegerValue(v)
	default:
		r.Fail("Ord() expects enum, boolean, integer, or string")
		return nil
	}
}

func integerString(r *Runtime, a []any) any {
	if s, ok := scalar(a[0]).(Text); ok {
		n, valid := parseTextInt(s.String(), 10, false)
		if !valid {
			r.Fail("Could not cast variant from String to Integer")
			return nil
		}
		return r.StringValue(n)
	}
	return r.StringValue(r.IntegerValue(a[0]))
}

func floatString(r *Runtime, a []any) any {
	var n float64
	if s, ok := scalar(a[0]).(Text); ok {
		var valid bool
		n, valid = textVarToFloatDef(r, textArgs{s, nil}).(float64)
		if !valid {
			r.Fail(fmt.Sprintf("%q is not a valid floating point value", s.String()))
			return nil
		}
	} else {
		n = r.NumberValue(a[0])
	}
	if len(a) == 2 {
		places := as[int64](a[1])
		return fixed(n, places)
	}
	return r.StringValue(n)
}
