package frontend

import (
	"slices"
	"testing"
)

func TestCompile_ConstructorOverrideDiagnostics(t *testing.T) {
	for _, name := range []string{
		"SimpleScripts/inherited_constructor",
		"SimpleScripts/new_class2",
		"SimpleScripts/constructor_overload",
		"OverloadsPass/overload_override",
	} {
		t.Run(name, func(t *testing.T) {
			lines := fixtureExpectation(t, "../"+name+".txt")
			var want []string
			if len(lines) > 0 && lines[0] == "Errors >>>>" {
				want = lines[1:slices.Index(lines, "Result >>>>")]
			}
			assertDiagnostics(t, fixtureSource(t, "../"+name+".pas"), name+".pas", want)
		})
	}
}

func TestCompile_AbstractConstructorSignatures(t *testing.T) {
	const source = `type TBase = class
  constructor Create; overload; virtual; abstract;
  constructor Create(i: Integer); overload; virtual; abstract;
end;
type TPartial = class(TBase)
  constructor Create; overload; override; begin end;
end;
type TComplete = class(TPartial)
  constructor Create(i: Integer); overload; override; begin end;
end;
type TLeaf = class(TComplete) end;
new TPartial;
new TComplete(1);
new TLeaf(1);`
	assertDiagnostics(t, source, "abstract.pas", []string{
		`Error: Trying to create an instance of an abstract class [line: 12, column: 1]`,
	})
}
