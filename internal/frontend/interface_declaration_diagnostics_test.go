package frontend

import "testing"

func TestCompile_InterfaceDeclarationDiagnostics(t *testing.T) {
	for _, name := range []string{
		"implement_interface1", "method_decl_error1", "method_decl_syntax1", "intf_forwarded_not_implem1",
		"intf_forwarded_not_implem2", "interface_redefine",
	} {
		t.Run(name, func(t *testing.T) {
			f := "../InterfacesFail/" + name
			assertDiagnostics(t, fixtureSource(t, f+".pas"), name+".pas", fixtureExpectation(t, f+".txt"))
		})
	}

	t.Run("first missing method in derived interface before parent", func(t *testing.T) {
		const source = "type IBase = interface procedure A; end;\n" +
			"type IChild = interface(IBase) procedure Zed; procedure Bee; end;\n" +
			"type T = class(TObject, IChild) end;"
		assertDiagnostics(t, source, "methods.pas", []string{
			`Syntax Error: Missing matching method "Zed" for interface "IChild" [line: 3, column: 25]`,
		})
	})

	t.Run("forward completion preserves earlier type references", func(t *testing.T) {
		const source = "type IFoo = interface; var f: IFoo; type IFoo = interface procedure Test; end; f.Test;"
		assertDiagnostics(t, source, "completed.pas", nil)
	})

	t.Run("stop skips incomplete forward checks", func(t *testing.T) {
		assertDiagnostics(t, "type IFoo = interface;\ntype T = partial", "stop.pas", []string{
			`Syntax Error: CLASS expected [line: 2, column: 10]`,
		})
	})
}
