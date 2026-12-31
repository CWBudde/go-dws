package lower

import (
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func (b *body) intrinsicCall(site ast.Node, name string, result ir.Type, args ...*ir.Value) *ir.Value {
	return b.intrinsicAt(site.Pos(), name, result, args...)
}

func (b *body) intrinsicAt(pos token.Position, name string, result ir.Type, args ...*ir.Value) *ir.Value {
	fn := b.intrinsic(name, result, args)
	if v := b.emit.CallAt(pos, fn, args...); v != nil {
		return v
	}
	return &ir.Value{Type: ir.Void}
}

// A Variant-valued numeric or conversion builtin returns a scalar of a
// dynamically chosen type. Mark it at its producer so joins and inferred
// locals preserve it until a typed assignment, cast or argument boxes it.
func (b *body) scalarIntrinsic(node ast.Node, name string, ret ir.Type, args ...*ir.Value) *ir.Value {
	v := b.intrinsicCall(node, name, ret, args...)
	if ret == ir.Variant {
		return b.intrinsicCall(node, "variant.result", ret, v)
	}
	return v
}

func (b *body) specialIntrinsic(site ast.Expression, name string, args []ast.Expression) (*ir.Value, bool) {
	switch name {
	case "typeof":
		if b.browser != nil && len(args) == 1 {
			return b.intrinsicCall(site, "browser.typeof", ir.String, b.expr(args[0])), true
		}
	case "format":
		if len(args) == 2 {
			return b.formatValues(site, args[0], args[1])
		}
	case "unassigned":
		return b.intrinsicCall(site, "variant.unassigned", ir.Variant), true
	case "null":
		return b.intrinsicCall(site, "variant.null", ir.Variant), true
	case "maxint", "minint":
		if len(args) == 0 {
			return b.intrinsicCall(site, name, ir.Int), true
		}
	case "divmod":
		if len(args) == 4 {
			return b.divMod(site, args), true
		}
	case "succ", "pred":
		return b.successor(site, name, args)
	case "delete", "insert", "setlength":
		return b.mutateSequence(site, name, args), true
	case "trystrtoint", "trystrtofloat":
		return b.tryParseNumber(site, name, args)
	}
	return nil, false
}

func (b *body) tryParseNumber(site ast.Expression, name string, args []ast.Expression) (*ir.Value, bool) {
	if len(args) != 2 && (len(args) != 3 || name != "trystrtoint") {
		return nil, false
	}
	values := make([]*ir.Value, len(args))
	for i, arg := range args[:len(args)-1] {
		values[i] = b.expr(arg)
	}
	values[len(args)-1], _ = b.target(args[len(args)-1])
	return b.intrinsicCall(site, name, ir.Bool, values...), true
}

// An array inside an open Format argument list denotes one argument.
// Keep its type in the call instead of boxing its storage as a Variant.
func (b *body) formatValues(site, format, list ast.Expression) (*ir.Value, bool) {
	items, _, ok := ast.BracketElements(list)
	if !ok {
		return nil, false
	}
	for _, item := range items {
		if _, array := types.GetUnderlyingType(b.info.GetResolvedType(item)).(*types.ArrayType); array {
			actual := []*ir.Value{b.expr(format)}
			for _, arg := range items {
				actual = append(actual, b.expr(arg))
			}
			return b.intrinsicCall(site, "format.values", ir.String, actual...), true
		}
	}
	return nil, false
}

func (b *body) successor(site ast.Expression, name string, args []ast.Expression) (*ir.Value, bool) {
	if len(args) == 1 || len(args) == 2 {
		x, step := b.expr(args[0]), b.emit.Const(ir.Int, int64(1))
		if len(args) == 2 {
			step = b.ordinalStep(args[1])
		}
		return b.ordinalChange(site, name, x, step), true
	}
	return nil, false
}

func (b *body) ordinalStep(e ast.Expression) *ir.Value {
	return b.asOrdinal(e, b.expr(e))
}

// Evaluate both input arguments and addresses before either result is
// stored. An input may alias an output or the two outputs can alias.
func (b *body) divMod(site ast.Expression, args []ast.Expression) *ir.Value {
	x, y := b.expr(args[0]), b.expr(args[1])
	q, qt := b.target(args[2])
	r, rt := b.target(args[3])
	if x.Type != ir.Int || y.Type != ir.Int || qt != ir.Int || rt != ir.Int {
		return b.unsupported(site, "DivMod operands")
	}
	quotient := b.operation(site, ir.OpIntDiv, x, y)
	remainder := b.operation(site, ir.OpMod, x, y)
	b.emit.Effect(ir.OpStore, q, quotient)
	b.emit.Effect(ir.OpStore, r, remainder)
	return &ir.Value{Type: ir.Void}
}

var stringMembers = map[string]string{
	"length": "length", "copy": "string.copy", "startswith": "strbeginswith", "endswith": "strendswith",
	"contains": "strcontains", "indexof": "strfind", "tointeger": "strtoint", "tofloat": "strtofloat",
	"normalize": "normalizestring", "toxml": "strtoxml", "tohtml": "strtohtml", "tohtmlattribute": "strtohtmlattribute",
	"tocsstext": "strtocsstext", "tojson": "strtojson", "tolower": "lowercase", "toupper": "uppercase",
	"lowercase": "lowercase", "uppercase": "uppercase", "trim": "trim", "trimleft": "trimleft", "trimright": "trimright",
	"before": "strbefore", "after": "strafter", "deleteleft": "strdeleteleft", "deleteright": "strdeleteright",
	"matches": "strmatches", "isascii": "strisascii", "stripaccents": "stripaccents", "padleft": "padleft", "padright": "padright",
	"split": "strsplit", "substring": "substring", "substr": "substr", "replace": "strreplace",
}

func scalarMember(t ir.Type, key string) string {
	if key == "tostring" {
		return map[ir.Type]string{ir.Bool: "booltostr", ir.Int: "inttostr", ir.Float: "floattostr", ir.String: "string"}[t]
	}
	if numeric(t) && (key == "abs" || key == "sqr") || t == ir.Float && key == "sin" {
		return key
	}
	if numeric(t) && key == "compare" {
		return "comparenum"
	}
	if t == ir.String {
		return stringMembers[key]
	}
	if t == ir.Int {
		switch key {
		case "popcount", "testbit":
			return key
		case "tohexstring":
			return "inttohex"
		}
	}
	return ""
}

func (b *body) memberCall(site, object ast.Expression, member *ast.Identifier, args []ast.Expression) *ir.Value {
	if b.info.BuiltinNamespace(object) != "" {
		key := ident.Normalize(member.Value)
		if _, read := site.(*ast.MemberAccessExpression); read && types.IsPointerType(b.info.GetResolvedType(site)) {
			return b.builtinReference(site, key, b.resolved(site))
		}
		return b.builtin(site, key, args)
	}
	if b.info.UnitReceiver(object) != "" {
		return b.unitCall(site, object, member, args)
	}
	if v, ok := b.helperCall(site, object, member, args); ok {
		return v
	}
	if b.isFormatSettings(object) {
		return b.intrinsicCall(member, "formatsettings."+ident.Normalize(member.Value), b.resolved(site))
	}
	key := ident.Normalize(member.Value)
	if b.info.IsJSONNamespace(object) {
		return b.nativeJSONCall(site, key, args)
	}
	if t := b.enumID(object); t != ir.Invalid {
		return b.enumStatic(site, t, key, args)
	}
	if v, ok := b.staticMember(site, object, member, key, args); ok {
		return v
	}
	if (key == "include" || key == "exclude") && len(args) == 1 {
		return b.updateSet(site, object, args[0], key)
	}
	if enum, ok := b.info.GetResolvedType(object).(*types.EnumType); ok && ident.Equal(enum.Name, "DateTimeZone") {
		for name, value := range enum.Values {
			if ident.Equal(name, key) {
				return b.emit.Const(ir.Int, irOrdinal(value))
			}
		}
	}
	return b.instanceMember(site, object, member, key, args)
}

// Native JSON.Parse yields a browsable JSONVariant. The imported JS_JSON
// property follows the separate external-property binding in staticMember.
func (b *body) nativeJSONCall(site ast.Expression, key string, args []ast.Expression) *ir.Value {
	if key != "parse" || len(args) != 1 {
		return b.unsupported(site, "JSON namespace call")
	}
	arg := b.expr(args[0])
	if arg.Type != ir.String {
		return b.unsupported(site, "JSON.Parse argument type")
	}
	return b.intrinsicCall(site, "variant.nativeparse", ir.Variant, arg)
}

func (b *body) instanceMember(site, object ast.Expression, member *ast.Identifier, key string, args []ast.Expression) *ir.Value {
	if t := b.aggregateType(object); b.definition(t).Kind == ir.RecordType {
		return b.objectMember(site, member, b.receiverValue(object, t), key, args)
	}
	x := b.expr(object)
	// With a parameterless function pointer, the checked member can
	// belong to the result (including a class reference) of the call.
	if d := b.definition(x.Type); d.Kind == ir.FunctionType && len(d.Params) == 0 && b.objectType(d.Return) {
		x = b.callback(object, x, nil)
	}
	if b.objectType(x.Type) {
		return b.objectMember(site, member, x, key, args)
	}
	if x.Type == ir.Variant {
		return b.variantMember(site, object, member, x, args)
	}
	if x.Type == ir.Exception && (key == "message" || key == "classname" || key == "stacktrace") {
		return b.intrinsicCall(member, "exception."+key, ir.String, x)
	}
	return b.valueMember(site, member, x, key, args)
}

// A bare v.Clone reads a key, while v.Clone() invokes a connector
// method. Argument count alone cannot distinguish the two.
func (b *body) variantMember(site, object ast.Expression, member *ast.Identifier, x *ir.Value, args []ast.Expression) *ir.Value {
	json := types.IsJSONVariant(b.info.GetResolvedType(object))
	_, field := site.(*ast.MemberAccessExpression)
	key := b.emit.Const(ir.String, member.Value)
	if b.browser != nil && !json {
		if field {
			return b.intrinsicCall(site, "browser.read", ir.Variant, x, key)
		}
		return b.pageInvoke(site, x, key, args)
	}
	if !field && json {
		return b.unsupported(site, "JSONVariant method")
	}
	if len(args) > 0 {
		return b.valueMember(site, member, x, ident.Normalize(member.Value), args)
	}
	name := "variant.index"
	if json && ident.Equal(member.Value, "length") {
		name = "variant.lengthmember"
	}
	return b.intrinsicCall(site, name, ir.Variant, x, key)
}

func (b *body) valueMember(site ast.Expression, member *ast.Identifier, x *ir.Value, key string, args []ast.Expression) *ir.Value {
	switch b.definition(x.Type).Kind {
	case ir.MapType:
		return b.mapMember(site, x, key, args)
	case ir.EnumType:
		return b.enumMember(member, x, key, args)
	case ir.ArrayType:
		return b.arrayMember(site, member, x, key, args)
	case ir.RecordType:
		if len(args) > 0 {
			return b.unsupported(site, "record method")
		}
		ptr, t := b.fieldAddress(site, x, key)
		return b.emit.Emit(ir.OpLoad, t, ptr)
	}
	if x.Type == ir.String && (key == "low" || key == "high") {
		return b.bound(x, key)
	}
	name := scalarMember(x.Type, key)
	if name == "" {
		return b.unsupported(site, "")
	}
	actual := []*ir.Value{x}
	for _, arg := range args {
		actual = append(actual, b.expr(arg))
	}
	if name == "length" {
		return b.emit.Emit(ir.OpLen, ir.Int, x)
	}
	if key == "tostring" && len(args) == 0 {
		return b.intrinsicCall(member, name, ir.String, x)
	}
	return b.intrinsicCall(member, name, b.memberResult(site), actual...)
}

func (b *body) memberResult(site ast.Expression) ir.Type {
	if fn, ok := b.info.GetResolvedType(site).(*types.FunctionType); ok {
		return b.valueType(site, fn.ReturnType)
	}
	return b.resolved(site)
}

func (b *body) mutateSequence(site ast.Expression, name string, args []ast.Expression) *ir.Value {
	dest := 0
	if name == "insert" {
		dest = 1
	}
	if len(args) <= dest {
		return b.unsupported(site, "missing mutation target")
	}
	actual := make([]*ir.Value, len(args))
	var addr *ir.Value
	for i, arg := range args {
		if i != dest {
			actual[i] = b.expr(arg)
			continue
		}
		var t ir.Type
		addr, t = b.target(arg)
		if t != ir.String && b.definition(t).Kind != ir.ArrayType {
			return b.unsupported(site, "sequence target")
		}
		actual[i] = b.emit.Emit(ir.OpLoad, t, addr)
	}
	if b.definition(actual[dest].Type).Kind == ir.ArrayType {
		if name == "insert" && len(actual) == 3 {
			actual = []*ir.Value{actual[1], actual[2], actual[0]}
		}
		return b.intrinsicCall(site, "array."+name, ir.Void, actual...)
	}
	result := b.intrinsicCall(site, "string."+name, ir.String, actual...)
	b.emit.Effect(ir.OpStore, addr, result)
	return &ir.Value{Type: ir.Void}
}

func (b *body) readIndex(e *ast.IndexExpression) *ir.Value {
	if p, x, args := b.propertyTarget(e); p != nil {
		return b.readProperty(e, x, p, args)
	}
	x := b.expr(e.Left)
	if !b.inert(e.Index) {
		b.keepAlive(x)
	}
	if x.Type == ir.Variant {
		if b.browser != nil && !types.IsJSONVariant(b.info.GetResolvedType(e.Left)) {
			return b.intrinsicCall(e, "browser.read", ir.Variant, x, b.expr(e.Index))
		}
		return b.intrinsicCall(e, "variant.index", ir.Variant, x, b.expr(e.Index))
	}
	if x.Type == ir.String {
		return b.intrinsicAt(e.Left.End(), "string.index", ir.String, x, b.expr(e.Index))
	}
	ptr, t := b.elementAddress(e, x, b.indexOperand(x, e.Index))
	return b.emit.Emit(ir.OpLoad, t, ptr)
}

func (b *body) writeStringIndex(s *ast.AssignmentStatement, idx *ast.IndexExpression) {
	// Simple assignment evaluates the replacement before the target.
	char := b.expr(s.Value)
	addr, t := b.target(idx.Left)
	if t != ir.String || s.Operator != token.ASSIGN && s.Operator != 0 {
		b.unsupported(s, "string index write")
		return
	}
	index := b.expr(idx.Index)
	// Either operand can assign the string. Update its current value.
	x := b.emit.Emit(ir.OpLoad, t, addr)
	pos := idx.Left.End()
	switch s.Value.(type) {
	case *ast.CharLiteral, *ast.StringLiteral:
		// The checker already requires one character for a literal.
	default:
		// Check the index first at the bracket. A dynamic replacement
		// can be empty, which is an error at the assignment operator.
		b.intrinsicAt(pos, "string.index", ir.String, x, index)
		pos = s.Pos()
	}
	result := b.intrinsicAt(pos, "string.set", ir.String, x, index, char)
	b.emit.Effect(ir.OpStore, addr, result)
}
