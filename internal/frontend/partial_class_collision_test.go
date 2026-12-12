package frontend

import "testing"

func TestCompile_PartialClassNameCollision(t *testing.T) {
	t.Run("forward fixture", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "partial_class5.pas"), "", fixtureExpectation(t, "partial_class5.txt"))
	})
	t.Run("alias stays usable", func(t *testing.T) {
		assertDiagnostics(t, `type TCode = Integer;
type tCODE = partial class;
var N: TCode := 1;
PrintLn(N + 2);`, "", []string{
			`Syntax Error: Name "TCode" already exists [line: 2, column: 22]`,
			`Syntax Error: Class "" isn't defined completely [line: 2, column: 27]`,
		})
	})
	t.Run("record stays usable after complete class", func(t *testing.T) {
		assertDiagnostics(t, `type TRec = record X: Integer; end;
type TRec = partial class end;
var R: TRec;
R.X := 1;`, "", []string{
			`Syntax Error: Name "TRec" already exists [line: 2, column: 21]`,
		})
	})
	t.Run("later class referenced by earlier alias", func(t *testing.T) {
		assertDiagnostics(t, `type TAlias = TLater;
type TLater = partial class;
type TLater = partial class end;
var V: TAlias;`, "", nil)
	})
}
