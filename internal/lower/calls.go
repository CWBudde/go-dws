package lower

import (
	"math"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) signature(d *ast.FunctionDecl) {
	if d.ClassName != nil || d.IsHelper || d.IsExternal || d.IsForward || d.Body == nil || d.PostConditions != nil || d.PreConditions != nil {
		b.unsupported(d, "routine declaration")
		return
	}
	ret := ir.Void
	if d.ReturnType != nil {
		ret = b.resolved(d.ReturnType)
	}
	fn := b.module.AddFunction(d.Name.Value, ret)
	for _, param := range d.Parameters {
		if param.IsLazy {
			b.unsupported(param.Name, "lazy parameter")
			return
		}
		typ := b.resolved(param.Type)
		if param.ByRef {
			typ = b.address(typ)
		}
		fn.AddParam(param.Name.Value, typ)
	}
	b.routines[d] = fn
	key := ident.Normalize(d.Name.Value)
	b.names[key] = append(b.names[key], d)
}

func (b *body) routine(d *ast.FunctionDecl) {
	fn := b.routines[d]
	if fn == nil {
		b.unsupported(d, "nested routine")
		return
	}
	f := b.body(fn, b)
	for i, param := range d.Parameters {
		v := fn.Params[i]
		if param.ByRef {
			f.vars[ident.Normalize(v.Name)] = storage{local: v, typ: b.resolved(param.Type)}
		} else {
			f.declare(param.Name.Value, v)
		}
	}
	if fn.Return != ir.Void {
		f.result = f.declare("Result", f.zero(fn.Return))
		// The evaluator binds the bare name to Result after parameters.
		// Explicit recursive calls still resolve through the routine table.
		f.vars[ident.Normalize(fn.Name)] = f.vars[ident.Normalize("Result")]
	}
	f.statements(d.Body.Statements)
	f.finish()
}

func (b *body) call(site ast.Expression, id *ast.Identifier, args []ast.Expression) *ir.Value {
	if value, ok := b.info.FoldedPredicate(id); ok {
		return b.emit.Const(ir.Bool, value)
	}
	key := ident.Normalize(id.Value)
	if binding, ok := b.info.GetOverload(site); ok {
		return b.boundCall(site, key, binding, args)
	}
	if decl, ok := b.info.UnitRoutine(id); ok {
		if decl == nil {
			return b.externalCall(site, id, key, args)
		}
		if b.routines[decl] == nil {
			return b.unsupported(site, "unit routine target")
		}
		return b.direct(site, decl, args)
	}
	decls := b.names[key]
	switch {
	case len(decls) > 1 || (len(decls) == 1 && decls[0].IsOverload):
		return b.unsupported(site, "missing static overload")
	case len(decls) == 1:
		return b.direct(site, decls[0], args)
	}
	if typ, ok := b.aliases[key]; ok && len(args) == 1 {
		return b.convert(site, b.expr(args[0]), typ)
	}
	return b.externalCall(site, id, key, args)
}

func (b *body) externalCall(site ast.Expression, id *ast.Identifier, key string, args []ast.Expression) *ir.Value {
	if _, host := b.info.GetResolvedType(id).(*types.FunctionType); host && site != id {
		return b.unsupported(site, "host routine")
	}
	return b.builtin(site, key, args)
}

// The declaration, not the evaluated argument types, selects a target.
// A missing implementation must not fall through to name-based lookup.
func (b *body) boundCall(site ast.Expression, name string, binding ast.OverloadBinding, args []ast.Expression) *ir.Value {
	if binding.Signature == nil || binding.Owner != nil {
		return b.unsupported(site, "overload target")
	}
	if binding.Builtin {
		return b.builtin(site, name, args)
	}
	if b.routines[binding.Declaration] == nil {
		return b.unsupported(site, "overload target")
	}
	return b.direct(site, binding.Declaration, args)
}

