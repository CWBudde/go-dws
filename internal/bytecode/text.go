package bytecode

import (
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/dwsstring"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

// These are the value forms of operations whose AST builtins require an
// lvalue. Lowering emits the final store through the original address.
func textIntrinsic(name string) builtins.BuiltinFunc {
	switch name {
	case "string.index", "string.set":
		return stringIndex
	case "string.delete":
		return func(c builtins.Context, a []runtime.Value) runtime.Value {
			start, _ := c.ToInt64(a[1])
			count, _ := c.ToInt64(a[2])
			return literal(dwsstring.Delete(a[0].String(), start, count))
		}
	case "string.insert":
		return func(c builtins.Context, a []runtime.Value) runtime.Value {
			pos, _ := c.ToInt64(a[2])
			return literal(dwsstring.Insert(a[0].String(), a[1].String(), pos))
		}
	case "string.setlength":
		return func(c builtins.Context, a []runtime.Value) runtime.Value {
			n, _ := c.ToInt64(a[1])
			if n < 0 {
				n = 0
			}
			if n > 1<<24 {
				return c.NewError("Invalid string length")
			}
			return literal(dwsstring.SetLength(a[0].String(), int(n)))
		}
	}
	return nil
}
func stringIndex(ctx builtins.Context, values []runtime.Value) runtime.Value {
	s := values[0].String()
	i, ok := ctx.ToInt64(values[1])
	if !ok || i < 1 {
		return ctx.NewError("Lower bound exceeded! Index %d", i)
	}
	if i > int64(utf8.RuneCountInString(s)) {
		return ctx.NewError("Upper bound exceeded! Index %d", i)
	}
	if len(values) == 2 {
		return literal(dwsstring.Copy(s, i, 1))
	}
	char := values[2].String()
	if char == "" {
		return ctx.NewError("cannot assign empty string to string index")
	}
	r, _ := utf8.DecodeRuneInString(char)
	replaced, _ := dwsstring.Replace(s, i, r)
	return literal(replaced)
}
