package frontend

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestCompile_SealedClass(t *testing.T) {
	t.Run("sealed", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "sealed.pas"), "sealed.pas", fixtureExpectation(t, "sealed.txt"))
	})
	t.Run("sealed subclass can be constructed", func(t *testing.T) {
		source := "type TBase = class end; type TLeaf = class sealed(TBase) end; var x := new TLeaf;"
		assertDiagnostics(t, source, "", nil)
		parsed := Parse(source)
		printed := printer.New(printer.DefaultOptions()).Print(parsed.Program)
		if !strings.Contains(printed, "class sealed(TBase)") {
			t.Fatalf("lost sealed modifier in %q", printed)
		}
	})
	t.Run("sealed parent allows later diagnostics", func(t *testing.T) {
		assertDiagnostics(t, "type Base = class sealed end;\ntype TChild = class(Base) end;\nMissing;", "", []string{
			`Syntax Error: Class "Base" is sealed, inheriting is not allowed [line: 2, column: 21]`,
			`Syntax Error: Unknown name "Missing" [line: 3, column: 1]`,
		})
	})
}
