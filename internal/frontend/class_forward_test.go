package frontend

import "testing"

func TestCompile_ClassForwards(t *testing.T) {
	for _, name := range []string{"classname_already_exists", "missing_class2", "class_circular", "partial_class2"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
		})
	}
	t.Run("source order with completed and short classes", func(t *testing.T) {
		assertDiagnostics(t, `type TZ = class;
type TB = class;
type IA = interface;
type TA = class;
type tb = class end;
type TC = class(TB);`, "", []string{
			`Syntax Error: Class "TZ" isn't defined completely [line: 1, column: 16]`,
			`Syntax Error: Interface "IA" isn't defined completely [line: 3, column: 20]`,
			`Syntax Error: Class "TA" isn't defined completely [line: 4, column: 16]`,
		})
	})
	t.Run("duplicate retains original spelling and latest position", func(t *testing.T) {
		assertDiagnostics(t, "type TOne = class;\ntype tone = class  ;", "", []string{
			`Syntax Error: There is already a forward declaration of the "TOne" class [line: 2, column: 20]`,
			`Syntax Error: Class "TOne" isn't defined completely [line: 2, column: 20]`,
		})
	})
	t.Run("reserved class preserves builtin", func(t *testing.T) {
		assertDiagnostics(t, "type tOBject = class end;\ntype TChild = class(TObject);", "", []string{
			`Syntax Error: Name "tOBject" is reserved [line: 1, column: 6]`,
		})
	})
	t.Run("stop skips forward validation", func(t *testing.T) {
		assertDiagnostics(t, "type T = class;\nPrintLn(1,);", "", []string{
			`Syntax Error: Expression expected [line: 2, column: 11]`,
		})
	})
}
