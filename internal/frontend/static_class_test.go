package frontend

import "testing"

func TestStaticClassDiagnostics(t *testing.T) {
	for _, name := range []string{"static_class1", "static_class2", "static_class3"} {
		t.Run(name, func(t *testing.T) {
			assertDiagnostics(t, fixtureSource(t, name+".pas"), name+".pas", fixtureExpectation(t, name+".txt"))
		})
	}
}

func TestStaticClassInheritance(t *testing.T) {
	const source = "type TSub = class(TBase)\n procedure Act; begin end;\nend;\n" +
		"type TBase = class static end;\n" +
		"type TLeaf = class(TSub) end;\nvar obj : TLeaf;"
	assertDiagnostics(t, source, "", []string{
		`Syntax Error: Class "TSub" is static, no instances allowed [line: 2, column: 12]`,
		`Syntax Error: Class "TLeaf" is static, no instances allowed [line: 6, column: 9]`,
	})
}

func TestStaticClassAbstractCalls(t *testing.T) {
	const source = "type TBase = class static\n class procedure Act; virtual; abstract;\nend;\n" +
		"type TSub = class(TBase) class procedure Act; override; begin end; end;\n" +
		"var c: class of TBase := TSub;\nc.Act; TSub.Act;\nTBase.Act();"
	assertDiagnostics(t, source, "", []string{
		`Error: Trying to use an abstract class [line: 7, column: 7]`,
	})
}

func TestStaticClassConstructorChecks(t *testing.T) {
	const source = "type TBase = class static constructor Create; begin end; end;\n" +
		"TBase.Create();\ntype TPlain = class static end;\nTPlain.Create();"
	assertDiagnostics(t, source, "", []string{
		`Syntax Error: Class "TBase" is static, no instances allowed [line: 1, column: 39]`,
		`Syntax Error: Class "TBase" is static, instantiation not allowed [line: 2, column: 7]`,
		`Syntax Error: Class "TBase" is static, instantiation not allowed [line: 2, column: 7]`,
		`Syntax Error: Class "TPlain" is static, instantiation not allowed [line: 4, column: 8]`,
	})
}

func TestStaticClassInheritedConstructor(t *testing.T) {
	const source = "type TBase = class static constructor Build; begin end; end;\n" +
		"type TSub = class(TBase) end;\nTSub.Build();"
	assertDiagnostics(t, source, "", []string{
		`Syntax Error: Class "TBase" is static, no instances allowed [line: 1, column: 39]`,
		`Syntax Error: Class "TSub" is static, instantiation not allowed [line: 3, column: 6]`,
		`Syntax Error: Class "TBase" is static, instantiation not allowed [line: 3, column: 6]`,
	})
}
