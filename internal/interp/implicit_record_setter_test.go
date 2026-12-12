package interp

import (
	"os"
	"testing"
)

func TestImplicitRecordSetter(t *testing.T) {
	t.Run("record argument before and after mutation", func(t *testing.T) {
		src, err := os.ReadFile("../../testdata/fixtures/SimpleScripts/var_param_rec_method.pas")
		if err != nil {
			t.Fatal(err)
		}
		assertOutput(t, runQuickwinScript(t, string(src)), "12\n24\n")
	})

	t.Run("field reader and method writer", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TRec = record
  F: Integer;
  procedure SetProp(v: Integer);
  begin F := v * 2; end;
  property Prop: Integer read F write SetProp;
  procedure Assign;
  begin pRoP := 12; end;
end;
var r: TRec;
r.Assign;
PrintLn(r.F);`), "24\n")
	})

	t.Run("write only property hides outer variable", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
var Prop := 1;
type TRec = record
  F: Integer;
  property Prop: Integer write F;
  procedure Assign;
  begin Prop := 12; end;
end;
var r: TRec;
r.Assign;
PrintLn(r.F);
PrintLn(Prop);`), "12\n1\n")
	})

	t.Run("local shadows property", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TRec = record
  F: Integer;
  property Prop: Integer write F;
  procedure Assign;
  begin
    var Prop := 1;
    Prop := 12;
    PrintLn(Prop);
  end;
end;
var r: TRec;
r.Assign;
PrintLn(r.F);`), "12\n0\n")
	})

	t.Run("reject read only property", func(t *testing.T) {
		assertCompileError(t, `
type TRec = record
  F: Integer;
  property Prop: Integer read F;
  procedure Assign;
  begin Prop := 12; end;
end;`, "read-only")
	})

	t.Run("reject incompatible value", func(t *testing.T) {
		assertCompileError(t, `
type TRec = record
  F: Integer;
  property Prop: Integer write F;
  procedure Assign;
  begin Prop := 'bad'; end;
end;`, `Cannot assign "String" to "Integer"`)
	})
}
