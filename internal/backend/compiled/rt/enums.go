package rt

import (
	"fmt"
	"slices"
	"strings"
)

func (l *Layout) bindEnum(f *Function) Builtin {
	switch f.Name {
	case "enum.name":
		if l.signature(f, String, Enum) {
			members := l.Types[f.Params[0]].Members
			return func(_ *Runtime, args []any) any {
				i := enumIndex(members, as[int64](args[0]))
				if i < 0 {
					return TextOf("?")
				}
				return TextOf(members[i].Name)
			}
		}
	case "enum.byname":
		if l.signature(f, Enum, String) {
			members := l.Types[f.Return].Members
			return func(_ *Runtime, args []any) any {
				name := as[Text](args[0]).String()
				if _, short, qualified := strings.Cut(name, "."); qualified {
					name = short
				}
				for _, m := range members {
					if sameIdentifier(name, m.Name) {
						return m.Ordinal
					}
				}
				return int64(0)
			}
		}
	case "enum.inc", "enum.dec", "enum.succ", "enum.pred":
		if l.signature(f, Enum, Enum, Integer) && f.Return == f.Params[0] {
			members := l.Types[f.Return].Members
			return func(r *Runtime, args []any) any {
				return r.enumStep(members, f.Name, as[int64](args[0]), as[int64](args[1]))
			}
		}
	}
	return nil
}

// Aliases display and step from their first entry in declaration order.
func enumIndex(members []Member, n int64) int {
	return slices.IndexFunc(members, func(m Member) bool { return m.Ordinal == n })
}

func (r *Runtime) enumStep(members []Member, op string, ordinal, delta int64) any {
	index := int64(enumIndex(members, ordinal))
	if index < 0 {
		r.Fail(fmt.Sprintf("Invalid enum ordinal %d", ordinal))
		return nil
	}
	if (op == "enum.inc" || op == "enum.dec") && delta != 1 {
		name := "Inc"
		if op == "enum.dec" {
			name = "Dec"
		}
		r.Fail(name + "() with delta not supported for enum types")
		return nil
	}
	// Check the distance first. Even negating MinInt64 would overflow.
	above := delta >= int64(len(members))-index
	below := delta < -index
	reverse := op == "enum.pred" || op == "enum.dec"
	if reverse {
		above = delta <= index-int64(len(members))
		below = delta > index
	}
	if below || above {
		r.Fail(enumLimit(op, below))
		return nil
	}
	if reverse {
		delta = -delta
	}
	return members[index+delta].Ordinal
}

func enumLimit(op string, below bool) string {
	name := "Succ"
	switch op {
	case "enum.inc":
		return "Inc() cannot increment enum beyond its maximum value"
	case "enum.dec":
		return "Dec() cannot decrement enum below its minimum value"
	case "enum.pred":
		name = "Pred"
	}
	if below {
		return name + "() cannot get predecessor of minimum enum value"
	}
	return name + "() cannot get successor of maximum enum value"
}
