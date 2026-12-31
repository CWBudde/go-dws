package lower

import (
	"maps"
	"math"
	"slices"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) signature(d *ast.FunctionDecl) {
	if d.IsForward {
		return
	}
	if d.ClassName != nil || d.IsHelper || d.IsExternal && b.browser == nil || !d.IsExternal && d.Body == nil {
		b.unsupported(d, "routine declaration")
		return
	}
	ret := ir.Void
	if d.ReturnType != nil {
		ret = b.resolved(d.ReturnType)
	}
	fn := b.module.AddFunction(d.Name.Value, ret)
	if d.IsAsync {
		if b.browser == nil || d.IsExternal {
			b.unsupported(d, "async routine")
			return
		}
		b.browser.Async[fn] = true
	}
	if d.IsExternal {
		b.pageRoutine(fn, d, ir.Invalid)
	}
	b.parameters(fn, d)
	b.routines[d] = fn
	key := ident.Normalize(d.Name.Value)
	b.names[key] = append(b.names[key], d)
}

func (b *body) parameters(fn *ir.Function, d *ast.FunctionDecl) {
	for _, param := range d.Parameters {
		typ := b.resolved(param.Type)
		if param.IsLazy {
			typ = b.callableType(nil, typ)
		}
		if param.ByRef || param.IsConst && b.definition(typ).Kind == ir.RecordType {
			typ = b.address(typ)
		}
		fn.AddParam(param.Name.Value, typ)
	}
}

func (b *body) routine(d *ast.FunctionDecl) {
	if d.IsForward || b.helperRoutine(d) || b.browser != nil && d.IsExternal {
		return
	}
	fn := b.routines[d]
	var f *body
	if fn == nil {
		if b.globalScope {
			b.unsupported(d, "routine declaration")
			return
		}
		f = b.nested(d)
		if f == nil {
			return
		}
		fn = f.fn
	} else {
		f = b.body(fn, b)
	}
	if d.Body != nil {
		f.prepareBoxes(d.Body)
	}
	b.compileDefaults(d, fn)
	f.bindParameters(d)
	if fn.Return != ir.Void {
		f.result = f.declare("Result", f.zero(fn.Return))
		// The evaluator binds the bare name to Result after parameters.
		// Explicit recursive calls still resolve through the routine table.
		f.vars[ident.Normalize(fn.Name)] = f.vars[ident.Normalize("Result")]
	}
	f.beginContracts(d)
	if !d.IsEmpty {
		f.statements(d.Body.Statements)
	}
	f.finish()
}

func (b *body) bindParameters(d *ast.FunctionDecl) {
	fn := b.fn
	params := d.Parameters
	offset := len(fn.Params) - len(params)
	if m := b.owners[d]; m != nil {
		b.method = m
		b.receiver = fn.Params[0]
		b.bindShared(m.owner)
		// The callee keeps Self alive if it clears the caller's last reference.
		if b.definition(b.receiver.Type).Kind == ir.ClassType && !m.decl.IsConstructor && !m.decl.IsDestructor {
			b.declare("$receiver", b.receiver)
		}
		if len(params) == 0 {
			params = m.decl.Parameters
		}
		offset = 1
	}
	for i, param := range params {
		v := fn.Params[i+offset]
		if def := b.definition(v.Type); def.Kind == ir.AddressType {
			b.vars[ident.Normalize(param.Name.Value)] = storage{local: v, typ: def.Elem}
		} else {
			b.declare(param.Name.Value, v)
			if param.IsLazy {
				key := ident.Normalize(param.Name.Value)
				s := b.vars[key]
				s.lazy = true
				b.vars[key] = s
			}
		}
	}
}

