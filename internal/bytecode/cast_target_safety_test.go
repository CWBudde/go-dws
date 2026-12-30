package bytecode_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

// These targets used to be rejected by the stack compiler. Preserve the
// distinction between a type test and a call returning a Boolean value.
func TestVMParityCastTargets(t *testing.T) {
	const checker = "type TChecker=class function Check:Boolean; begin Result:=False; end; end; var Obj:=new TChecker;"
	const fn = "type TCheck=function:Boolean; function Check:Boolean; begin Result:=False; end; var P:TCheck:=@Check;"
	const method = "type TCheck=function:Boolean of object; " + checker + " var P:TCheck:=@Obj.Check;"
	cases := []equivalence.Case{
		{Name: "grouped as", Source: "var Obj: TObject; PrintLn(((Obj as TObject)));", Output: "nil\n"},
		{Name: "grouped is", Source: "var Obj: TObject; var Meta: TClass; PrintLn(((Obj is Meta)));", Output: "False\n"},
		{Name: "qualified", Source: "type THolder = record Meta: TClass; end; var Holder: THolder; var o:=new TObject; PrintLn(o is Holder.Meta);", Output: "True\n"},
		{Name: "object print", Source: "type I=interface end; type T=class(I) end; var a:I; var obj:=new T; PrintLn(a); a:=obj; PrintLn(obj); PrintLn(a);", Output: "nil\nT instance\nTInterfaceSymbol\n"},
	}
	for _, tc := range []struct{ name, decl, rhs string }{
		{"routine", "function Check:Boolean; begin Result:=False; end;", "Check"},
		{"pointer", fn, "P"},
		{"grouped pointer", fn, "(P)"},
		{"method pointer", method, "P"},
		{"grouped method pointer", method, "(P)"},
		{"bound method", checker, "Obj.Check"},
		{"grouped bound method", checker, "(Obj.Check)"},
		{"class method", "type TChecker=class class function Check:Boolean; begin Result:=False; end; end;", "TChecker.Check"},
	} {
		cases = append(cases, equivalence.Case{Name: tc.name, Source: tc.decl + " PrintLn(false is " + tc.rhs + ");", Output: "True\n"})
	}
	checkVMParity(t, cases)
}
