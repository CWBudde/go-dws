package evaluator

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
	interptypes "github.com/cwbudde/go-dws/internal/interp/types"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestPropertyIndexModes_RuntimeMetadata(t *testing.T) {
	e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, nil, runtime.NewRefCountManager())
	ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
	prop := &ast.PropertyDecl{Name: &ast.Identifier{Value: "P"}, Type: &ast.TypeAnnotation{Name: "Integer"}, IndexParams: []*ast.Parameter{
		{Name: &ast.Identifier{Value: "A"}, ByRef: true},
		{Name: &ast.Identifier{Value: "B"}, ByRef: true},
		{Name: &ast.Identifier{Value: "C"}, IsConst: true},
		{Name: &ast.Identifier{Value: "D"}},
	}}
	// The same constructor registers class and interface properties, including unchecked runs.
	info := e.convertPropertyDecl(nil, prop, ctx)
	want := []types.PropertyIndexMode{types.PropertyIndexVar, types.PropertyIndexVar, types.PropertyIndexConst, types.PropertyIndexValue}
	if len(info.IndexParamModes) != len(want) {
		t.Fatalf("mode count = %d, want %d", len(info.IndexParamModes), len(want))
	}
	for i, mode := range want {
		if info.IndexMode(i) != mode {
			t.Errorf("mode %d = %d, want %d", i, info.IndexMode(i), mode)
		}
	}
}

func TestPropertyIndexModes_LegacyPreparation(t *testing.T) {
	e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, nil, runtime.NewRefCountManager())
	ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
	ctx.Env().Define("X", &runtime.IntegerValue{Value: 5})
	prop := &types.PropertyInfo{IndexParamNames: []string{"I"}}
	args, err := e.preparePropertyIndices(prop, []ast.Expression{&ast.Identifier{Value: "X"}}, nil, ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(args) != 1 {
		t.Fatalf("args = %v", args)
	}
	if _, isRef := args[0].(ReferenceAccessor); isRef {
		t.Fatal("legacy metadata must pass a value")
	}
	if got := args[0].(*runtime.IntegerValue).Value; got != 5 {
		t.Fatalf("value = %d, want 5", got)
	}
}

func TestPropertyIndexModes_OriginalArgumentError(t *testing.T) {
	e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, nil, runtime.NewRefCountManager())
	ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
	original := &runtime.ErrorValue{Message: "original container error [line: 7, column: 3]"}
	ctx.Env().Define("Broken", original)
	prop := &types.PropertyInfo{IndexParamNames: []string{"I"}, IndexParamModes: []types.PropertyIndexMode{types.PropertyIndexVar}}
	index := &ast.IndexExpression{Left: &ast.Identifier{Value: "Broken"}, Index: &ast.IntegerLiteral{Value: 0}}
	_, err := e.preparePropertyIndices(prop, []ast.Expression{index}, index, ctx)
	if text := argumentEvaluationError(original, ctx).Error(); text != original.String() {
		t.Fatalf("existing argument error text changed: %q", text)
	}
	if err != original {
		t.Fatalf("argument error identity lost: got %v, want original %v", err, original)
	}
}

func TestPropertyIndexModes_RejectPartialSignature(t *testing.T) {
	e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, nil, runtime.NewRefCountManager())
	ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
	ctx.Env().Define("X", &runtime.IntegerValue{Value: 5})
	prop := &types.PropertyInfo{IndexParamNames: []string{"I", "J"}, IndexParamModes: []types.PropertyIndexMode{types.PropertyIndexVar}}
	args := []ast.Expression{&ast.Identifier{Value: "X"}, &ast.Identifier{Value: "X"}}
	if _, err := e.preparePropertyIndices(prop, args, nil, ctx); !isError(err) {
		t.Fatal("partial explicit mode signature must not silently default to value")
	}
}

