// Package mathlib emits typed JavaScript calls for DWScript numeric intrinsics.
package mathlib

import (
	_ "embed"
	"fmt"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

//go:embed runtime.js
var runtimeJS string

// Runtime returns the numeric helpers for inclusion in the script's private scope.
func Runtime() string { return runtimeJS }

type overload struct {
	helper  string
	params  []ir.Type
	result  ir.Type
	checked bool
}

func plain(helper string, result ir.Type, params ...ir.Type) overload {
	return overload{helper: helper, result: result, params: params}
}

func checked(helper string, result ir.Type, params ...ir.Type) overload {
	return overload{helper: helper, result: result, params: params, checked: true}
}

// Call returns an expression for a supported intrinsic declaration. Arguments
// are already evaluated by the SSA emitter. Only table entries supply JS names.
func Call(fn *ir.Function, args []string, pos token.Position) (string, bool) {
	if fn == nil || !fn.Builtin || len(fn.Params) != len(args) {
		return "", false
	}
	for _, sig := range calls[ident.Normalize(fn.Name)] {
		if fn.Return != sig.result || !slices.EqualFunc(fn.Params, sig.params, func(p *ir.Value, t ir.Type) bool { return p != nil && p.Type == t }) {
			continue
		}
		operands := strings.Join(args, ", ")
		if sig.checked {
			operands += fmt.Sprintf(", %d, %d", pos.Line, pos.Column)
		}
		return sig.helper + "(" + operands + ")", true
	}
	return "", false
}

const (
	integer = ir.Int
	float   = ir.Float
	boolean = ir.Bool
	variant = ir.Variant
)

func extrema(helper string) []overload {
	return []overload{
		plain(helper, integer, integer, integer), plain(helper, float, float, float),
		plain(helper, float, integer, float), plain(helper, float, float, integer),
		checked(helper, variant, variant, variant),
		checked(helper, variant, variant, integer), checked(helper, variant, integer, variant),
		checked(helper, variant, variant, float), checked(helper, variant, float, variant),
	}
}

// The scalar emitter handles Pi, numeric Sqr, Sqrt, Round(Float), Trunc and IsNaN(Float).
var calls = map[string][]overload{
	"float.mod": {plain("$mathMod", float, float, float)},
	"abs":       {plain("$mathAbsInt", integer, integer), plain("Math.abs", float, float), checked("$mathAbs", variant, variant)},
	"sqr":       {checked("$mathSqr", variant, variant)},
	"min":       extrema("$mathMin"),
	"max":       extrema("$mathMax"),
	"minint":    {plain("$mathMinInt", integer), plain("$mathMin", integer, integer, integer)},
	"maxint":    {plain("$mathMaxInt", integer), plain("$mathMax", integer, integer, integer)},
	"clampint":  {plain("$mathClamp", integer, integer, integer, integer)},
	"clamp":     {plain("$mathClamp", float, float, float, float)},
	"comparenum": {
		plain("$mathCompare", integer, integer, integer), plain("$mathCompare", integer, float, float),
		plain("$mathCompare", integer, integer, float), plain("$mathCompare", integer, float, integer),
	},
	"odd":         {plain("$mathOdd", boolean, integer)},
	"unsigned32":  {plain("$mathUnsigned32", integer, integer)},
	"popcount":    {plain("$mathPopCount", integer, integer)},
	"testbit":     {plain("$mathTestBit", boolean, integer, integer)},
	"factorial":   {checked("$mathFactorial", integer, integer)},
	"gcd":         {plain("$mathGcd", integer, integer, integer)},
	"lcm":         {plain("$mathLcm", integer, integer, integer)},
	"isprime":     {plain("$mathIsPrime", boolean, integer)},
	"leastfactor": {plain("$mathLeastFactor", integer, integer)},

	"round":      {checked("$mathRound", integer, variant)},
	"int":        {plain("Math.trunc", float, float)},
	"frac":       {plain("$mathFrac", float, float)},
	"floor":      {plain("$mathFloor", integer, float)},
	"ceil":       {plain("$mathCeil", integer, float)},
	"sign":       {plain("$mathSign", integer, float)},
	"power":      {plain("$mathPower", float, float, float)},
	"intpower":   {plain("$mathIntPower", float, float, integer)},
	"exp":        {plain("Math.exp", float, float)},
	"ln":         {checked("$mathLn", float, float)},
	"log2":       {checked("$mathLog2", float, float)},
	"log10":      {checked("$mathLog10", float, float)},
	"logn":       {checked("$mathLogN", float, float, float)},
	"infinity":   {plain("$mathInfinity", float)},
	"nan":        {plain("$mathNaN", float)},
	"isnan":      {plain("Number.isNaN", boolean, integer)},
	"isfinite":   {plain("Number.isFinite", boolean, float)},
	"isinfinite": {plain("$mathIsInfinite", boolean, float)},

	"sin":      {plain("Math.sin", float, float)},
	"cos":      {plain("Math.cos", float, float)},
	"tan":      {plain("Math.tan", float, float)},
	"cotan":    {checked("$mathCoTan", float, float)},
	"arcsin":   {checked("$mathArcSin", float, float)},
	"arccos":   {checked("$mathArcCos", float, float)},
	"arctan":   {plain("Math.atan", float, float)},
	"arctan2":  {plain("Math.atan2", float, float, float)},
	"degtorad": {plain("$mathDegToRad", float, float)},
	"radtodeg": {plain("$mathRadToDeg", float, float)},
	"hypot":    {plain("Math.hypot", float, float, float)},
	"sinh":     {plain("Math.sinh", float, float)},
	"cosh":     {plain("Math.cosh", float, float)},
	"tanh":     {plain("Math.tanh", float, float)},
	"arcsinh":  {plain("Math.asinh", float, float)},
	"arccosh":  {checked("$mathArcCosh", float, float)},
	"arctanh":  {checked("$mathArcTanh", float, float)},
	"haversine": {
		plain("$mathHaversine", float, float, float, float, float),
		plain("$mathHaversine", float, float, float, float, float, float),
	},

	"random":      {plain("$mathRandom", float)},
	"randomize":   {plain("$mathRandomize", ir.Void)},
	"randomint":   {checked("$mathRandomInt", integer, integer)},
	"setrandseed": {plain("$mathSetRandSeed", ir.Void, integer)},
	"randseed":    {plain("$mathRandSeed", integer)},
	"randg":       {plain("$mathRandG", float), plain("$mathRandG", float, float, float)},
}
