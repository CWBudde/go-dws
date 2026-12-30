package rt

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// Null distinguishes a Variant containing Null from an unassigned Variant.
type Null struct{}

// A zero slot or missing JSON member is represented by nil. These explicit
// values remain distinguishable for ordinary and strict comparisons.
type explicitUnassigned struct{}
type variantNil struct{}

// Only scalar operator results carry this marker. An inferred local or a
// branch can preserve it until a typed assignment boxes the result.
type variantResult struct{ value any }

func boxVariantResult(v any) any {
	if result, ok := v.(variantResult); ok {
		return result.value
	}
	return v
}

// Keep the identity of a Variant holding an interface even when the
// underlying receiver is nil.
type interfaceView struct{ object *Object }

func (v interfaceView) retain(r *Runtime)  { v.object.retain(r) }
func (v interfaceView) release(r *Runtime) { v.object.release(r) }

// Native JSON connectors retain leaf types and the original order of keys.
type jsonValue struct {
	leaf  any
	keys  []string
	items []*jsonValue
	array bool
}

// variantPayload removes evaluation markers without changing the kind
// of a JSON connector passed to a library or used as a collection key.
func variantPayload(v any) any {
	if _, ok := v.(explicitUnassigned); ok {
		return nil
	}
	return boxVariantResult(v)
}

func scalar(v any) any {
	v = unboxInline(variantPayload(v))
	if j, ok := v.(*jsonValue); ok && j.leaf != nil {
		return j.leaf
	}
	return v
}

func realText(x float64) string {
	switch {
	case x == 0:
		return "0"
	case math.IsNaN(x):
		return "NAN"
	case math.IsInf(x, -1):
		return "-INF"
	case math.IsInf(x, 1):
		return "INF"
	}
	s := strconv.FormatFloat(x, 'G', 15, 64)
	mantissa, exponent, ok := strings.Cut(s, "E")
	if !ok {
		return s
	}
	n, err := strconv.Atoi(exponent)
	if err != nil {
		return s
	}
	return mantissa + "E" + strconv.Itoa(n)
}

func fixed(x float64, places int64) Text {
	if places > 15 {
		return TextOf(realText(x))
	}
	if places < 0 {
		scale := math.Pow10(int(min(-max(places, -309), 309)))
		x = math.Round(x/scale) * scale
		places = 0
	}
	return TextOf(strconv.FormatFloat(x, 'f', int(places), 64))
}

// StringValue converts a script scalar for explicit casts and library calls.
func (r *Runtime) StringValue(value any) Text {
	if j, ok := value.(*jsonValue); ok {
		return r.jsonText(j)
	}
	switch x := scalar(value).(type) {
	case Text:
		return x
	case bool:
		if x {
			return TextOf("True")
		}
		return TextOf("False")
	case int64:
		return TextOf(strconv.FormatInt(x, 10))
	case float64:
		return TextOf(realText(x))
	case nil, Null:
		return ""
	case variantNil:
		return TextOf("nil")
	case ClassRef:
		if x != 0 {
			return TextOf(r.Types[x].Name)
		}
	case *Object:
		if x != nil {
			return TextOf(r.Types[x.Type].Name + " instance")
		}
	case interfaceView:
		if x.object == nil {
			return TextOf("nil")
		}
		return TextOf("TInterfaceSymbol")
	}
	return ""
}

// PrintArgument preserves the declared view of an object. Both class and
// interface registers store the same receiver, but their display differs.
func (r *Runtime) PrintArgument(t ID, v any) string {
	switch r.TypeKind(t) {
	case Class:
		if v == nil || v == (*Object)(nil) {
			return "nil"
		}
	case Interface:
		v = interfaceView{as[*Object](v)}
	}
	return r.PrintText(v)
}

// PrintText renders a compiled value for Print or PrintLn.
func (r *Runtime) PrintText(v any) string {
	if _, ok := v.(Null); ok {
		return "Null"
	}
	return r.StringValue(v).String()
}