func TestIncompletePropertyBindings(t *testing.T) {
	id := &ast.Identifier{Value: "P"}
	bad := &ast.Identifier{Value: "Missing"}
	site := &ast.MemberAccessExpression{Object: bad, Member: id}
	prop := &types.PropertyInfo{Name: "P", ReadKind: types.PropAccessMethod, WriteKind: types.PropAccessMethod}
	for name, binding := range map[string]*ast.PropertyBinding{
		"empty":                 {},
		"missing-accessor":      {Read: site},
		"missing-receiver":      {Read: &ast.MemberAccessExpression{Member: id}, Property: prop},
		"missing-member":        {Read: &ast.MemberAccessExpression{Object: bad}, Property: prop},
		"missing-method-owner":  {Read: site, Property: prop, Method: &ast.PropertyMethodBinding{}},
		"missing-owner":         {Read: site, Property: prop, Method: &ast.PropertyMethodBinding{Owner: types.NewClassType("Gone", nil), Name: "Get"}},
		"missing-helper-target": {Read: site, Property: prop, Helper: &types.HelperType{}},
	} {
		t.Run(name, func(t *testing.T) {
			info := ast.NewSemanticInfo()
			info.SetPropertyRead(id, binding)
			info.SetPropertyWrite(id, binding)
			e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, info, runtime.NewRefCountManager())
			ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
			if got := e.Eval(id, ctx); !isError(got) {
				t.Fatalf("read = %v, want script error", got)
			}
			if got := e.Eval(&ast.AssignmentStatement{Target: id, Value: &ast.IntegerLiteral{Value: 2}}, ctx); !isError(got) {
				t.Fatalf("write = %v, want script error", got)
			}
		})
	}
}

func TestIncompletePropertyParameterNames(t *testing.T) {
	e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, nil, runtime.NewRefCountManager())
	ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
	class := runtime.NewClassInfo("Base")
	expr := &ast.Identifier{Value: "I"}
	prop := &types.PropertyInfo{Name: "P", IsIndexed: true, IndexParamNames: []string{"I", "J"}, ReadExpr: expr}
	indices := []Value{&runtime.IntegerValue{Value: 3}}
	if got := e.evalInheritedPropertyExpression(&runtime.NilValue{}, class, prop, expr, indices, ctx); !isError(got) {
		t.Fatalf("read = %v, want script error for inconsistent parameter names", got)
	}
}

func TestIncompleteRecordIndexBinding(t *testing.T) {
	id := &ast.Identifier{Value: "r"}
	node := &ast.IndexExpression{Left: id, Index: &ast.IntegerLiteral{Value: 1}}
	prop := &types.RecordPropertyInfo{Name: "P", IsIndexed: true, IndexParamNames: []string{"i"}, ReadKind: types.PropAccessExpression, WriteKind: types.PropAccessExpression}
	owner := types.NewRecordType("T", nil)
	for name, binding := range map[string]*ast.RecordIndexBinding{
		"empty":             {},
		"missing-owner":     {Receiver: id, Property: prop, Indices: []ast.Expression{node.Index}},
		"missing-index":     {Receiver: id, Property: prop, Owner: owner, Indices: []ast.Expression{nil}, Reader: prop, Writer: prop},
		"missing-bodies":    {Receiver: id, Property: prop, Owner: owner, Indices: []ast.Expression{node.Index}, Reader: prop, Writer: prop},
		"missing-accessors": {Receiver: id, Property: prop, Owner: owner, Indices: []ast.Expression{node.Index}},
	} {
		t.Run(name, func(t *testing.T) {
			info := ast.NewSemanticInfo()
			info.SetRecordIndex(node, binding)
			e := NewEvaluator(interptypes.NewTypeSystem(), nil, nil, nil, info, runtime.NewRefCountManager())
			ctx := runtime.NewExecutionContext(runtime.NewEnvironment())
			ctx.Env().Define("r", &runtime.RecordValue{RecordType: owner})
			if got := e.Eval(node, ctx); !isError(got) {
				t.Fatalf("read = %v, want script error", got)
			}
			if got := e.Eval(&ast.AssignmentStatement{Target: node, Value: &ast.IntegerLiteral{Value: 2}}, ctx); !isError(got) {
				t.Fatalf("write = %v, want script error", got)
			}
		})
	}
}
