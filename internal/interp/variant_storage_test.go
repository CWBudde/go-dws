package interp

import (
	"io"
	"testing"

	"github.com/cwbudde/go-dws/internal/interp/runtime"
)

func TestVariantStorage_Representation(t *testing.T) {
	for _, tc := range []struct{ name, decl string }{
		{"assignment", "var dest:Variant;dest:=source;"},
		{"reassign after clear", "var dest:Variant:=1;VarClear(dest);dest:=source;"},
		{"function", "function Get:Variant;begin Result:=source end;var dest:=Get();"},
		{"exit", "function Get:Variant;begin Exit(source) end;var dest:=Get();"},
		{"clear", "var dest:Variant:=source;VarClear(dest);"},
		{"missing key", "var dict:array[String] of Variant;var dest:=dict['missing'];"},
		{"element", "var items:array of Variant;items.SetLength(1);var dest:=items[0];"},
		{"uninitialized field", "type TRow=record item:Variant;end;var row:TRow;var dest:=row.item;"},
		{"type alias", "type TVal=Variant;var dest:TVal:=source;"},
		{"class field", "type TRow=class item:Variant:=source;end;var row:=new TRow;var dest:=row.item;"},
		{"record field", "type TRow=record item:Variant:=source;end;var row:TRow;var dest:=row.item;"},
		{"record literal", "type TRow=record item:Variant;end;var row:TRow:=(item:source);var dest:=row.item;"},
		{"record default", "type TRow=record item:Variant:=source;x:Integer;end;var row:TRow:=(x:1);var dest:=row.item;"},
		{"array record", "type TRow=record item:Variant:=source;end;var rows:array[1..3] of TRow;var dest:=rows[1].item;"},
		{"fixed array", "var items:array[1..3] of Variant;var dest:=items[1];"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			i := New(io.Discard)
			result := runScript(t, i, "type TBox=class(IInterface) end; var source:IInterface:=new TBox;"+tc.decl)
			if isError(result) {
				t.Fatal(result)
			}
			dest, _ := i.Env().Get("dest")
			if _, ok := dest.(*runtime.VariantValue); !ok {
				t.Fatalf("declared Variant held %T", dest)
			}
		})
	}
}
