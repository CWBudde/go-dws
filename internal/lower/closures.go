package lower

import (
	"maps"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type environment struct {
	captures map[*ast.FunctionDecl][]*ir.Value
	boxed    map[string]bool
}

func (p *program) callableType(params []ir.Type, ret ir.Type) ir.Type {
	for i, d := range p.module.Types {
		if d.Kind == ir.FunctionType && d.Return == ret && slices.Equal(params, d.Params) {
			return ir.FirstUser + ir.Type(i)
		}
	}
	return p.module.AddType(ir.TypeDef{Kind: ir.FunctionType, Params: params, Return: ret})
}
func (p *program) functionType(node ast.Node, t *types.FunctionPointerType) ir.Type {
	ret := ir.Void
	if t.ReturnType != nil {
		ret = p.valueType(node, t.ReturnType)
	}
	params := make([]ir.Type, len(t.Parameters))
	for i, param := range t.Parameters {
		lazy := i < len(t.LazyParams) && t.LazyParams[i]
		byRef := i < len(t.VarParams) && t.VarParams[i]
		constant := i < len(t.ConstParams) && t.ConstParams[i]
		params[i] = p.parameterType(p.valueType(node, param), lazy, byRef, constant)
	}
	return p.callableType(params, ret)
}

func (b *body) callback(site ast.Expression, callback *ir.Value, args []ast.Expression) *ir.Value {
	d := b.definition(callback.Type)
	binding := b.info.CallbackBinding(site)
	if d.Kind != ir.FunctionType || len(args)+len(binding.Defaults) != len(d.Params) {
		return b.unsupported(site, "callback signature")
	}
	if len(d.Params) > 0 {
		b.keepAlive(callback)
	}
	actual := make([]*ir.Value, len(d.Params))
	sig := binding.Signature
	for i, arg := range args {
		want := d.Params[i]
		switch {
		case sig != nil && i < len(sig.LazyParams) && sig.LazyParams[i]:
			actual[i] = b.lazyArgument(arg, want)
		case sig != nil && i < len(sig.ConstParams) && sig.ConstParams[i] && b.definition(want).Kind == ir.AddressType:
			actual[i] = b.receiverValue(arg, b.definition(want).Elem)
		case b.definition(want).Kind == ir.AddressType:
			actual[i] = b.referenceArgument(arg)
			if actual[i].Type != want {
				return b.unsupported(arg, "callback reference argument")
			}
		default:
			actual[i] = b.assignedValue(arg, want)
			if i+1 < len(actual) {
				actual[i] = b.savedArgument(actual[i])
			}
		}
	}
	for i, missing := range binding.Defaults {
		index := len(args) + i
		actual[index] = b.assignedValue(missing.Value, d.Params[index])
	}
	return b.invokeCallback(site, callback, actual...)
}
func (b *body) invokeCallback(site ast.Node, callback *ir.Value, actual ...*ir.Value) *ir.Value {
	d := b.definition(callback.Type)
	if d.Kind != ir.FunctionType || len(actual) != len(d.Params) {
		return b.unsupported(site, "callback arity")
	}
	for i, x := range actual {
		if x.Type != d.Params[i] {
			return b.unsupported(site, "callback parameter type")
		}
	}
	if v := b.emit.InvokeAt(ast.CallbackPosition(site), d.Return, callback, actual...); v != nil {
		return b.returned(v)
	}
	return &ir.Value{Type: ir.Void}
}

func (b *body) functionValue(site, target ast.Expression, t ir.Type) *ir.Value {
	switch n := target.(type) {
	case *ast.GroupedExpression:
		return b.functionValue(n.Expression, n.Expression, t)
	case *ast.AddressOfExpression:
		return b.functionValue(site, n.Operator, t)
	case *ast.LambdaExpression:
		return b.lambda(n, t)
	case *ast.NilLiteral:
		return b.zero(t)
	case *ast.Identifier:
		return b.namedFunction(site, n, t)
	case *ast.MemberAccessExpression:
		if b.info.BuiltinNamespace(n.Object) != "" {
			return b.builtinReference(site, ident.Normalize(n.Member.Value), t)
		}
		if b.info.UnitReceiver(n.Object) != "" {
			if binding, ok := b.info.GetOverload(site); ok && binding.Reference && binding.Declaration != nil {
				return b.resolveFunction(site, n.Member, ident.Normalize(n.Member.Value), t, []*ast.FunctionDecl{binding.Declaration})
			}
		}
		if key := ident.Normalize(n.Member.Value); key == "classname" || key == "classtype" {
			return b.classReferenceMethod(n.Member, b.expr(n.Object), key, t)
		}
		if owner := b.aggregateType(n.Object); owner != ir.Invalid {
			if m := b.findMethod(site, owner, ident.Normalize(n.Member.Value)); m != nil && b.sameCallable(m.fn, t, 1) {
				return b.methodReference(site, b.receiverValue(n.Object, owner), m, t)
			}
		}
		return b.expr(n)
	case *ast.IfExpression, *ast.IndexExpression, *ast.MethodCallExpression:
		return b.expr(n)
	}
	return b.unsupported(site, "callable reference")
}

func (b *body) namedFunction(site ast.Expression, n *ast.Identifier, t ir.Type) *ir.Value {
	if b.info.IsStoredMember(n) {
		return b.identifier(n)
	}
	if s, ok := b.lookup(n); ok && s.typ == t {
		return b.emit.Emit(ir.OpLoad, t, b.addr(s))
	}
	key := ident.Normalize(n.Value)
	decls := b.names[key]
	if decl, ok := b.info.UnitRoutine(n); ok {
		decls = nil // A builtin selected before a later declaration.
		if decl != nil {
			decls = []*ast.FunctionDecl{decl}
		}
	}
	if binding, ok := b.info.GetOverload(site); ok && binding.Declaration != nil {
		decls = []*ast.FunctionDecl{binding.Declaration}
	}
	return b.resolveFunction(site, n, key, t, decls)
}

func (b *body) resolveFunction(site ast.Expression, n *ast.Identifier, key string, t ir.Type, decls []*ast.FunctionDecl) *ir.Value {
	for _, d := range decls {
		fn := b.routines[d]
		captures := b.captures[d]
		if fn != nil && b.sameCallable(fn, t, len(captures)) {
			if d.IsAsync && fn.Return != ir.Void {
				return b.unsupported(site, "async function reference without await")
			}
			return b.closure(site, t, fn, captures)
		}
	}
	if b.receiver != nil {
		if m := b.findMethod(site, b.receiverID(b.receiver), key); m != nil && b.sameCallable(m.fn, t, 1) {
			return b.methodReference(site, b.receiver, m, t)
		}
	}
	if len(decls) == 0 && scalarBuiltin(key) {
		return b.builtinReference(site, key, t)
	}
	if b.receiver != nil && b.hasField(b.receiver, key) {
		return b.objectMember(n, n, b.receiver, key, nil)
	}
	return b.unsupported(site, "callable reference")
}

func (b *body) builtinReference(site ast.Expression, key string, t ir.Type) *ir.Value {
	d := b.definition(t)
	params := make([]*ir.Value, len(d.Params))
	for i, typ := range d.Params {
		params[i] = &ir.Value{Type: typ}
	}
	return b.closure(site, t, b.intrinsic(key, d.Return, params), nil)
}

// Neither intrinsics nor imported JavaScript functions have an executable
// IR body. A closure needs one. Cache it by declaration so repeated addresses
// compare equal without merging distinct imports with the same signature.
func (b *body) builtinAdapter(site ast.Expression, intrinsic *ir.Function) *ir.Function {
	if fn := b.adapters[intrinsic]; fn != nil {
		return fn
	}
	fn := b.module.AddFunction("$builtin."+intrinsic.Name, intrinsic.Return)
	for _, param := range intrinsic.Params {
		fn.AddParam(param.Name, param.Type)
	}
	b.adapters[intrinsic] = fn
	f := b.body(fn, b)
	f.emit.Return(f.emit.CallAt(site.Pos(), intrinsic, fn.Params...))
	f.finish()
	return fn
}

func (b *body) classReferenceMethod(site *ast.Identifier, x *ir.Value, key string, t ir.Type) *ir.Value {
	d := b.definition(t)
	if len(d.Params) != 0 {
		return b.unsupported(site, "class reference method")
	}
	fn := b.module.AddFunction("$class."+key, d.Return)
	receiver := fn.AddParam("Self", x.Type)
	f := b.body(fn, b)
	var v *ir.Value
	if key == "classname" {
		v = f.intrinsicCall(site, "object.classname", ir.String, receiver)
	} else {
		v = f.classBuiltinCall(site, receiver, key, nil)
	}
	f.emit.Return(f.convert(site, v, d.Return))
	f.finish()
	return b.closure(site, t, fn, []*ir.Value{x})
}

func (p *program) sameCallable(fn *ir.Function, t ir.Type, skip int) bool {
	d := p.definition(t)
	return d.Kind == ir.FunctionType && fn.Return == d.Return && skip <= len(fn.Params) && slices.EqualFunc(fn.Params[skip:], d.Params, func(v *ir.Value, t ir.Type) bool { return v.Type == t })
}

func (b *body) closure(site ast.Expression, t ir.Type, fn *ir.Function, captures []*ir.Value) *ir.Value {
	for _, x := range captures {
		if b.definition(x.Type).Kind == ir.AddressType {
			return b.unsupported(site, "escaping reference parameter")
		}
	}
	if fn.Builtin {
		fn = b.builtinAdapter(site, fn)
	}
	return b.emit.ClosureAt(site.Pos(), t, fn, captures...)
}

// A method reference must dispatch against its captured receiver at
// invocation time. Reuse one typed adapter for every reference to a slot.
func (b *body) methodReference(site ast.Expression, x *ir.Value, m *method, t ir.Type) *ir.Value {
	receiver := b.methodReceiver(site, x, m)
	target := m.fn
	if m.virtual {
		if m.adapter == nil {
			adapter := b.module.AddFunction("$dispatch."+m.fn.Name, m.fn.Return)
			for _, p := range m.fn.Params {
				adapter.AddParam(p.Name, p.Type)
			}
			f := b.body(adapter, b)
			op := ir.OpVirtualCall
			if b.definition(m.owner).Kind == ir.InterfaceType {
				op = ir.OpInterfaceCall
			}
			v := f.emit.DispatchAt(site.Pos(), op, m.fn, 0, adapter.Params...)
			f.emit.Return(v)
			f.finish()
			m.adapter = adapter
		}
		target = m.adapter
	}
	return b.closure(site, t, target, []*ir.Value{receiver})
}

// Captures that can escape need heap storage from the first write. A
// single-field class supplies that storage and keeps a stable identity.
func (b *body) prepareBoxes(node ast.Node) {
	b.boxed = make(map[string]bool)
	nested := make(map[string][]*ast.FunctionDecl)
	referenced := make(map[string]bool)
	ast.Inspect(node, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpression:
			if !b.lazyCallbackCaptures(x, x.Arguments) {
				b.lazyCaptures(x)
			}
		case *ast.MethodCallExpression:
			b.lazyCallbackCaptures(x, x.Arguments)
		case *ast.FunctionDecl:
			if !b.globalScope && x.Name != nil && x.Body != nil {
				key := ident.Normalize(x.Name.Value)
				nested[key] = append(nested[key], x)
			}
		case *ast.LambdaExpression:
			maps.Copy(referenced, referencedNames(x.Body))
			for _, name := range x.CapturedVars {
				b.boxed[ident.Normalize(name)] = true
			}
		}
		return true
	})
	if len(nested) > 0 {
		if b.browser != nil {
			// A bare nested routine may itself escape as a callback.
			// Allocate its captured locals before binding the parameters.
			for key := range nested {
				referenced[key] = true
			}
		}
		maps.Copy(referenced, b.boxed)
		b.boxIndirect(nested, referenced)
	}
}

