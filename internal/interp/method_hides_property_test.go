package interp

import (
	"os"
	"testing"
)

func TestMethodHidesProperty(t *testing.T) {
	t.Run("static receiver and cast", func(t *testing.T) {
		src, err := os.ReadFile("../../testdata/fixtures/SimpleScripts/method_with_name_of_prop.pas")
		if err != nil {
			t.Fatal(err)
		}
		assertOutput(t, runQuickwinScript(t, string(src)), "10\n20\n31\n30\n")
	})
	t.Run("different result type and inherited method", func(t *testing.T) {
		got := runQuickwinScript(t, `type TBase = class
  Field: Integer;
  property LabelText: Integer read Field;
end;
type TChild = class(TBase)
  function LabelText: String;
  begin Result := 'value=' + IntToStr(inherited LabelText); end;
end;
type TLeaf = class(TChild) end;
var leaf := new TLeaf;
leaf.Field := 42;
var s: String := leaf.labeltext;
PrintLn(s);
PrintLn(leaf.LabelText());
PrintLn(TChild(leaf).LabelText);
PrintLn(TBase(leaf).LabelText);`)
		assertOutput(t, got, "value=42\nvalue=42\nvalue=42\n42\n")
	})
}

func TestClassMethodHidesProperty(t *testing.T) {
	got := runQuickwinScript(t, `type TBase = class
  class var F: Integer;
  class property Data: Integer read F;
end;
type TChild = class(TBase)
  class function Data: Integer;
  begin Result := 9; end;
end;
TBase.F := 3;
PrintLn(TChild.Data);
PrintLn(TBase.Data);`)
	assertOutput(t, got, "9\n3\n")
}
