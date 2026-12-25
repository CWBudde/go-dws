package rt

import (
	"fmt"
	"strings"
)

var variantCalls = variantLibrary()

func (l *Layout) bindVariant(f *Function) Builtin { return variantCalls.bind(l, f) }

func variantLibrary() serviceTable {
	t := make(serviceTable)
	t.add("variant.null", func(*Runtime, []any) any { return Null{} }, Variant)
	t.add("variant.unassigned", func(*Runtime, []any) any { return explicitUnassigned{} }, Variant)
	t.add("variant.nil", func(*Runtime, []any) any { return variantNil{} }, Variant)
	t.add("variant.box", func(_ *Runtime, args []any) any { return boxVariantResult(args[0]) }, Variant, Variant)
	t.add("variant.assign", assignVariant, Variant, Variant, Variant)
	t.add("variant.result", markVariantResult, Variant, Variant)
	t.add("variant.nativeparse", variantNativeParse, Variant, String)
	t.add("variant.index", variantIndex, Variant, Variant, Integer)
	t.add("variant.index", variantIndex, Variant, Variant, String)
	t.add("variant.lengthmember", variantLengthMember, Variant, Variant, String)
	t.add("variant.neg", variantNeg, Variant, Variant)
	t.add("variant.not", variantNot, Variant, Variant)
	t.add("variant.not", variantCheck(func(x any) bool { return !truthy(x) }), Boolean, Variant)
	t.add("variant.truthy", variantCheck(truthy), Boolean, Variant)
	for _, k := range []Kind{Variant, Integer, Float, Boolean, String} {
		variantKindCalls(t, k)
		variantConversionCalls(t, k)
		variantOperatorCalls(t, k)
	}
	return t
}

func variantCheck(check func(any) bool) Builtin {
	return func(_ *Runtime, args []any) any { return check(scalar(args[0])) }
}

func variantKindCalls(t serviceTable, k Kind) {
	t.add("varisnull", variantCheck(func(x any) bool { _, ok := x.(Null); return ok }), Boolean, k)
	t.add("varisempty varisclear", variantCheck(func(x any) bool { return x == nil }), Boolean, k)
	t.add("defined", variantCheck(func(x any) bool { return x != nil }), Boolean, k)
	t.add("varisstr", variantCheck(func(x any) bool { _, ok := x.(Text); return ok }), Boolean, k)
	t.add("varisnumeric", variantCheck(numeric), Boolean, k)
	t.add("varisarray", variantCheck(variantArray), Boolean, k)
	t.add("vartype", func(_ *Runtime, args []any) any { return variantType(args[0]) }, Integer, k)
}

func variantConversionCalls(t serviceTable, k Kind) {
	t.add("vartostr", variantToString, String, k)
	t.add("vartoint", variantToInt, Integer, k)
	t.add("vartointdef", variantToInt, Integer, k, Integer)
	t.add("vartofloat", variantToFloat, Float, k)
	if k != Variant {
		// The text library supplies the original Variant overload.
		t.add("vartofloatdef", func(r *Runtime, a []any) any { return textVarToFloatDef(r, a) }, Float, k, Float)
	}
	t.add("varastype", variantAsType, Variant, k, Integer)
}

// A scalar on either side keeps its declared kind. A binary operation
// with no Variant operand instead belongs to the typed IR instructions.
func variantOperatorCalls(t serviceTable, k Kind) {
	add := func(op string, fn Builtin, result Kind) {
		t.add("variant."+op, fn, result, Variant, k)
		if k != Variant {
			t.add("variant."+op, fn, result, k, Variant)
		}
	}
	for op := range strings.FieldsSeq("add sub mul div checkeddiv intdiv mod and or xor shl shr") {
		add(op, variantBinary(op), Variant)
	}
	for op := range strings.FieldsSeq("eq ne lt le gt ge strict") {
		add(op, variantCompare(op), Boolean)
	}
}

func variantArray(x any) bool {
	switch v := x.(type) {
	case *Array:
		return v != nil
	case *jsonValue:
		return v != nil && v.array
	default:
		return false
	}
}

// DWScript VarType codes describe the connector's original type. A JSON
// integer still carries its exact int64 payload during arithmetic.
func variantType(v any) int64 {
	switch x := boxVariantResult(v).(type) {
	case nil, interfaceView, explicitUnassigned, variantNil:
		return 0
	case Null:
		return 1
	case float64:
		return 5
	case bool:
		return 11
	case int64:
		return 20
	case Text:
		return 256
	case *jsonValue:
		switch x.leaf.(type) {
		case Null:
			return 1
		case bool:
			return 11
		case Text:
			return 8
		case int64, float64:
			return 5
		}
	}
	if variantArray(unboxInline(v)) {
		return 0x2000 | 12
	}
	return 9
}

// VarToStr and VarAsType return empty text for nil. An explicit String
// cast instead uses the same spelling as Print.
func variantToString(r *Runtime, args []any) any {
	if _, ok := variantPayload(args[0]).(variantNil); ok {
		return Text("")
	}
	return r.StringValue(args[0])
}

// VarToInt truncates fractional values and requires a complete decimal
// literal, unlike an explicit Integer cast.
func variantToInt(r *Runtime, args []any) any {
	switch x := variantPayload(args[0]).(type) {
	case *jsonValue:
		if len(args) == 1 {
			r.Fail("cannot convert JSON to Integer")
			return nil
		}
	case bool, int64:
		return r.IntegerValue(x)
	case float64:
		return mathTrunc(x)
	case Text:
		s := x.String()
		if len(args) == 2 || s == strings.TrimSpace(s) {
			if n, ok := parseTextInt(s, 10, false); ok {
				return n
			}
		}
	case nil, Null, variantNil:
		if len(args) == 1 {
			return int64(0)
		}
	}
	if len(args) == 2 {
		return args[1]
	}
	r.Fail(fmt.Sprintf("cannot convert string '%s' to Integer", r.StringValue(args[0])))
	return nil
}

func variantToFloat(r *Runtime, args []any) any {
	if _, ok := args[0].(*jsonValue); ok {
		r.Fail("cannot convert JSON to Float")
		return nil
	}
	if nullish(variantPayload(args[0])) {
		return float64(0)
	}
	if n := textVarToFloatDef(r, textArgs{args[0], nil}); n != nil {
		return n
	}
	r.Fail(fmt.Sprintf("cannot convert string '%s' to Float", r.StringValue(args[0])))
	return nil
}

func variantAsType(r *Runtime, args []any) any {
	code := as[int64](args[1])
	switch code {
	case 0:
		return variantNil{}
	case 2, 3, 17, 18, 19, 20:
		return variantToInt(r, args[:1])
	case 4, 5, 6:
		return variantToFloat(r, args[:1])
	case 8, 256, 258:
		return variantToString(r, args)
	case 11:
		if _, ok := args[0].(*jsonValue); ok {
			r.Fail("cannot convert JSON to Boolean")
			return nil
		}
		return truthy(args[0])
	default:
		r.Fail(fmt.Sprintf("unsupported VarType code: %d", code))
		return nil
	}
}
