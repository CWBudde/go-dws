package interp

import "testing"

func TestHelperDefaultArguments(t *testing.T) {
	const helper = `type H = helper for Integer
 function ReadIt(x: Integer = D): Integer; begin Result := x; end;
end;
`
	for _, tc := range []struct {
		name, declaration, calls, want string
	}{
		{"bound", helper, "PrintLn(obj.ReadIt()); PrintLn(obj.ReadIt(9)); PrintLn(obj.ReadIt);", "7\n9\n7\n"},
		{"explicit", helper, "PrintLn(H.ReadIt(obj)); PrintLn(H.ReadIt(obj, 9));", "7\n9\n"},
		{"inherited", helper + "type J = helper(H) for Integer end;\n", "PrintLn(obj.ReadIt()); PrintLn(J.ReadIt(obj)); PrintLn(obj.ReadIt(9));", "7\n7\n9\n"},
		{"helper constant", `type H = helper for Integer
 const D = 8;
 function ReadIt(x: Integer = D): Integer; begin Result := x; end;
end;
type J = helper(H) for Integer const D = 10; end;
`, "PrintLn(obj.ReadIt()); PrintLn(J.ReadIt(obj));", "8\n8\n"},
		{"out of line", `type H = helper for Integer
 function ReadIt(x: Integer = D): Integer;
end;
function H.ReadIt(x: Integer): Integer; begin Result := x; end;
`, "PrintLn(obj.ReadIt()); PrintLn(H.ReadIt(obj));", "7\n7\n"},
		{"function helper", `function ReadIt(item: Integer; x: Integer = D): Integer; helper; begin Result := x; end;
`, "PrintLn(obj.ReadIt()); PrintLn(obj.ReadIt(9));", "7\n9\n"},
		{"overloaded", `type H = helper for Integer
 function ReadIt(x: Integer = D): Integer; overload; begin Result := x; end;
 function ReadIt(x: String): Integer; overload; begin Result := 11; end;
end;
`, "PrintLn(obj.ReadIt()); PrintLn(obj.ReadIt('a')); PrintLn(H.ReadIt(obj)); PrintLn(obj.ReadIt);", "7\n11\n7\n7\n"},
		{"bare overloaded", `type H = helper for Integer
 function ReadIt(x: String): Integer; overload; begin Result := 11; end;
 function ReadIt(x: Integer = D): Integer; overload; begin Result := x; end;
end;
`, "PrintLn(obj.ReadIt);", "7\n"},
		{"trailing default", `type H = helper for Integer
 function ReadIt(v: Integer; x: Integer = D): Integer; begin Result := v+x; end;
end;
`, "PrintLn(obj.ReadIt(D)); PrintLn(H.ReadIt(obj, D)); PrintLn(D);", "49\n49\n42\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "const D = 7;\n" + tc.declaration + "var obj := 1;\nprocedure Check; const D = 42; begin " + tc.calls + " end; Check;"
			compileAndRunWithHelperTransfer(t, source, "helper_defaults.pas", tc.want)
		})
	}
}

func TestHelperDefaultRequiredArgument(t *testing.T) {
	const prefix = "type H = helper for Integer procedure Take(v: Integer; count: Integer = 7); begin end; end; var obj := 1; "
	for _, call := range []string{"obj.Take();", "H.Take(obj);"} {
		assertCompileError(t, prefix+call, "More arguments expected")
	}
}