func (b *body) direct(site ast.Expression, d *ast.FunctionDecl, args []ast.Expression) *ir.Value {
	fn := b.routines[d]
	if len(args) > len(fn.Params) {
		return b.unsupported(site, "argument count")
	}
	actual := make([]*ir.Value, len(fn.Params))
	for i, param := range d.Parameters {
		var arg ast.Expression
		if i < len(args) {
			arg = args[i]
		} else {
			arg = b.defaultArgument(d, i)
			if !literalDefault(arg) {
				return b.unsupported(site, "non-literal default argument")
			}
		}
		want := fn.Params[i].Type
		if param.ByRef {
			actual[i], _ = b.target(arg)
			if actual[i].Type != want {
				return b.unsupported(arg, "reference conversion")
			}
		} else {
			actual[i] = b.convert(arg, b.expr(arg), want)
		}
	}
	return b.invoke(site, fn, actual)
}

// Never evaluate default identifiers in the caller's lexical scope.
func literalDefault(expr ast.Expression) bool {
	switch e := expr.(type) {
	case *ast.IntegerLiteral, *ast.FloatLiteral, *ast.BooleanLiteral, *ast.StringLiteral, *ast.CharLiteral:
		return true
	case *ast.UnaryExpression:
		return literalDefault(e.Right)
	case *ast.GroupedExpression:
		return literalDefault(e.Expression)
	}
	return false
}

func (b *body) invoke(site ast.Expression, fn *ir.Function, args []*ir.Value) *ir.Value {
	if value := b.emit.CallAt(site.Pos(), fn, args...); value != nil {
		return value
	}
	// A procedure call used as a statement emits no SSA result.
	return &ir.Value{Type: ir.Void}
}

func (b *body) builtin(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	if name == "high" || name == "low" {
		return b.ordinalBound(site, name, args)
	}
	if len(args) == 0 {
		switch name {
		case "integer", "boolean", "float", "variant", "string":
			return b.unsupported(site, "type as value")
		}
	}
	if name == "inc" || name == "dec" {
		return b.increment(site, name, args)
	}
	if !scalarBuiltin(name) {
		return b.unsupported(site, "builtin or unresolved name")
	}
	actual := make([]*ir.Value, len(args))
	for i, arg := range args {
		actual[i] = b.expr(arg)
		if actual[i].Type == ir.Int && floatOperand(name, i) {
			actual[i] = b.convert(arg, actual[i], ir.Float)
		}
		if actual[i].Type == ir.Void {
			return b.unsupported(arg, "void argument")
		}
	}
	return b.callIntrinsic(site, name, actual)
}

func (b *body) ordinalBound(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	if len(args) != 1 {
		return b.unsupported(site, "ordinal bound")
	}
	// Integer bounds are static, even for an expression with side effects.
	// A value named Integer may instead have a completely different type.
	switch types.GetUnderlyingType(b.info.GetResolvedType(args[0])) {
	case types.INTEGER:
		if name == "high" {
			return b.emit.Const(ir.Int, int64(math.MaxInt64))
		}
		return b.emit.Const(ir.Int, int64(math.MinInt64))
	case types.STRING:
		// Evaluate once even for Low, which is always one.
		x := b.expr(args[0])
		if x.Type != ir.String {
			return b.unsupported(site, "string bound")
		}
		if name == "low" {
			return b.emit.Const(ir.Int, int64(1))
		}
		return b.emit.Emit(ir.OpLen, ir.Int, x)
	}
	return b.unsupported(site, "ordinal bound")
}

func (b *body) callIntrinsic(site ast.Expression, name string, actual []*ir.Value) *ir.Value {
	if len(actual) == 1 {
		v := actual[0]
		switch name {
		case "round", "trunc":
			// Widening a whole number here loses precision above 2^53.
			if v.Type == ir.Int {
				return v
			}
		case "length":
			if v.Type == ir.String {
				return b.emit.Emit(ir.OpLen, ir.Int, v)
			}
		case "integer", "boolean", "float", "variant":
			return b.convert(site, v, b.resolved(site))
		}
	}
	ret := ir.Void
	if name != "print" && name != "println" {
		ret = b.resolved(site)
	}
	return b.invoke(site, b.intrinsic(name, ret, actual), actual)
}