func (b *body) call(site ast.Expression, id *ast.Identifier, args []ast.Expression) *ir.Value {
	// SizeOf has no runtime operands, even if its argument contains calls.
	if value, ok := b.info.FoldedInteger(id); ok {
		return b.emit.Const(ir.Int, value)
	}
	if value, ok := b.info.FoldedPredicate(id); ok {
		return b.emit.Const(ir.Bool, value)
	}
	if v, ok := b.implicitHelper(site, id, args); ok {
		return v
	}
	key := ident.Normalize(id.Value)
	if b.receiver != nil && b.info.IsStoredMember(site) {
		return b.objectMember(site, id, b.receiver, key, args)
	}
	if s, ok := b.lookup(id); ok && !ident.Equal(id.Value, b.fn.Name) {
		if b.definition(s.typ).Kind == ir.FunctionType {
			return b.callback(site, b.emit.Emit(ir.OpLoad, s.typ, b.addr(s)), args)
		}
		if b.browser != nil && s.typ == ir.Variant {
			return b.pageInvoke(site, b.emit.Emit(ir.OpLoad, s.typ, b.addr(s)), nil, args)
		}
	}
	if ds := b.names[key]; len(ds) == 1 && b.captures[ds[0]] != nil {
		return b.direct(site, ds[0], args)
	}
	if b.receiver != nil {
		if decl, bound := b.info.UnitRoutine(id); bound && decl == nil {
			return b.externalCall(site, id, key, args)
		}
		if v, ok := b.implicitMember(site, id, key, args); ok {
			return v
		}
	}
	if binding, ok := b.info.GetOverload(site); ok {
		return b.boundCall(site, key, binding, args)
	}
	return b.namedCall(site, id, key, args)
}

func (b *body) namedCall(site ast.Expression, id *ast.Identifier, key string, args []ast.Expression) *ir.Value {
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
		return b.assignedValue(args[0], typ)
	}
	if v, ok := b.classCast(site, key, args); ok {
		return v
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
	if d.IsAsync && fn.Return != ir.Void && site != b.promiseSite {
		return b.unsupported(site, "async function result without await")
	}
	captures := b.captures[d]
	actual := b.arguments(site, d, fn.Params[len(captures):], args)
	actual = append(slices.Clone(captures), actual...)
	if b.err != nil {
		return &ir.Value{}
	}
	if d.IsAsync && fn.Return != ir.Void {
		// The eventual result may be managed, but the promise itself
		// belongs to JavaScript and must not enter DWScript cleanup.
		return b.emit.CallAt(site.Pos(), fn, actual...)
	}
	return b.invoke(site, fn, actual)
}

func (b *body) arguments(site ast.Expression, d *ast.FunctionDecl, params []*ir.Value, args []ast.Expression) []*ir.Value {
	if len(args) > len(params) {
		b.unsupported(site, "argument count")
		return nil
	}
	actual := make([]*ir.Value, len(params))
	for i, param := range d.Parameters {
		var arg ast.Expression
		if i < len(args) {
			arg = args[i]
		} else {
			arg = b.defaultArgument(d, i)
			if b.zeroArrayDefault(arg, params[i].Type) {
				actual[i] = b.returned(b.zero(params[i].Type))
				continue
			}
			if f := b.defaults[param]; f != nil {
				actual[i] = b.invoke(site, f, nil)
				continue
			}
			if !literalDefault(arg) {
				b.unsupported(site, "non-literal default argument")
				return nil
			}
		}
		want := params[i].Type
		switch {
		case param.IsLazy:
			actual[i] = b.lazyArgument(arg, want)
		case param.IsConst && b.definition(want).Kind == ir.AddressType:
			actual[i] = b.receiverValue(arg, b.definition(want).Elem)
		case param.ByRef:
			actual[i] = b.referenceArgument(arg)
			if actual[i].Type != want {
				b.unsupported(arg, "reference conversion")
				return nil
			}
		default:
			actual[i] = b.assignedValue(arg, want)
			if i+1 < len(params) {
				actual[i] = b.savedArgument(actual[i])
			}
		}
	}
	return actual
}

// An empty bracket default initializes the entire fixed array.
func (b *body) zeroArrayDefault(arg ast.Expression, typ ir.Type) bool {
	elems, _, brackets := ast.BracketElements(ungroup(arg))
	return brackets && len(elems) == 0 && b.definition(typ).Kind == ir.ArrayType && b.definition(typ).Len >= 0
}

// Checking a writable index happens when the whole argument has been
// consumed. A value read instead reports the closing bracket.
func (b *body) referenceArgument(arg ast.Expression) *ir.Value {
	arg = ungroup(arg)
	switch a := arg.(type) {
	case *ast.IndexExpression:
		x := b.referenceOwner(a.Left)
		v, _ := b.elementAddressAt(a, x, b.indexOperand(x, a.Index), a.End())
		return v
	case *ast.MemberAccessExpression:
		if s, ok := b.unitStorage(a); ok {
			return b.addr(s)
		}
		v, _ := b.fieldAddress(a.Member, b.referenceOwner(a.Object), a.Member.Value)
		return v
	}
	v, _ := b.target(arg)
	return v
}

