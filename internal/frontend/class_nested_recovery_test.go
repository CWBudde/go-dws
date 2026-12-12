package frontend

import "testing"

func TestCompile_AnonymousClassMemberRecovery(t *testing.T) {
	t.Run("unterminated outer class", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "class_nested.pas"), "", fixtureExpectation(t, "class_nested.txt"))
	})
	t.Run("resume after anonymous body", func(t *testing.T) {
		assertDiagnostics(t, `type TOuter = class
  Item = class
    type TInner = class end;
  end {comment} ;
  Value: Integer;
end;`, "", []string{
			"Syntax Error: Anonymous class not allowed by compiler options [line: 2, column: 10]",
			"Syntax Error: Constant expression expected [line: 4, column: 17]",
		})
	})
	t.Run("explicit nested type and constant", func(t *testing.T) {
		assertDiagnostics(t, `type TOuter = class
  type TInner = class end;
  const Count = 1;
end;`, "", nil)
	})
}