// A lambda or lazy argument may mention only a nested routine. Its
// indirect captures must also survive the original activation. Visit each
// nested routine once, even if it recurses.
func (b *body) boxIndirect(nested map[string][]*ast.FunctionDecl, referenced map[string]bool) {
	pending := slices.Collect(maps.Keys(referenced))
	for len(pending) > 0 {
		key := pending[0]
		pending = pending[1:]
		for _, d := range nested[key] {
			for name := range referencedNames(d.Body) {
				if name != "result" {
					b.boxed[name] = true
					pending = append(pending, name)
				}
			}
		}
		delete(nested, key)
	}
}

func referencedNames(block ast.Node) map[string]bool {
	used := make(map[string]bool)
	ast.Inspect(block, func(n ast.Node) bool {
		if id, ok := n.(*ast.Identifier); ok {
			used[ident.Normalize(id.Value)] = true
		}
		return true
	})
	return used
}

func (b *body) declareBox(name string, v *ir.Value, done func()) *ir.Value {
	typ := b.module.AddType(ir.TypeDef{Kind: ir.ClassType, Name: "$capture." + name, Fields: []ir.Field{{Name: "value", Type: v.Type}}})
	box := b.emit.Emit(ir.OpNew, typ)

	field := b.emit.Field(box, 0, b.address(v.Type))
	b.vars[ident.Normalize(name)] = storage{local: field, box: box, typ: v.Type}
	b.write(field, v)
	b.bindStorage("$box."+name, box, done)
	return field
}

