package irexec

import (
	"fmt"
	"math"
	"strconv"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/dwsstring"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type intrinsic func(*machine, *ir.Instr, []value) (value, error)

// Bind only known signatures. In the IR a builtin declaration, like any
// other declaration, can have an arbitrary parameter and return type.
func bind(fn *ir.Function) intrinsic {
	name := ident.Normalize(fn.Name)
	switch name {
	case "copy", "string.copy":
		return bindCopy(fn, name == "string.copy")
	case "print", "println":
		return bindPrinter(fn, name == "println")
	case "pi":
		if fn.Return == ir.Float && len(fn.Params) == 0 {
			return func(*machine, *ir.Instr, []value) (value, error) { return float(math.Pi), nil }
		}
	case "variant.nil", "variant.unassigned", "variant.assign":
		return bindVariant(fn, name)
	case "floattostr":
		if fn.Return == ir.String && len(fn.Params) == 2 && fn.Params[0].Type == ir.Float && fn.Params[1].Type == ir.Int {
			return fixed
		}
	}
	if len(fn.Params) != 1 {
		return nil
	}
	return bindUnary(signature{name, fn.Params[0].Type, fn.Return})
}

func bindVariant(fn *ir.Function, name string) intrinsic {
	switch name {
	case "variant.nil", "variant.unassigned":
		if fn.Return == ir.Variant && len(fn.Params) == 0 {
			return func(*machine, *ir.Instr, []value) (value, error) {
				return value{typ: ir.Variant, nilValue: name == "variant.nil"}, nil
			}
		}
	case "variant.assign":
		if fn.Return == ir.Variant && len(fn.Params) == 2 && fn.Params[0].Type == ir.Variant && fn.Params[1].Type == ir.Variant {
			return func(_ *machine, _ *ir.Instr, args []value) (value, error) { return args[1], nil }
		}
	}
	return nil
}

func bindCopy(fn *ir.Function, method bool) intrinsic {
	if fn.Return != ir.String || (len(fn.Params) != 2 && len(fn.Params) != 3) || fn.Params[0].Type != ir.String || fn.Params[1].Type != ir.Int || len(fn.Params) == 3 && fn.Params[2].Type != ir.Int {
		return nil
	}
	return func(m *machine, _ *ir.Instr, args []value) (value, error) {
		s, start := args[0].s, args[1].i
		m.stringBytes -= len(s)
		if m.stringBytes < 0 {
			return value{}, fmt.Errorf("%w: IR string limit exceeded", backend.ErrUnsupported)
		}
		if method {
			start = max(1, start)
		}
		count := int64(len(s))
		if len(args) == 3 {
			count = args[2].i
		}
		return str(dwsstring.Copy(s, start, count)), nil
	}
}

func bindUnary(sig signature) intrinsic {
	switch sig {
	case signature{"chr", ir.Int, ir.String}:
		return func(_ *machine, in *ir.Instr, args []value) (value, error) {
			n := args[0].i
			if n < 0 || n > utf8.MaxRune {
				return value{}, fault(in, fmt.Sprintf("Invalid codepoint: %d", n))
			}
			return str(string(rune(n))), nil
		}
	case signature{"sqrt", ir.Float, ir.Float}:
		return func(_ *machine, in *ir.Instr, args []value) (value, error) {
			f := args[0].f
			if f < 0 {
				return value{}, fault(in, fmt.Sprintf("Sqrt() of negative number (%f)", f))
			}
			return float(math.Sqrt(f)), nil
		}
	}
	op := unary[sig]
	if op == nil {
		return nil
	}
	return func(_ *machine, _ *ir.Instr, args []value) (value, error) { return op(args[0]), nil }
}

func bindPrinter(fn *ir.Function, newline bool) intrinsic {
	if fn.Return != ir.Void {
		return nil
	}
	for _, p := range fn.Params {
		if p.Type > ir.Variant {
			return nil
		}
	}
	return func(m *machine, _ *ir.Instr, args []value) (value, error) {
		for _, arg := range args {
			if err := m.write(arg.text()); err != nil {
				return value{}, err
			}
		}
		if newline {
			return value{}, m.write("\n")
		}
		return value{}, nil
	}
}

func (m *machine) write(s string) error {
	if len(s) > maxOutput-m.out.Len() {
		return fmt.Errorf("%w: IR output limit exceeded", backend.ErrUnsupported)
	}
	m.out.WriteString(s)
	return nil
}

type signature struct {
	name     string
	from, to ir.Type
}

func text(v value) value { return str(v.text()) }

var unary = map[signature]func(value) value{
	// This scalar-only runner has no dynamic Variant operators that
	// distinguish an expression result from its boxed payload.
	{"variant.box", ir.Variant, ir.Variant}:    func(v value) value { return v },
	{"variant.result", ir.Variant, ir.Variant}: func(v value) value { return v },
	{"variant.truthy", ir.Variant, ir.Bool}: func(v value) value {
		// The scalar payload occupies only its active field. An unassigned
		// Variant has all fields at their zero values.
		return boolean(v.b || v.i != 0 || v.f != 0 || v.s != "")
	},
	{"inttostr", ir.Int, ir.String}:     text,
	{"booltostr", ir.Bool, ir.String}:   text,
	{"floattostr", ir.Float, ir.String}: text,
	{"string", ir.Variant, ir.String}:   text,
	{"string", ir.Int, ir.String}:       text,
	{"string", ir.Float, ir.String}:     text,
	{"string", ir.Bool, ir.String}:      text,
	{"string", ir.String, ir.String}:    text,
	{"round", ir.Float, ir.Int}:         func(v value) value { return integer(int64(math.RoundToEven(v.f))) },
	{"trunc", ir.Float, ir.Int}:         func(v value) value { return integer(int64(v.f)) },
	{"isnan", ir.Float, ir.Bool}:        func(v value) value { return boolean(math.IsNaN(v.f)) },
	{"sqr", ir.Float, ir.Float}:         func(v value) value { return float(v.f * v.f) },
	{"sqr", ir.Int, ir.Int}:             func(v value) value { return integer(v.i * v.i) },
	{"ord", ir.Bool, ir.Int}:            func(v value) value { return integer(ordinal(v.b)) },
	{"ord", ir.String, ir.Int}: func(v value) value {
		if v.s == "" {
			return integer(0)
		}
		r, _ := utf8.DecodeRuneInString(v.s)
		return integer(int64(r))
	},
}

func ordinal(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func fixed(_ *machine, _ *ir.Instr, args []value) (value, error) {
	f, n := args[0].f, args[1].i
	if n > 15 {
		return text(args[0]), nil
	}
	if n < 0 {
		factor := math.Pow10(int(-max(n, -309)))
		f = math.Round(f/factor) * factor
		n = 0
	}
	return str(strconv.FormatFloat(f, 'f', int(n), 64)), nil
}
