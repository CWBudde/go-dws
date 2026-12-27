package fixture

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/ir"
)

func TestJavaScriptSelection(t *testing.T) {
	root := fixtures(t, "BuildScripts", map[string]string{
		"a.dws": "{$ifndef JS_CODEGEN} bad(); {$endif} {$ifndef CONDITION}bad();{$endif}",
		"b.dws": "PrintLn(bad);", "b.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]",
		"c.dws": "PrintLn(1);", "c.txt": "1\n", "c.jstxt": "",
		"d.dws": "PrintLn(1);", "d.txt": "1", "d.optimized.jstxt": "wrong",
		"unit.pas": "bad();", "array_element_var.dws": "bad();", "array_element_var2.dws": "bad();",
	})
	var calls int
	target := backend.Target{Name: "js", Compile: func(context.Context, *ir.Module, string) (backend.Program, error) {
		return runFunc(func(context.Context, string) (backend.Result, error) {
			calls++
			if calls == 1 {
				return backend.Result{}, nil
			}
			return backend.Result{Output: "1\n"}, nil
		}), nil
	}}
	got, err := RunCategory(t.Context(), root, "BuildScripts", target, time.Second)
	if err != nil || calls != 3 || !slices.Equal(got.Passed, []string{"a.dws", "d.dws"}) ||
		!slices.Equal(got.Diagnostics, []string{"b.dws"}) || len(got.Failed) != 1 ||
		got.Failed[0].Name != "c.dws" || got.Scored() != 4 || len(got.Skipped) != 0 {
		t.Fatalf("report=%+v calls=%d err=%v", got, calls, err)
	}
}

func TestJavaScriptEnvelopes(t *testing.T) {
	result := backend.Result{Output: "partial\n", Failure: &backend.Failure{Message: "TEST", Line: 1, Column: 2}}
	got := javaScriptOutput([]string{"Hint: example"}, result)
	want := "Errors >>>>\nHint: example\nResult >>>>\nErrors >>>>\nRuntime Error: TEST\nResult >>>>\npartial\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, tc := range []struct {
		want, got string
		match     bool
	}{
		{"", "", true},
		{"a", "a\n", true},
		{"a\r\nb", "a\nb\r\n", true},
		{"a\n", "a", false},
		{"a\n\n", "a\n", false},
		{" ", "", false},
		{"a", " a\n", false},
		{"a\t", "a\n", false},
	} {
		if sameJavaScriptOutput(tc.want, tc.got) != tc.match {
			t.Errorf("compare %q with %q, want match %v", tc.want, tc.got, tc.match)
		}
	}
}

func TestJavaScriptDWScriptOutputs(t *testing.T) {
	profile := executionProfileFor("js-dwscript", "SimpleScripts")
	if got := profile.rejection("bad"); got != "bad\n" {
		t.Fatalf("compiler diagnostic = %q", got)
	}
	if got := executionProfileFor("js-dwscript", "BuildScripts").rejection("bad"); got != "Errors >>>>\nbad\n" {
		t.Fatalf("build diagnostic = %q", got)
	}
	result := backend.Result{Output: "partial\n", Failure: &backend.Failure{Message: "test", Line: 2, Column: 3}}
	if got := profile.render(nil, result); got != output(nil, result) {
		t.Fatalf("lost the original DWScript failure location: %q", got)
	}
	for _, invalid := range []string{"a", " a\n", "a \n", "a\t\n", "a\n\n"} {
		if profile.equal("a\n", invalid) {
			t.Errorf("accepted changed output %q", invalid)
		}
	}
}

func TestJavaScriptOutput(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": "PrintLn(bad);", "a.jstxt": "Errors >>>>\r\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\r\n",
		"b.pas": "PrintLn(1);", "b.txt": "Errors >>>>\nRuntime Error: Division by zero\nResult >>>>\n1\n",
		"c.pas": "PrintLn(1);", "c.txt": "Errors >>>>\nRuntime Error: Division by zero\nResult >>>>\n1 \n",
	})
	target := backend.Target{Name: "js", Compile: func(context.Context, *ir.Module, string) (backend.Program, error) {
		return runFunc(func(context.Context, string) (backend.Result, error) {
			return backend.Result{Output: "1\n", Failure: &backend.Failure{Message: "Division by zero", Line: 2, Column: 3}}, nil
		}), nil
	}}
	got, err := RunCategory(t.Context(), root, "SimpleScripts", target, time.Second)
	if err != nil || !slices.Equal(got.Diagnostics, []string{"a.pas"}) || !slices.Equal(got.Passed, []string{"b.pas"}) || len(got.Failed) != 1 || got.Failed[0].Name != "c.pas" {
		t.Fatalf("report=%+v err=%v", got, err)
	}
}
