package frontend

import "testing"

func TestCompile_MetaclassFieldProperty(t *testing.T) {
	for _, name := range []string{"class_property2", "property_error7", "property_read1"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}

	const declarations = `type TItem = class
  Value: Integer;
end;
type THolder = class
  Field: TItem;
  property Item: TItem read Field;
end;
`
	t.Run("write continuation and independent read", func(t *testing.T) {
		assertDiagnostics(t, declarations+`THolder.Item {comment}
 .Value := THolder.Item.Value;`, "<test>", []string{
			"Syntax Error: Object reference needed to read/write an object field [line: 9, column: 2]",
			"Syntax Error: Object reference needed to read/write an object field [line: 9, column: 20]",
		})
	})
	t.Run("instance receiver", func(t *testing.T) {
		assertDiagnostics(t, declarations+`var h: THolder;
h.Item.Value := h.Item.Value;`, "<test>", nil)
	})
}
