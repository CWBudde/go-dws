package frontend

import "testing"

func TestCompile_RecordEmpty(t *testing.T) {
	t.Run("incompatible getter then empty record then missing member", func(t *testing.T) {
		assertDiagnostics(t, fixtureSource(t, "record_empty.pas"), "record_empty.pas", fixtureExpectation(t, "record_empty.txt"))
	})

	t.Run("stored field prevents empty record error", func(t *testing.T) {
		assertDiagnostics(t, `type TRec = record
   F: String;
   function GetText: String;
   begin Result := F; end;
   property Text: Integer read gEtTeXt;
end;`, "test.pas", []string{
			`Syntax Error: Field/method "GetText" has an incompatible type [line: 5, column: 32]`,
		})
	})

	t.Run("valid fieldless records", func(t *testing.T) {
		assertDiagnostics(t, `type TRec = record
   function GetText: String;
   begin Result := 'Hello'; end;
end;
type TProp = record
   function GetText: String;
   begin Result := 'Hello'; end;
   property Text: String read gEtTeXt;
end;`, "test.pas", nil)
	})
}
