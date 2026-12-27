// Package datetime identifies concrete date/time builtin signatures for lowering.
package datetime

import (
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type signature struct {
	params  []ir.Type
	minimum int
	result  ir.Type
}

var signatures = buildSignatures()

// Signature resolves a date/time builtin at the supplied arity. TDateTime
// lowers to Float, and the optional DateTimeZone is its Integer ordinal.
// Procedures requiring reference arguments are handled separately by lowering.
func Signature(name string, arity int) (ret ir.Type, params []ir.Type, ok bool) {
	sig, ok := signatures[ident.Normalize(name)]
	if !ok || arity < sig.minimum || arity > len(sig.params) {
		return ir.Void, nil, false
	}
	return sig.result, slices.Clone(sig.params[:arity]), true
}

func buildSignatures() map[string]signature {
	const i, f, s = ir.Int, ir.Float, ir.String
	table := make(map[string]signature)
	add := func(names string, result ir.Type, minimum int, params ...ir.Type) {
		for name := range strings.FieldsSeq(names) {
			table[name] = signature{params: params, minimum: minimum, result: result}
		}
	}
	add("sleep", ir.Void, 1, i)
	add("encodedate", f, 3, i, i, i, i)
	add("encodetime", f, 4, i, i, i, i)
	add("encodedatetime", f, 7, i, i, i, i, i, i, i, i)
	add("now date time utcdatetime", f, 0)
	add("localdatetimetoutcdatetime utcdatetimetolocaldatetime", f, 1, f)
	add("incyear incmonth incweek incday inchour incminute incsecond incmillisecond", f, 1, f, i)
	add("daysbetween hoursbetween minutesbetween secondsbetween", i, 2, f, f)
	add("formatdatetime", s, 2, s, f, i)
	add("datetimetostr datetostr timetostr", s, 1, f, i)
	add("datetoiso8601 datetimetorfc822", s, 1, f)
	add("datetimetoiso8601", s, 1, f, s)
	add("strtodate strtodatetime strtotime", f, 1, s, i)
	add("strtodatedef strtodatetimedef strtotimedef", f, 2, s, f, i)
	add("parsedatetime", f, 2, s, s, i)
	add("iso8601todatetime rfc822todatetime", f, 1, s)
	add("unixtime unixtimemsec", i, 0)
	add("unixtimetodatetime", f, 1, f)
	add("unixtimemsectodatetime unixtimetolocaldatetime", f, 1, i)
	add("datetimetounixtime datetimetounixtimemsec localdatetimetounixtime", i, 1, f)
	add("yearof monthof monthofyear dayof dayofmonth hourof minuteof secondof", i, 1, f)
	add("dayofweek dayoftheweek dayofyear weeknumber datetoweeknumber yearofweek datetoyearofweek", i, 1, f)
	add("isleapyear", ir.Bool, 1, i)
	add("firstdayofyear firstdayofnextyear firstdayofmonth firstdayofnextmonth firstdayofweek", f, 1, f)
	return table
}
