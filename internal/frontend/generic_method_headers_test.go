package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_GenericMethodHeaders(t *testing.T) {
	t.Run("unused templates", func(t *testing.T) {
		const name = "../GenericsFail/implem_mismatch1"
		assertDiagnostics(t, fixtureSource(t, name+".pas"), "", fixtureExpectation(t, name+".txt"))
	})
	t.Run("valid two parameters", func(t *testing.T) {
		assertDiagnostics(t, `type TPair<A,B> = class procedure SetPair(a: A; b: B); end;
procedure TPair<A,B>.SetPair(a: A; b: B); begin end;
var P := new TPair<Integer,String>;`, "", nil)
	})
	t.Run("mismatched second parameter", func(t *testing.T) {
		assertDiagnostics(t, `type TPair<A,B> = class procedure SetPair; end;
procedure TPair<A,Other>.SetPair; begin end;`, "", []string{
			`Syntax Error: B expected but Other found [line: 2, column: 19]`,
		})
	})
	t.Run("case hint", func(t *testing.T) {
		const source = `type TBox<Item> = class procedure Clear; end;
procedure TBox<item>.Clear; begin end;`
		assertDiagnostics(t, source, "", []string{`Hint: "item" does not match case of declaration ("Item") [line: 2, column: 16]`})
		if got := Compile(source, "", semantic.HintsLevelDisabled).DiagnosticStrings(); len(got) != 0 {
			t.Fatal(got)
		}
	})
	t.Run("case hint across specializations", func(t *testing.T) {
		assertDiagnostics(t, `type TBox<Item> = class procedure Clear; end;
procedure TBox<
    item>.Clear; begin end;
var A := new TBox<Integer>;
var B := new TBox<String>;`, "", []string{
			`Hint: "item" does not match case of declaration ("Item") [line: 3, column: 5]`,
		})
	})
	t.Run("one duplicate error across specializations", func(t *testing.T) {
		assertDiagnostics(t, `type TBox<T> = class procedure Clear; end;
procedure TBox<T>.Clear; begin end;
procedure TBox<T>.Clear; begin end;
var A := new TBox<Integer>;
var B := new TBox<String>;`, "", []string{
			`Syntax Error: There is already a method with name "Clear" [line: 3, column: 24]`,
		})
	})
	t.Run("overloads", func(t *testing.T) {
		assertDiagnostics(t, `type TC<T> = class
 procedure Take(x: Integer); overload;
 procedure Take(x: String); overload;
end;
procedure TC<T>.Take(x: Integer); begin end;
procedure TC<T>.Take(x: String); begin end;`, "", nil)
	})
}