func (b *body) lambda(e *ast.LambdaExpression, t ir.Type) *ir.Value {
	d := b.definition(t)
	if d.Kind != ir.FunctionType || len(e.Parameters) > len(d.Params) {
		return b.unsupported(e, "lambda type")
	}
	fn := b.module.AddFunction("$lambda", d.Return)
	f := b.body(fn, b)
	f.prepareBoxes(e.Body)
	captures := b.environmentParams(f, e.Body, e)
	for i, typ := range d.Params {
		name := "$unused"
		if i < len(e.Parameters) {
			name = e.Parameters[i].Name.Value
		}
		v := fn.AddParam(name, typ)
		if i >= len(e.Parameters) {
			continue
		}
		f.bindParameter(e.Parameters[i], v)
	}
	if fn.Return != ir.Void {
		f.result = f.declare("Result", f.zero(fn.Return))
	}
	f.statements(e.Body.Statements)
	f.finish()
	return b.closure(e, t, fn, captures)
}

// A nested routine can also borrow caller addresses while it stays on the
// stack. closure rejects such a pointer when converting to a function value.
func (b *body) environmentParams(f *body, block ast.Node, lambda *ast.LambdaExpression) []*ir.Value {
	var captures []*ir.Value
	params := make(map[*ir.Value]*ir.Value)
	bind := func(name string, x *ir.Value) *ir.Value {
		if param := params[x]; param != nil {
			return param
		}
		captures = append(captures, x)
		params[x] = f.fn.AddParam(name, x.Type)
		return params[x]
	}
	if b.receiver != nil {
		f.receiver = bind("$self", b.receiver)
	}
	referenced := referencedNames(block)
	used := referenced
	// Browser lambdas have a scope-aware capture list. An empty list
	// explicitly excludes shadowing loop variables and parameters.
	if lambda != nil && (b.browser != nil || len(lambda.CapturedVars) > 0) {
		used = make(map[string]bool)
		for _, key := range lambda.CapturedVars {
			used[ident.Normalize(key)] = true
		}
	}
	if _, isBlock := block.(*ast.BlockStatement); isBlock && f.fn.Return != ir.Void {
		delete(used, ident.Normalize("Result"))
	}
	for _, key := range slices.Sorted(maps.Keys(b.vars)) {
		s := b.vars[key]
		if s.global != nil {
			continue
		}
		if !used[key] {
			delete(f.vars, key)
			continue
		}
		if s.box != nil {
			s.box = bind(key, s.box)
			s.local = f.emit.Field(s.box, 0, b.address(s.typ))
		} else {
			s.local = bind(key, s.local)
		}
		f.vars[key] = s
	}
	if len(b.captures) > 0 {
		b.forwardCaptures(f, referenced, bind)
	}
	return captures
}

