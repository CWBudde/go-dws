package frontend

import "testing"

func TestCompile_HelperMixedRoles(t *testing.T) {
	const (
		instance = " procedure Pick(v: Integer); overload; begin end;\n"
		class    = " class procedure Pick(v: String); overload; begin end;\n"
		static   = " class procedure Pick(v: Boolean); overload; static; begin end;\n"
		start    = "type T = class end;\ntype H = helper for T\n"
		calls    = "end;\nvar o := T.Create;\n"
		noMatch  = `Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 7, column: 3]`
	)
	for _, tt := range []struct {
		name, methods, call string
		want                []string
	}{
		{"instance then class", instance + class, "o.Pick(1);", []string{noMatch}},
		{"class then instance", class + instance, "o.Pick('x');", []string{noMatch}},
		{"instance then static", instance + static, "o.Pick(1);", []string{noMatch}},
		{"static then instance", static + instance, "o.Pick(true);", []string{noMatch}},
		{"class then static", class + static, "o.Pick('x');", []string{noMatch}},
		{"static then class", static + class, "o.Pick(true);", []string{noMatch}},
		{"type receiver", class + instance, "T.Pick(1);",
			[]string{`Syntax Error: Class method or constructor expected [line: 7, column: 3]`}},
		{"type receiver class", instance + class, "T.Pick('x');", nil},
		{"type receiver static", class + static, "T.Pick(true);", nil},
		{"class first body", class + instance, "o.Pick(1); H.Pick(T,'x');", nil},
		{"static first body", static + instance, "o.Pick(1); H.Pick(true);", nil},
		{"no injected Self", instance + static, "o.Pick(o,1);", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertCallableDiagnostics(t, start+tt.methods+calls+tt.call, tt.want...)
		})
	}
	// With three entries [Apply, Pick, Pick], FindLocal hits the newer
	// Pick. ReadSelfMethod passes the body's Self without a metaclass cast.
	assertCallableDiagnostics(t, start+instance+class+
		" procedure Apply; begin Pick('x'); end;\nend;",
		`Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 5, column: 25]`)
	assertCallableDiagnostics(t, start+instance+class+
		" procedure Apply; begin Pick(1); end;\nend;")
}

func TestCompile_RecordHelperMixedRoles(t *testing.T) {
	const (
		header   = "type R = record x: Integer; end;\ntype H = helper for R\n"
		class    = " class procedure Pick(n: Integer); overload; begin end;\n"
		instance = " procedure Pick(s: String); overload; begin end;\n"
	)
	assertCallableDiagnostics(t, header+class+instance+"end;\nR.Pick(1);",
		`Syntax Error: Class method or constructor expected [line: 6, column: 3]`,
		`Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 6, column: 3]`)
	assertCallableDiagnostics(t, header+class+instance+"end;\nR.Pick('a');",
		`Syntax Error: Class method or constructor expected [line: 6, column: 3]`)
	assertCallableDiagnostics(t, header+instance+class+"end;\nR.Pick(1);")
	assertCallableDiagnostics(t, header+class+instance+"end;\nH.Pick(R,1);")
}

func TestCompile_HelperTargetOwnership(t *testing.T) {
	const base = `type B = class end;
type C = class(B) end;
`
	const member = " procedure Pick(v: Integer); overload; begin end;\nend;\n"
	for _, tt := range []struct {
		name, source string
		want         []string
	}{
		{"strict ancestor", base + "type H = strict helper for B\n" + member + "var o := C.Create;\no.Pick(1);",
			[]string{`Syntax Error: There is no accessible member with name "Pick" for type C [line: 7, column: 3]`}},
		{"strict alias", "type Num = Integer;\ntype H = strict helper for Integer\n" + member + "var n: Num;\nn.Pick(1);",
			[]string{`Syntax Error: There is no accessible member with name "Pick" for type Num [line: 6, column: 3]`}},
		{"strict underlying", "type Num = Integer;\ntype H = strict helper for Num\n" + member + "var n: Integer;\nn.Pick(1);",
			[]string{`Syntax Error: There is no accessible member with name "Pick" for type Integer [line: 6, column: 3]`}},
		{"no pooling", base + "type H = helper for B\n" + member + `type J = helper for C
 procedure Pick(v: String); overload; begin end;
end;
var o := C.Create;
o.Pick(1);`, []string{`Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 10, column: 3]`}},
		{"no parent overload fallback", "type H = helper for Integer\n" + member + `type J = helper(H) for Integer
 procedure Pick(v: String); overload; begin end;
end;
var n: Integer;
n.Pick(1);`, []string{`Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 8, column: 3]`}},
		{"derived", base + "type H = helper for B\n" + member + "var o := C.Create;\no.Pick(1); H.Pick(o,1);", nil},
		{"explicit strict", base + "type H = strict helper for B\n" + member + "var o := C.Create;\nH.Pick(o,1);", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			assertCallableDiagnostics(t, tt.source, tt.want...)
		})
	}
}

func TestCompile_HelperOverloadOwnerDoesNotFallThrough(t *testing.T) {
	assertHelperCallDiagnostics(t, `type H1 = helper for Integer
procedure Take(v: Integer); overload; begin end;
end;
type H2 = helper for Integer
procedure Take(v: String); overload; begin end;
end;
var item: Integer;
item.Take('x');`, []string{`Syntax Error: There is no overloaded version of "Take" that can be called with these arguments [line: 8, column: 6]`})
}

func TestCompile_HelperTypeReceiverUsesDeclaringOwner(t *testing.T) {
	assertHelperCallDiagnostics(t, `type H1 = helper for Integer
function Pick(v: Integer): String; begin Result := 'first'; end;
end;
type H2 = helper for Integer
class function Pick(v: Integer): String; begin Result := 'second'; end;
end;
PrintLn(Integer.Pick(1));`, []string{`Syntax Error: Class method or constructor expected [line: 7, column: 17]`})
}
