package dwscript_test

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestCompile_ExpandingGeneric(t *testing.T) {
	testutil.RunBounded(t, checkExpandingGeneric)
}

func checkExpandingGeneric(t *testing.T) {
	const src = `type TG<T> = class
  Next: TG<TG<T>>;
end;
var x: TG<Integer>;`
	for _, check := range []bool{true, false} {
		engine, err := dwscript.New(dwscript.WithTypeCheck(check))
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			prog, err := engine.Compile(src)
			var ce *dwscript.CompileError
			if prog != nil || !errors.As(err, &ce) || len(ce.Errors) != 1 {
				t.Fatalf("typeCheck=%v: expected one compile error, got %v", check, err)
			}
			d := ce.Errors[0]
			if d.Code != "E_GENERICS_LIMIT" || d.Line != 2 || d.Column != 9 || d.Message != "Generic specialization depth exceeds 32" {
				t.Fatalf("typeCheck=%v: unexpected diagnostic: %v", check, d)
			}
		}
	}
}

func TestCompile_FiniteGeneric(t *testing.T) {
	engine, err := dwscript.New()
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{
		"type TG<T> = class Next: TG<T>; end; var x: TG<Integer>;",
		"type TG<T> = class Value: T; end; var x: TG<TG<Integer>>;",
	} {
		if _, err := engine.Compile(src); err != nil {
			t.Errorf("%s: %v", src, err)
		}
	}
}
