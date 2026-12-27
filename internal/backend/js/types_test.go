package js_test

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/ir"
)

func intrinsic(m *ir.Module, name string, result ir.Type, params ...ir.Type) *ir.Function {
	fn := m.AddFunction(name, result)
	fn.Builtin = true
	for _, typ := range params {
		fn.AddParam("", typ)
	}
	return fn
}

func TestEmit_InvalidArraySignatures(t *testing.T) {
	m := new(ir.Module)
	ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start")).Return(nil)
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: -1, Elem: ir.Int})
	fixed := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: 3, Elem: ir.Int})
	for _, tc := range []struct {
		name   string
		params []ir.Type
		result ir.Type
	}{
		{"array.add", []ir.Type{a, ir.String}, ir.Void},
		{"array.add", []ir.Type{fixed, ir.Int}, ir.Void},
		{"array.setlength", []ir.Type{fixed, ir.Int}, ir.Void},
		{"array.copy", []ir.Type{a}, fixed},
		{"array.indexof", []ir.Type{a, ir.String}, ir.Int},
		{"array.reverse", nil, ir.Void},
		{"array.insert", []ir.Type{a, ir.Int, ir.Int}, ir.Int},
		{"array.concat", []ir.Type{a, ir.String}, a},
		{"array.sort", []ir.Type{a, ir.Int}, a},
		{"array.pack", []ir.Type{a}, a},
		{"array.clear", []ir.Type{fixed}, ir.Void},
		{"array.swap", []ir.Type{a, ir.Int}, a},
		{"array.contains", []ir.Type{a, ir.String}, ir.Bool},
		{"trystrtoint", []ir.Type{ir.String, ir.Int}, ir.Bool},
		{"strsplit", []ir.Type{ir.String, ir.String}, a},
		{"strjoin", []ir.Type{a, ir.String}, ir.String},
		{"format", []ir.Type{ir.String, ir.Int}, ir.String},
		{"exception.create", []ir.Type{ir.String, ir.Int}, ir.Exception},
		{"exception.is", []ir.Type{ir.Exception, ir.Int}, ir.Bool},
	} {
		m.Functions = m.Functions[:1]
		intrinsic(m, tc.name, tc.result, tc.params...)
		if code, err := js.Emit(m); code != nil || !errors.Is(err, backend.ErrUnsupported) {
			t.Errorf("wrong signature accepted for %s: %v", tc.name, err)
		}
	}
}

func TestEmit_OversizeStaticArray(t *testing.T) {
	m := new(ir.Module)
	ir.NewBuilder(m.AddFunction("entry", ir.Void).AddBlock("start")).Return(nil)
	a := m.AddType(ir.TypeDef{Kind: ir.ArrayType, Len: 1 << 32, Elem: ir.Int})
	m.AddGlobal("tooLarge", a)
	if code, err := js.Emit(m); code != nil || !errors.Is(err, backend.ErrUnsupported) {
		t.Errorf("expected unsupported static length, got %v", err)
	}
}
