package frontend

import "testing"

func TestCompile_EnumInitializerRecovery(t *testing.T) {
	t.Run("enums2", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "enums2.pas"), "enums2.pas", fixtureExpectation(t, "enums2.txt"))
	})
	t.Run("lookahead after expression", func(t *testing.T) {
		assertDiagnostics(t, "var n: Integer; type T = (A = n + 1 {comment}\n  , B = 2.5\n   );", "", []string{
			"Syntax Error: Constant expression expected [line: 2, column: 3]",
			"Syntax Error: Integer expression expected [line: 3, column: 4]",
		})
	})
	t.Run("stop after earlier initializer", func(t *testing.T) {
		assertDiagnostics(t, "type T = (A = 1.5, 2); Missing;", "", []string{
			"Syntax Error: Integer expression expected [line: 1, column: 18]",
			"Syntax Error: Name expected [line: 1, column: 20]",
		})
	})
	t.Run("declared type of integer-valued float", func(t *testing.T) {
		assertDiagnostics(t, "const F: Float = 2;\ntype T = (A = F);", "", []string{
			"Syntax Error: Integer expression expected [line: 2, column: 16]",
		})
	})
	t.Run("ordinal extensions", func(t *testing.T) {
		assertDiagnostics(t, "type T = (A = True, B = 'a', C = Chr(65));", "", nil)
	})
	t.Run("integer constants", func(t *testing.T) {
		assertDiagnostics(t, "const N = 2; type T = (A = -1, B = N + 1, C = Ord('a'));", "", nil)
	})
}