// A call to a sibling routine also needs its lexical environment.
// Forward the original storage by identity, even when a parameter of
// the caller shadows the captured name. Never mutate the parent's slice.
func (b *body) forwardCaptures(f *body, referenced map[string]bool, bind func(string, *ir.Value) *ir.Value) {
	for _, key := range slices.Sorted(maps.Keys(referenced)) {
		for _, d := range b.names[key] {
			outer := b.captures[d]
			if len(outer) == 0 {
				continue
			}
			local := make([]*ir.Value, len(outer))
			for i, x := range outer {
				local[i] = bind(x.Name, x)
			}
			f.captures[d] = local
		}
	}
}

func (b *body) nested(d *ast.FunctionDecl) *body {
	key := ident.Normalize(d.Name.Value)
	if ds := b.names[key]; len(ds) > 0 && b.captures[ds[0]] == nil {
		delete(b.names, key)
	}
	b.signature(d)
	fn := b.routines[d]
	if fn == nil {
		return nil
	}
	explicit := fn.Params
	fn.Params = nil
	f := b.body(fn, b)
	captures := b.environmentParams(f, d.Body, nil)
	b.captures[d] = append([]*ir.Value{}, captures...)
	f.captures[d] = slices.Clone(fn.Params)
	fn.Params = append(fn.Params, explicit...)
	return f
}