// Hold the container of a projected writable location. A later argument
// or the callee can release its last other owner before the write.
// The expression's cleanup handles both successful and exceptional calls.
func (b *body) referenceOwner(expr ast.Expression) *ir.Value {
	expr = ungroup(expr)
	x := b.projection(expr)
	if d := b.definition(x.Type); d.Kind == ir.AddressType && b.inlineObjectField(expr) {
		// Capture inline storage now so a later write need not revisit a
		// released object. A load borrows the record or fixed array in place.
		return b.emit.Emit(ir.OpLoad, d.Elem, x)
	}
	b.keepAlive(x)
	return x
}

// Follow only inline projections. In particular a map must keep its address
// so the first write through a missing key can insert the element.
func (b *body) inlineObjectField(expr ast.Expression) bool {
	for {
		switch e := ungroup(expr).(type) {
		case *ast.MemberAccessExpression:
			if b.definition(b.aggregateType(e.Object)).Kind == ir.ClassType {
				return true
			}
			expr = e.Object
		case *ast.IndexExpression:
			a, ok := types.GetUnderlyingType(b.info.GetResolvedType(e.Left)).(*types.ArrayType)
			if !ok || !a.IsStatic() {
				return false
			}
			expr = e.Left
		default:
			return false
		}
	}
}

// Lower nonliteral defaults in the declaration environment. A constant
// referenced by name must never resolve to a shadowing caller local.
func (b *body) compileDefaults(d *ast.FunctionDecl, fn *ir.Function) {
	if m := b.owners[d]; m != nil {
		d = m.decl
	}
	for i, param := range d.Parameters {
		arg := b.defaultArgument(d, i)
		if arg == nil || literalDefault(arg) {
			continue
		}
		want := fn.Params[len(fn.Params)-len(d.Parameters)+i].Type
		target := b.module.AddFunction("$default."+fn.Name+"."+param.Name.Value, want)
		b.defaults[param] = target
		f := b.body(target, b)
		if owner := b.owners[d]; owner != nil {
			f.bindShared(owner.owner)
		} else if h := b.helperOwners[fn]; h != nil {
			maps.Copy(f.vars, h.fields)
		}
		v := f.assignedValue(arg, want)
		if f.managed(v.Type) {
			f.acquire(v)
		}
		if f.leave(nil) {
			f.emit.Return(v)
		}
		f.finish()
	}
}

func literalDefault(expr ast.Expression) bool {
	if values, _, ok := ast.BracketElements(expr); ok && len(values) == 0 {
		return true
	}
	switch e := expr.(type) {
	case *ast.NilLiteral, *ast.IntegerLiteral, *ast.FloatLiteral, *ast.BooleanLiteral, *ast.StringLiteral, *ast.CharLiteral:
		return true
	case *ast.UnaryExpression:
		return literalDefault(e.Right)
	case *ast.GroupedExpression:
		return literalDefault(e.Expression)
	}
	return false
}

func (b *body) invoke(site ast.Node, fn *ir.Function, args []*ir.Value) *ir.Value {
	if value := b.emit.CallAt(site.Pos(), fn, args...); value != nil {
		if !fn.Builtin {
			return b.returned(value)
		}
		return value
	}
	// A procedure call used as a statement emits no SSA result.
	return &ir.Value{Type: ir.Void}
}

func (b *body) builtin(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	if v, ok := b.runtimeCall(site, name, args); ok {
		return v
	}
	if name == "assigned" && len(args) == 1 {
		x := b.expr(args[0])
		return b.emit.Emit(ir.OpNe, ir.Bool, x, b.zero(x.Type))
	}
	if (name == "include" || name == "exclude") && len(args) == 2 {
		return b.updateSet(site, args[0], args[1], name)
	}
	if value, ok := b.dateCall(site, name, args); ok {
		return value
	}
	if value, ok := b.variantCall(site, name, args); ok {
		return value
	}
	if v, ok := b.specialIntrinsic(site, name, args); ok {
		return v
	}
	return b.scalarCall(site, name, args)
}

func (b *body) scalarCall(site ast.Expression, name string, args []ast.Expression) *ir.Value {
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
	return b.scalarArguments(site, name, args)
}

