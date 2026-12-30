package bytecode

import (
	"github.com/cwbudde/go-dws/internal/backend/compiled/rt"
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/internal/types"
)

// bindRegistry resolves each overload once. The compiled service table checks
// the concrete operand AND result types, including polymorphic declarations
// whose public registry signature contains Variant. File and global services
// are host-only and use the registry's fixed signatures.
func bindRegistry(l *rt.Layout, f *rt.Function) builtins.BuiltinFunc {
	if !f.Builtin || f.Abstract {
		return nil
	}
	if op := textIntrinsic(f.Name); op != nil && l.Bind(f) != nil {
		return op
	}
	name := f.Name
	if name == "string.copy" {
		name = "copy"
	}
	entry, ok := builtins.DefaultRegistry.Get(name)
	if !ok || entry.Signature == nil || entry.Signature.HasVarParams() {
		return nil
	}
	if hostService(name) {
		if !validHostSignature(entry.Signature, f) {
			return nil
		}
		switch name {
		case "writeglobalvar":
			return storeArguments(entry.Function, 1)
		case "compareexchangeglobalvar":
			return storeArguments(entry.Function, 2)
		}
		return entry.Function
	}
	if !scalarSignature(l, f) {
		return nil
	}
	if f.Name == "string.copy" {
		return methodCopy
	}
	return entry.Function
}

// Convert only the value and optional comparand. A read's default value
// stays in the VM, retaining its original Variant identity.
func storeArguments(call builtins.BuiltinFunc, count int) builtins.BuiltinFunc {
	return func(c builtins.Context, args []runtime.Value) runtime.Value {
		for i := 1; i <= count; i++ {
			v, err := rt.GlobalArgument(raw(args[i]))
			if err != nil {
				return c.NewError("%s", err)
			}
			if v == nil {
				args[i] = &runtime.UnassignedValue{}
			} else {
				args[i] = wrap(v)
			}
		}
		return call(c, args)
	}
}

func scalarSignature(l *rt.Layout, f *rt.Function) bool {
	name := f.Name
	if l.Bind(f) == nil {
		return false
	}
	for _, param := range f.Params {
		if l.TypeKind(param) > rt.String && name != "print" && name != "println" {
			return false
		}
	}
	return f.Return <= rt.ID(rt.String)
}

func methodCopy(c builtins.Context, args []runtime.Value) runtime.Value {
	// Method syntax clamps its start to one. The global accepts zero and
	// returns the empty string, as specified by the evaluator.
	if i, ok := args[1].(*runtime.IntegerValue); ok && i.Value < 1 {
		args[1] = &runtime.IntegerValue{Value: 1}
	}
	return builtins.Copy(c, args)
}

func hostService(name string) bool {
	switch name {
	case "getstacktrace", "savetexttofile", "loadtextfromfile", "writeglobalvar", "readglobalvar", "readglobalvardef",
		"deleteglobalvar", "cleanupglobalvars", "incrementglobalvar", "compareexchangeglobalvar", "globalvarsnamescommatext":
		return true
	}
	return false
}

func validHostSignature(sig *builtins.FunctionSignature, f *rt.Function) bool {
	if !sig.AcceptsArgCount(len(f.Params)) || len(f.Params) > len(sig.ParamTypes) {
		return false
	}
	primitives := [...]types.Type{rt.Void: nil, rt.Boolean: types.BOOLEAN, rt.Integer: types.INTEGER, rt.Float: types.FLOAT, rt.String: types.STRING, rt.Variant: types.VARIANT}
	if f.Return >= uint32(len(primitives)) || primitives[f.Return] != sig.ReturnType {
		return false
	}
	for i, t := range f.Params {
		if t >= uint32(len(primitives)) {
			return false
		}
		want := sig.ParamTypes[i]
		if want != primitives[t] && want != types.VARIANT && (want != types.FLOAT || t != uint32(rt.Integer)) {
			return false
		}
	}
	return true
}

// Compiled intrinsics use explicit storage operands and exact overloads.
// The layout binder checks every operand type, even in an unused routine.
func bindIntrinsic(l *rt.Layout, f *rt.Function) rt.Builtin {
	call := l.Bind(f)
	if call != nil && f.Name == "exception.stacktrace" {
		return func(_ *rt.Runtime, args []any) any {
			e, ok := args[0].(*rt.Exception)
			if !ok {
				return rt.Text("")
			}
			return e.ScriptStackTrace()
		}
	}
	if call == nil || f.Name != "strsplit" {
		return call
	}
	// Splitting on an empty separator follows go-dws character boundaries.
	chars := l.Bind(&rt.Function{Builtin: true, Name: "string.characters", Return: f.Return, Params: f.Params[:1]})
	if chars == nil {
		return nil
	}
	return func(r *rt.Runtime, args []any) any {
		if args[1] == rt.Text("") {
			return chars(r, args[:1])
		}
		return call(r, args)
	}
}
