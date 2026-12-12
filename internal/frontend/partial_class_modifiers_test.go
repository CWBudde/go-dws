package frontend

import "testing"

func TestCompile_PartialClassModifiers(t *testing.T) {
	t.Run("modifiers added across declarations", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "partial_class4.pas"), "", fixtureExpectation(t, "partial_class4.txt"))
	})
	t.Run("repeating and omitting prior modifiers", func(t *testing.T) {
		assertDiagnostics(t, `type TBase = class end;
type T = class abstract partial(TBase) end;
type T = class abstract partial(TBase) end;
type T = partial class end;`, "", nil)
	})
	t.Run("external parent and name", func(t *testing.T) {
		assertDiagnostics(t, `type THost = class external end;
type T = class external 'Native' partial(THost) end;
type T = class external 'Native' partial end;
type T = class partial end;`, "", nil)
	})
	t.Run("external root retained across parts", func(t *testing.T) {
		assertDiagnostics(t, `type T = class external partial end;
type T = partial class end;`, "", nil)
	})
	t.Run("matching an added modifier after recovery", func(t *testing.T) {
		assertDiagnostics(t, `type T = partial class end;
type T = class sealed partial end;
type T = class sealed partial end;`, "", []string{
			`Syntax Error: Modifiers do not match previous "partial" declaration of class [line: 2, column: 23]`,
		})
	})
}
