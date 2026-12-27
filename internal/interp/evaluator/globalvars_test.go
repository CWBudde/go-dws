package evaluator

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/interp/runtime"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/platform"
)

type globalVarPlatform struct {
	platform.Platform
	store *builtins.GlobalVarStore
}

func (p globalVarPlatform) GlobalVars() *builtins.GlobalVarStore { return p.store }

func TestEvaluator_PlatformGlobalVars(t *testing.T) {
	key := t.Name()
	t.Cleanup(func() {
		builtins.DefaultGlobalVars.Delete(key)
		builtins.DefaultGlobalVars.CleanupQueues(key)
	})
	ordinary, scoped := createTestEvaluator(), createTestEvaluator()
	scoped.engineState.Platform = globalVarPlatform{store: builtins.NewGlobalVarStore()}
	ctx := createTestContext()
	target := &ast.Identifier{Value: "dest"}
	scoped.DefineVar(ctx, target.Value, &runtime.IntegerValue{})
	call := func(e *Evaluator, name string, args ...ast.Expression) Value {
		t.Helper()
		value := e.Eval(&ast.CallExpression{
			Function:  &ast.Identifier{Value: name},
			Arguments: append([]ast.Expression{&ast.StringLiteral{Value: key}}, args...),
		}, ctx)
		if isError(value) {
			t.Fatalf("%s: %v", name, value)
		}
		return value
	}

	call(ordinary, "WriteGlobalVar", &ast.IntegerLiteral{Value: 99})
	call(scoped, "WriteGlobalVar", &ast.IntegerLiteral{Value: 41})
	call(scoped, "IncrementGlobalVar")
	call(scoped, "GlobalQueuePush", &ast.IntegerLiteral{Value: 2})
	call(scoped, "GlobalQueueInsert", &ast.IntegerLiteral{Value: 1})
	if got := call(scoped, "ReadGlobalVar"); got.String() != "42" {
		t.Errorf("scoped global = %v, want 42", got)
	}
	if got := call(scoped, "GlobalQueueLength"); got.String() != "2" {
		t.Errorf("scoped queue length = %v, want 2", got)
	}
	if got := call(ordinary, "GlobalQueueLength"); got.String() != "0" {
		t.Errorf("shared queue length = %v, want 0", got)
	}
	for _, tc := range []struct {
		reader string
		want   int64
	}{
		{"TryReadGlobalVar", 42},
		{"GlobalQueueFirst", 1},
		{"GlobalQueuePeek", 2},
		{"GlobalQueuePull", 1},
		{"GlobalQueuePop", 2},
	} {
		found := call(scoped, tc.reader, target)
		got := scoped.Eval(target, ctx)
		if !found.(*runtime.BooleanValue).Value || got.(*runtime.IntegerValue).Value != tc.want {
			t.Errorf("%s returned %v, target %v, want true and %d", tc.reader, found, got, tc.want)
		}
	}
	fallback := createTestEvaluator()
	fallback.engineState.Platform = globalVarPlatform{}
	if got := call(fallback, "ReadGlobalVar"); got.String() != "99" {
		t.Errorf("shared global = %v, want 99", got)
	}
}
