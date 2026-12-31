package dwscript

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestEngine_QualifiedBuiltin(t *testing.T) {
	checkBothModesCases(t, equivalence.QualifiedBuiltins())
}

func TestEngine_QualifiedBuiltinUnchecked(t *testing.T) {
	checkBothModesCases(t, equivalence.QualifiedBuiltins(), WithTypeCheck(false))
}

func TestEngine_QualifiedBuiltinWrites(t *testing.T) {
	const source = `var v: Variant := 3;
var s := 'abc';
var q,r: Integer;
var a: array of Integer;
var n: Float;
Internal.VarClear(v);
Internal.Delete(s, 1, 1);
Internal.SetLength(s, 1);
Internal.Insert('x', s, 2);
Internal.DivMod(9, 4, q, r);
PrintLn(VarIsEmpty(v)); PrintLn(s); PrintLn(q); PrintLn(r);
Internal.SetLength(a, 2); a[1] := 7; Internal.Delete(a, 0);
PrintLn(Length(a)); PrintLn(a[0]);
Internal.TryStrToInt('ff', 16, q); Internal.TryStrToInt('12', r);
Internal.TryStrToFloat('2.5', n);
PrintLn(q); PrintLn(r); PrintLn(n);`
	const want = "True\nbx\n2\n1\n1\n7\n255\n12\n2.5\n"
	t.Run("checked", func(t *testing.T) { checkBothModesOutput(t, source, want) })
	t.Run("unchecked", func(t *testing.T) { checkBothModesOutput(t, source, want, WithTypeCheck(false)) })
}

func TestEngine_QualifiedBuiltinUncheckedAddress(t *testing.T) {
	for _, name := range []string{"VarClear", "Delete", "SetLength", "DivMod", "TryReadGlobalVar"} {
		t.Run(name, func(t *testing.T) {
			for _, compat := range []bool{false, true} {
				engine, err := New(WithTypeCheck(false), WithDWScriptCompatibility(compat), WithOutput(nil))
				if err != nil {
					t.Fatal(err)
				}
				program, err := engine.Compile("var f := @Internal." + name + "; Print('late');")
				if err != nil {
					t.Fatal(err)
				}
				result, err := engine.Run(program)
				var failure *RuntimeError
				if !errors.As(err, &failure) || !strings.Contains(failure.Message, "cannot take address of Internal."+name) ||
					result == nil || result.Success || result.Output != "" {
					t.Fatalf("compatibility=%t: got %+v, %v, want address error before Print", compat, result, err)
				}
			}
		})
	}
}
