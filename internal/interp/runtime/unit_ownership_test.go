package runtime

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCallStack_UnitOwnership(t *testing.T) {
	stack := NewCallStack(2)
	if err := stack.PushWithUnit("UnitProc", "", nil, "FirstUnit"); err != nil {
		t.Fatal(err)
	}
	if got := stack.CurrentUnit(); got != "FirstUnit" {
		t.Fatalf("unit = %q", got)
	}
	if err := stack.PushWithUnit("MainCallback", "", nil, ""); err != nil {
		t.Fatal(err)
	}
	if got := stack.CurrentUnit(); got != "" {
		t.Fatalf("main callback inherited unit %q", got)
	}
	if err := stack.PushWithUnit("Overflow", "", nil, "OtherUnit"); err == nil {
		t.Fatal("expected overflow")
	}
	clone := stack.Clone()
	clone.Pop()
	if got := clone.CurrentUnit(); got != "FirstUnit" {
		t.Fatalf("clone unit = %q", got)
	}
	if got := stack.CurrentUnit(); got != "" {
		t.Fatalf("clone changed original unit to %q", got)
	}
	stack.Pop()
	if got := stack.CurrentUnit(); got != "FirstUnit" {
		t.Fatalf("restored unit = %q", got)
	}
	stack.Clear()
	if got := stack.CurrentUnit(); got != "" {
		t.Fatalf("cleared unit = %q", got)
	}
	stack.Pop()
}

func TestExecutionContext_UnitOwnership(t *testing.T) {
	ctx := NewExecutionContext(NewEnvironment())
	ctx.SetCurrentUnit("DeclaringUnit")
	clone := ctx.Clone()
	if got := clone.CurrentUnit(); got != "DeclaringUnit" {
		t.Fatalf("clone unit = %q", got)
	}
	clone.SetCurrentUnit("")
	if got := ctx.CurrentUnit(); got != "DeclaringUnit" {
		t.Fatalf("clone changed original unit to %q", got)
	}
	if err := ctx.Reset(); err != nil {
		t.Fatal(err)
	}
	if got := ctx.CurrentUnit(); got != "" {
		t.Fatalf("reset unit = %q", got)
	}
}

func TestMethodMetadata_BindingPreservesUnit(t *testing.T) {
	declaration := &ast.FunctionDecl{Name: &ast.Identifier{Value: "Execute"}}
	callable := MethodMetadataFromAST(declaration)
	callable.UnitName = "declaringunit"
	implementation := &ast.FunctionDecl{Name: &ast.Identifier{Value: "Execute"}, Body: &ast.BlockStatement{}}
	callable.BindImplementation(implementation)
	if callable.UnitName != "declaringunit" {
		t.Fatalf("binding lost unit: %q", callable.UnitName)
	}
}

func TestExecutionContext_PublicUnitEnv(t *testing.T) {
	root := NewEnvironment()
	ctx := NewExecutionContext(root)
	if got := ctx.PublicUnitEnv("Missing"); got != nil {
		t.Fatalf("unexpected unit environment %v", got)
	}
	first := ctx.NewPublicUnitEnv("First")
	last := ctx.NewPublicUnitEnv("Last")
	first.Define("Items", NewArrayValue(types.NewDynamicArrayType(types.INTEGER), nil))
	items := NewArrayValue(types.NewDynamicArrayType(types.STRING), nil)
	last.Define("Items", items)
	root.ImportUnit(last)
	root.ImportUnit(first)
	ctx.SetProgramImports([]*ast.Identifier{{Value: "First"}, {Value: "LAST"}})
	if ctx.Clone().PublicUnitEnv("last") != last {
		t.Fatal("call frame lost unit storage")
	}
	if _, ok := root.GetLocal("Items"); ok {
		t.Fatal("program owns imported items")
	}
	frame := NewEnclosedEnvironment(root)
	if got, _ := frame.Get("items"); got != items {
		t.Fatalf("expected live array from last import, got %v", got)
	}
	replacement := NewArrayValue(items.ArrayType, nil)
	if err := frame.Set("ITEMS", replacement); err != nil {
		t.Fatal(err)
	}
	if got, _ := last.GetLocal("Items"); got != replacement {
		t.Fatal("write through alias lost typed array")
	}
	if got, _ := first.GetLocal("Items"); got == replacement {
		t.Fatal("write through alias affected first import")
	}
	if err := last.Set("Items", items); err != nil {
		t.Fatal(err)
	}
	if got, _ := root.Get("Items"); got != items {
		t.Fatal("alias retained stale array")
	}
	if frame.Has("Missing") || frame.Set("Missing", items) == nil {
		t.Fatal("missing variable resolved through import")
	}
	root.Define("Items", replacement)
	if got, _ := frame.Get("Items"); got != replacement {
		t.Fatal("program variable failed to shadow import")
	}
	if err := ctx.Reset(); err != nil {
		t.Fatal(err)
	}
	if ctx.PublicUnitEnv("Last") != nil {
		t.Fatal("unit environment survived reset")
	}
}
