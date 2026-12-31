package lower

import (
	"maps"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// A lazy parameter is a zero-argument function, not a cached value. Reads
// invoke it in the caller's environment even after a recursive forward.
func (b *body) lazyArgument(arg ast.Expression, t ir.Type) *ir.Value {
	if id, ok := arg.(*ast.Identifier); ok {
		if s, ok := b.lookup(id); ok && s.lazy && s.typ == t {
			return b.emit.Emit(ir.OpLoad, t, b.addr(s))
		}
	}
	result := b.definition(t).Return
	fn := b.module.AddFunction("$lazy", result)
	f := b.body(fn, b)
	captures := b.environmentParams(f, arg, nil)
	v := f.assignedValue(arg, result)
	if b.managed(result) {
		f.acquire(v)
	}
	if f.leave(nil) {
		f.emit.Return(v)
	}
	f.finish()
	return b.closure(arg, t, fn, captures)
}

// A caller may change an outer variable between two reads of a lazy
// argument. As for lambdas, reserve shared storage before its first write.
func (b *body) lazyCaptures(call *ast.CallExpression) {
	id, ok := call.Function.(*ast.Identifier)
	if !ok {
		return
	}
	for _, decl := range b.names[ident.Normalize(id.Value)] {
		for i, p := range decl.Parameters {
			if !p.IsLazy || i >= len(call.Arguments) {
				continue
			}
			maps.Copy(b.boxed, referencedNames(call.Arguments[i]))
		}
	}
}

// A callback's current target is unknown. Its declared signature determines
// which expressions need live storage, even for grouped and dotted calls.
func (b *body) lazyCallbackCaptures(site ast.Node, args []ast.Expression) bool {
	sig := b.info.CallbackBinding(site).Signature
	if sig == nil {
		return false
	}
	for i, lazy := range sig.LazyParams {
		if lazy && i < len(args) {
			maps.Copy(b.boxed, referencedNames(args[i]))
		}
	}
	return true
}