func (b *body) increment(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	if len(args) < 1 || len(args) > 2 {
		return b.unsupported(site, "increment arguments")
	}
	addr, t := b.target(args[0])
	if t != ir.Int {
		return b.unsupported(site, "non-integer increment")
	}
	var step *ir.Value
	if len(args) == 2 {
		step = b.expr(args[1])
	} else {
		step = b.emit.Const(ir.Int, int64(1))
	}
	op := ir.OpAdd
	if name == "dec" {
		op = ir.OpSub
	}
	if step.Type != ir.Int {
		return b.unsupported(site, "non-integer increment")
	}
	old := b.emit.Emit(ir.OpLoad, t, addr)
	updated := b.emit.Emit(op, t, old, step)
	b.emit.Effect(ir.OpStore, addr, updated)
	return updated
}

// Only value arguments are permitted here. Intrinsics with by-reference,
// lazy, or compile-time operands need their own lowering rules.
func scalarBuiltin(name string) bool {
	if floatOperand(name, 0) {
		return true
	}
	switch name {
	case "print", "println", "integer", "boolean", "float", "variant", "string",
		"ord", "chr", "inttostr", "inttohex", "inttobin", "booltostr",
		"strtoint", "strtointdef", "strtofloat", "strtofloatdef", "strtobool", "strtobooldef",
		"length", "copy", "pos", "trim", "trimleft", "trimright", "uppercase", "lowercase",
		"substr", "substring", "leftstr", "rightstr", "midstr", "strbeginswith", "strendswith",
		"strcontains", "posex", "revpos", "strfind", "strbefore", "strbeforelast", "strafter", "strafterlast", "strbetween",
		"isdelimiter", "lastdelimiter", "finddelimiter", "padleft", "padright", "strdeleteleft", "strdeleteright",
		"reversestring", "quotedstr", "stringofstring", "dupestring", "stripaccents", "charat", "sametext", "comparetext",
		"comparestr", "ansicomparetext", "ansicomparestr", "comparelocalestr", "strmatches", "strisascii",
		"abs", "sqr", "round", "trunc", "min", "max", "odd", "pi", "maxint", "minint", "clampint", "unsigned32", "factorial",
		"gcd", "lcm", "isprime", "leastfactor", "popcount", "testbit", "comparenum", "infinity", "nan", "isnan":
		return true
	}
	return false
}

// Intrinsics have a concrete signature per argument tuple, including PrintLn.
func (p *program) intrinsic(name string, ret ir.Type, args []*ir.Value) *ir.Function {
	for _, fn := range p.module.Functions {
		if fn.Builtin && fn.Name == name && fn.Return == ret && slices.EqualFunc(fn.Params, args, func(a, b *ir.Value) bool { return a.Type == b.Type }) {
			return fn
		}
	}
	fn := p.module.AddFunction(name, ret)
	fn.Builtin = true
	for _, arg := range args {
		fn.AddParam("", arg.Type)
	}
	return fn
}

// Math intrinsics with concrete floating-point formals widen integer
// operands here. Polymorphic intrinsics retain their operand types.
func floatOperand(name string, index int) bool {
	switch name {
	case "intpower", "floattostr":
		return index == 0
	case "sqrt", "exp", "ln", "sin", "cos", "tan", "arctan", "int", "frac", "floor",
		"ceil", "power", "sign", "clamp", "log2", "log10", "logn", "isfinite", "isinfinite", "cotan",
		"arcsin", "arccos", "arctan2", "degtorad", "radtodeg", "hypot", "sinh", "cosh", "tanh",
		"arcsinh", "arccosh", "arctanh":
		return true
	}
	return false
}
