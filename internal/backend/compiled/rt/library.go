package rt

import (
	"fmt"
	"io"
	"strings"

	"github.com/cwbudde/go-dws/pkg/ident"
)

// as extracts a value from a previously bound signature. A nil handle
// yields the typed zero value (including nil class and array references).
// Dynamic Variant conversions require their own checked conversion paths.
func as[T any](v any) T {
	if x, ok := v.(T); ok {
		return x
	}
	var zero T
	return zero
}

// These overloads are immutable after initialization. The binder checks
// the complete declaration once, before compiling a call to a service.
type serviceTable map[string][]serviceSignature

type serviceSignature struct {
	call   Builtin
	params []Kind
	result Kind
}

func (s serviceTable) add(names string, fn Builtin, result Kind, params ...Kind) {
	for name := range strings.FieldsSeq(names) {
		s[name] = append(s[name], serviceSignature{call: fn, result: result, params: params})
	}
}

// optional accepts both declarations of a routine with one trailing default.
func (s serviceTable) optional(names string, fn Builtin, result Kind, params ...Kind) {
	s.add(names, fn, result, params[:len(params)-1]...)
	s.add(names, fn, result, params...)
}

func (s serviceTable) bind(l *Layout, f *Function) Builtin {
	if f == nil {
		return nil
	}
	for _, sig := range s[f.Name] {
		if l.signature(f, sig.result, sig.params...) {
			return sig.call
		}
	}
	return nil
}

// Builtin implements a previously checked, fixed native library signature.
// Values use the types of their declarations. Void functions return nil.
type Builtin func(*Runtime, []any) any

// TypeKind returns the declared kind, including Void.
func (l *Layout) TypeKind(t ID) Kind {
	if uint64(t) >= uint64(len(l.Types)) {
		return Invalid
	}
	return l.Types[t].Kind
}

func (l *Layout) signature(f *Function, result Kind, params ...Kind) bool {
	if len(f.Params) != len(params) || l.TypeKind(f.Return) != result {
		return false
	}
	for i, t := range f.Params {
		if l.TypeKind(t) != params[i] {
			return false
		}
	}
	return true
}

func sameIdentifier(a, b string) bool { return ident.Equal(a, b) }

// Bind validates a builtin declaration and returns its implementation.
// Unknown calls are reported to the compiler, including unreachable calls.
func (l *Layout) Bind(f *Function) Builtin {
	if f == nil || !f.Builtin || f.Abstract {
		return nil
	}
	for _, bind := range []func(*Function) Builtin{l.bindOutput, l.bindScalar, l.bindVariant, l.bindObject, l.bindException, l.bindSet, l.bindMap, l.bindEnum, l.bindList, l.bindText, l.bindDate, l.bindMath} {
		if call := bind(f); call != nil {
			return call
		}
	}
	return nil
}

func (l *Layout) bindOutput(f *Function) Builtin {
	if (f.Name != "print" && f.Name != "println") || l.TypeKind(f.Return) != Void {
		return nil
	}
	for _, p := range f.Params {
		switch l.TypeKind(p) {
		case Integer, Float, Boolean, String, Variant, Enum, Class, Interface:
		default:
			return nil
		}
	}
	return func(r *Runtime, args []any) any {
		for i, a := range args {
			if _, err := io.WriteString(r.Output, r.PrintArgument(f.Params[i], a)); err != nil {
				r.Fail(err.Error())
				return nil
			}
		}
		if f.Name == "println" {
			if _, err := fmt.Fprintln(r.Output); err != nil {
				r.Fail(err.Error())
			}
		}
		return nil
	}
}

// LibraryCall imports the arguments of a statically resolved builtin call.
// Building the host table once keeps overload selection out of the hot path.
func (s *Stack) LibraryCall(dst, id ID, words []uint64) uint64 {
	if !s.routine(id) || s.bindings[id] == nil || len(s.Functions[id].Params) != len(words) {
		s.Fail("Invalid native library call")
		return 0
	}
	f := &s.Functions[id]
	args := s.Arguments(f.Params, words)
	if s.Failed() {
		return 0
	}
	return s.Encode(f.Return, dst, s.bindings[id](s.Runtime, args))
}

// Arguments decodes a parameter buffer owned by generated code.
func (s *Stack) Arguments(params []ID, words []uint64) []any {
	if len(words) != len(params) {
		s.Fail("Mismatched argument count")
		return nil
	}
	args := make([]any, len(words))
	for i, w := range words {
		args[i] = s.Decode(params[i], w)
	}
	return args
}