var (
	integerPrefix = regexp.MustCompile(`^[+-]?[0-9]+`)
	floatPrefix   = regexp.MustCompile(`(?i)^[+-]?(?:NaN|Inf(?:inity)?|0x(?:[\da-f]+\.?[\da-f]*|\.[\da-f]+)p[+-]?\d+|(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?)`)
)

// IntegerValue casts a scalar using nearest-even rounding and a signed
// decimal prefix for textual numeric input.
func (r *Runtime) IntegerValue(value any) int64 {
	switch x := scalar(value).(type) {
	case variantNil:
		r.Fail("cannot cast NIL to Integer")
	case bool:
		if x {
			return 1
		}
	case nil, Null:
		if _, ok := value.(*jsonValue); ok {
			r.Fail("Not a value")
		}
	case int64:
		return x
	case float64:
		return int64(math.RoundToEven(x))
	case Text:
		s := integerPrefix.FindString(strings.TrimSpace(x.String()))
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return n
		}
		r.Fail(fmt.Sprintf("cannot convert string '%s' to Integer", x))
	default:
		r.Fail("cannot cast OBJECT to Integer")
	}
	return 0
}

// NumberValue casts a scalar to a DWScript Float.
func (r *Runtime) NumberValue(value any) float64 {
	switch x := scalar(value).(type) {
	case variantNil:
		r.Fail("cannot cast NIL to Float")
	case float64:
		return x
	case nil, Null, bool, int64:
		return float64(r.IntegerValue(value))
	case Text:
		s := floatPrefix.FindString(strings.TrimSpace(x.String()))
		if n, err := strconv.ParseFloat(s, 64); err == nil {
			return n
		}
		r.Fail(fmt.Sprintf("cannot convert string '%s' to Float", x))
	default:
		r.Fail("cannot cast OBJECT to Float")
	}
	return 0
}

func truthy(v any) bool {
	switch x := scalar(v).(type) {
	case nil, Null, variantNil:
		return false
	case bool:
		return x
	case Text:
		return x != ""
	case int64:
		return x != 0
	case float64:
		return x != 0
	case interfaceView:
		return x.object != nil
	default:
		return true
	}
}

func booleanValue(v any) bool {
	x, ok := scalar(v).(Text)
	if !ok {
		return truthy(v)
	}
	s := strings.TrimSpace(x.String())
	if sameIdentifier(s, "t") || sameIdentifier(s, "true") || sameIdentifier(s, "y") || sameIdentifier(s, "yes") {
		return true
	}
	n, err := strconv.ParseFloat(s, 64)
	return err == nil && n != 0
}

func numeric(v any) bool {
	switch v.(type) {
	case int64, float64:
		return true
	}
	return false
}

func nullish(v any) bool {
	switch v.(type) {
	case nil, Null, variantNil:
		return true
	}
	return false
}

// Equal compares script values. Keep integer comparisons at full width,
// including text interpreted as a complete signed decimal integer.
func (r *Runtime) Equal(a, b any) bool {
	a, b = scalar(a), scalar(b)
	if nullish(a) || nullish(b) {
		return nullish(a) && nullish(b)
	}
	if a == b {
		return true
	}
	if s, ok := a.(Text); ok && numeric(b) {
		a = parseNumber(s)
	}
	if s, ok := b.(Text); ok && numeric(a) {
		b = parseNumber(s)
	}
	if numeric(a) && numeric(b) {
		if x, ok := a.(int64); ok {
			if y, ok := b.(int64); ok {
				return x == y
			}
		}
		return r.NumberValue(a) == r.NumberValue(b)
	}
	switch a.(type) {
	case Text, bool, int64, float64:
		switch b.(type) {
		case Text, bool, int64, float64:
			return r.StringValue(a) == r.StringValue(b)
		}
	}
	return false
}

func parseNumber(x Text) any {
	s := strings.TrimSpace(x.String())
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		return n
	}
	if n, err := strconv.ParseFloat(s, 64); err == nil {
		return n
	}
	return math.NaN()
}