func (b *body) scalarArguments(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	actual := make([]*ir.Value, len(args))
	for i, arg := range args {
		actual[i] = b.expr(arg)
		if d := b.definition(actual[i].Type); (name == "print" || name == "println") && d.Kind == ir.FunctionType && len(d.Params) == 0 {
			actual[i] = b.callback(arg, actual[i], nil)
		}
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
	if len(args) == 1 {
		// Integer bounds are static even for expressions with side effects.
		// A string or array named Integer still needs its value evaluated.
		if types.GetUnderlyingType(b.info.GetResolvedType(args[0])) == types.INTEGER {
			if name == "high" {
				return b.emit.Const(ir.Int, int64(math.MaxInt64))
			}
			return b.emit.Const(ir.Int, int64(math.MinInt64))
		}
		if t := b.enumID(args[0]); t != ir.Invalid {
			return b.enumBound(site, t, name)
		}
		x := b.expr(args[0])
		if b.definition(x.Type).Kind == ir.EnumType {
			return b.enumBound(site, x.Type, name)
		}
		if x.Type == ir.String || b.definition(x.Type).Kind == ir.ArrayType {
			return b.bound(x, name)
		}
	}
	return b.unsupported(site, "ordinal bound")
}

func (b *body) callIntrinsic(site ast.Expression, name string, actual []*ir.Value) *ir.Value {
	if len(actual) == 1 {
		v := actual[0]
		switch name {
		case "chr", "inttostr":
			if b.definition(v.Type).Kind == ir.EnumType {
				actual[0] = b.convert(site, v, ir.Int)
			}
		case "ord":
			if b.definition(v.Type).Kind == ir.EnumType || v.Type == ir.Int {
				return b.convert(site, v, ir.Int)
			}
		case "round", "trunc":
			// Widening a whole number here loses precision above 2^53.
			if v.Type == ir.Int {
				return v
			}
		case "length":
			if v.Type == ir.String || b.definition(v.Type).Kind == ir.ArrayType || b.definition(v.Type).Kind == ir.MapType {
				return b.emit.Emit(ir.OpLen, ir.Int, v)
			}
		case "variant":
			return b.intrinsicCall(site, "variant.box", ir.Variant, b.convert(site, v, ir.Variant))
		case "integer", "boolean", "float":
			return b.convert(site, v, b.resolved(site))
		}
	}
	return b.scalarIntrinsic(site, name, b.scalarResult(site, name), actual...)
}

func (b *body) scalarResult(site ast.Expression, name string) ir.Type {
	switch name {
	case "print", "println", "setrandseed", "randomize", "savetexttofile", "writeglobalvar", "cleanupglobalvars":
		return ir.Void
	}
	return b.resolved(site)
}

func (b *body) increment(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	if len(args) < 1 || len(args) > 2 {
		return b.unsupported(site, "increment arguments")
	}
	addr, t := b.target(args[0])
	if t != ir.Int && b.definition(t).Kind != ir.EnumType {
		return b.unsupported(site, "non-integer increment")
	}
	var step *ir.Value
	if len(args) == 2 {
		step = b.ordinalStep(args[1])
	} else {
		step = b.emit.Const(ir.Int, int64(1))
	}
	if step.Type != ir.Int {
		return b.unsupported(site, "non-integer increment")
	}
	old := b.emit.Emit(ir.OpLoad, t, addr)
	updated := b.ordinalChange(site, name, old, step)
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
	case "getstacktrace", "savetexttofile", "loadtextfromfile", "writeglobalvar", "readglobalvar", "readglobalvardef", "deleteglobalvar",
		"cleanupglobalvars", "incrementglobalvar", "compareexchangeglobalvar", "globalvarsnamescommatext":
		return true
	case "currentstacktrace", "random", "randomint", "setrandseed", "randseed", "randomize", "format", "hextoint",
		"bytesizetostr", "asciiuppercase", "ansiuppercase", "asciilowercase", "ansilowercase",
		"normalizestring", "strreplace", "stringofchar", "strtocsstext", "strtohtml", "strtohtmlattribute",
		"strtojson", "strtoxml", "vartofloatdef", "strsplit", "strjoin", "strreplacemacros":
		return true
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
	case "randg", "haversine", "isnan", "sqrt", "exp", "ln", "sin", "cos", "tan", "arctan", "int", "frac", "floor",
		"ceil", "power", "sign", "clamp", "log2", "log10", "logn", "isfinite", "isinfinite", "cotan",
		"arcsin", "arccos", "arctan2", "degtorad", "radtodeg", "hypot", "sinh", "cosh", "tanh",
		"arcsinh", "arccosh", "arctanh":
		return true
	}
	return false
}
