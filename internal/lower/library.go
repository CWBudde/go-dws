package lower

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower/datetime"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func (b *body) isFormatSettings(object ast.Expression) bool {
	meta, ok := b.info.GetResolvedType(object).(*types.ClassOfType)
	return ok && meta.ClassType != nil && ident.Equal(meta.ClassType.Name, "FormatSettings")
}

func (b *body) dateCall(site ast.Expression, name string, args []ast.Expression) (*ir.Value, bool) {
	switch name {
	case "decodedate":
		return b.decode(site, args, []string{"decode.year", "decode.month", "decode.day"}), true
	case "decodetime":
		return b.decode(site, args, []string{"hourof", "minuteof", "secondof", "millisecondof"}), true
	}
	ret, params, ok := datetime.Signature(name, len(args))
	if !ok {
		return nil, false
	}
	actual := make([]*ir.Value, len(args))
	for i, arg := range args {
		actual[i] = b.convert(arg, b.expr(arg), params[i])
	}
	return b.intrinsicCall(site, name, ret, actual...), true
}

func (b *body) decode(site ast.Expression, args []ast.Expression, parts []string) *ir.Value {
	if len(args) != len(parts)+1 {
		return b.unsupported(site, "date decoding arity")
	}
	input := b.convert(site, b.expr(args[0]), ir.Float)
	outputs := make([]*ir.Value, len(parts))
	for i, arg := range args[1:] {
		addr, t := b.target(arg)
		if t != ir.Int {
			return b.unsupported(arg, "date component type")
		}
		outputs[i] = addr
	}
	for i, name := range parts {
		v := b.intrinsicCall(site, name, ir.Int, input)
		b.emit.Effect(ir.OpStore, outputs[i], v)
	}
	return &ir.Value{Type: ir.Void}
}

func (b *body) variantCall(site ast.Expression, name string, args []ast.Expression) (*ir.Value, bool) {
	if len(args) == 0 && ident.HasPrefix(name, "var") {
		for _, c := range builtins.VarTypeConstants() {
			if ident.Equal(name, c.Name) {
				return b.emit.Const(ir.Int, c.Value), true
			}
		}
	}
	var ret ir.Type
	switch name {
	case "varclear":
		if len(args) != 1 {
			return b.unsupported(site, "VarClear argument"), true
		}
		dst, t := b.target(args[0])
		if t != ir.Variant {
			return b.unsupported(site, "VarClear storage type"), true
		}
		b.write(dst, b.zero(t))
		return &ir.Value{Type: ir.Void}, true
	case "varisempty", "varisnull", "varisclear", "varisarray", "varisnumeric", "varisstr", "defined":
		ret = ir.Bool
	case "vartype", "vartoint", "vartointdef":
		ret = ir.Int
	case "vartostr":
		ret = ir.String
	case "vartofloat", "vartofloatdef":
		ret = ir.Float
	case "varastype":
		ret = ir.Variant
	default:
		return nil, false
	}
	actual := make([]*ir.Value, len(args))
	for i, arg := range args {
		actual[i] = b.expr(arg)
	}
	return b.scalarIntrinsic(site, name, ret, actual...), true
}
