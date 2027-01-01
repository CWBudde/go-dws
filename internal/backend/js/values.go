package js

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

// Separate prefixes protect reserved words, runtime imports and outer names
// from shadowing. Debug labels are arbitrary strings, not JavaScript source.
type nameSet map[string]int

func (names nameSet) claim(prefix, source string) string {
	if source == "" {
		n := names[prefix]
		names[prefix]++
		return prefix + "$" + strconv.Itoa(n)
	}
	base := identifier(prefix, source)
	n := names[base]
	names[base]++
	if n == 0 {
		return base
	}
	return base + "$" + strconv.Itoa(n)
}

func identifier(prefix, source string) string {
	var key strings.Builder
	key.WriteString(prefix)
	for _, r := range source {
		// JS engines can use a different Unicode version. Some Go letters
		// (notably U+2E2F) are Pattern_Syntax and never valid JS names.
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			key.WriteRune(r)
		} else {
			key.WriteString("$u" + strconv.FormatInt(int64(r), 16) + "_")
		}
	}
	return key.String()
}

func (e *emitter) initial(t ir.Type) string {
	initial := "undefined"
	switch t {
	case ir.Bool:
		initial = "false"
	case ir.Int:
		initial = "0n"
	case ir.Float:
		initial = "0"
	case ir.String:
		initial = "\"\""
	case ir.Exception:
		initial = "null"
	default:
		d := e.definition(t)
		switch {
		case e.inline(t):
			initial = e.constructor(t) + "()"
		case d.Kind == ir.ArrayType:
			initial = "[]"
		case e.objectType(t), d.Kind == ir.FunctionType, d.Kind == ir.ClassRefType:
			initial = "null"
		case d.Kind == ir.MapType:
			initial = "new $Assoc()"
		case d.Kind == ir.SetType:
			initial = "$emptySet"
		case d.Kind == ir.EnumType:
			initial = "0n"
			if len(d.Members) > 0 {
				initial = strconv.FormatInt(d.Members[0].Ordinal, 10) + "n"
			}
		}
	}
	return initial
}

func (e *emitter) cell(t ir.Type) string {
	initial := e.initial(t)
	return "{ value: " + initial + " }"
}

func quoted(v string) string {
	// JSON quotes control characters, line separators and embedded quotes.
	encoded, _ := json.Marshal(v) //nolint:errcheck // Plain strings always encode to JSON.
	return string(encoded)
}

func literal(in *ir.Instr) string {
	switch v := in.Literal.(type) {
	case bool:
		return strconv.FormatBool(v)
	case int64:
		s := strconv.FormatInt(v, 10) + "n"
		if v < 0 {
			return "(" + s + ")"
		}
		return s
	case float64:
		if math.IsInf(v, 1) {
			return "Infinity"
		}
		if math.IsInf(v, -1) {
			return "(-Infinity)"
		}
		if math.IsNaN(v) {
			return "NaN"
		}
		s := strconv.FormatFloat(v, 'g', -1, 64)
		if math.Signbit(v) {
			return "(" + s + ")"
		}
		return s
	case string:
		return quoted(v)
	default:
		if in.Result.Type == ir.Variant {
			return "undefined"
		}
		return "null"
	}
}

// Only constants and addresses of global cells can safely be substituted
// everywhere. A load must still take its snapshot before subsequent stores.
// Scan before emitting since dispatcher case order need not follow dominance.
func (e *emitter) bindConstants(body structure.Seq) {
	for _, stmt := range body {
		switch s := stmt.(type) {
		case *structure.Exec:
			if e.constants != nil {
				// Replace only this emission's structured instruction.
				// The verified SSA can be emitted again with other flags.
				s.Instr = e.fold(s.Instr)
			}
			in := s.Instr
			switch in.Op {
			case ir.OpConst:
				e.values[in.Result] = literal(in)
			case ir.OpGlobal:
				e.values[in.Result] = e.globals[in.Global]
			}
		case *structure.If:
			e.bindConstants(s.Then)
			e.bindConstants(s.Else)
		case *structure.Scope:
			e.bindConstants(s.Body)
		case *structure.Loop:
			e.bindConstants(s.Body)
		case *structure.Try:
			e.bindConstants(s.Body)
			e.bindConstants(s.Handler)
		case *structure.Dispatch:
			for _, c := range s.Cases {
				e.bindConstants(c)
			}
		}
	}
}
