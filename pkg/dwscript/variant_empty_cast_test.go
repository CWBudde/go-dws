package dwscript

import (
	"strings"
	"testing"
)

// An empty Variant has no payload. Casts must report that or yield the
// empty value, never dereference the missing payload.
func TestEngine_EmptyVariantCast(t *testing.T) {
	const decl = "type TItem=class end; type TKind=(kOne,kTwo); type TKinds=set of TKind;"
	for _, source := range []struct{ name, setup, value string }{
		{"declared", "var v:Variant;", "v"},
		{"cleared", "var v:Variant:=1; VarClear(v);", "v"},
		{"element", "var a:array[0..1] of Variant;", "a[0]"},
		{"field", "type THolder=class item:Variant; end; var h:=new THolder;", "h.item"},
		{"result", "function Get:Variant; begin end;", "Get()"},
	} {
		for _, tc := range []struct{ name, cast, output, failure string }{
			{"Integer", "Integer(%)", "", "cannot cast UNASSIGNED to Integer"},
			{"Float", "Float(%)", "", "cannot cast UNASSIGNED to Float"},
			{"Boolean", "Boolean(%)", "", "cannot cast UNASSIGNED to Boolean"},
			{"enum", "Ord(TKind(%))", "", "cannot cast UNASSIGNED to enum TKind"},
			{"set", "kOne in TKinds(%)", "", "cannot cast UNASSIGNED to set TKinds"},
			{"String", "String(%)+'|'", "|\n", ""},
			{"class", "TItem(%)=nil", "True\n", ""},
			{"as Integer", "% as Integer", "", "cannot cast UNASSIGNED to Integer"},
			{"as String", "(% as String)+'|'", "|\n", ""},
		} {
			t.Run(source.name+"/"+tc.name, func(t *testing.T) {
				engine, err := New(WithOutput(nil))
				if err != nil {
					t.Fatal(err)
				}
				program, err := engine.Compile(decl + source.setup + "PrintLn(" + strings.ReplaceAll(tc.cast, "%", source.value) + ");")
				if err != nil {
					t.Fatal(err)
				}
				result, err := engine.Run(program)
				if tc.failure != "" {
					if err == nil || !strings.Contains(err.Error(), tc.failure) {
						t.Fatalf("error %v, want %q", err, tc.failure)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if result.Output != tc.output {
					t.Fatalf("output %q, want %q", result.Output, tc.output)
				}
			})
		}
	}
}
