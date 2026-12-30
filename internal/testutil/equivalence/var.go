package equivalence

// WritableArguments exercises write-back through each bytecode migration path.
func WritableArguments() []Case {
	const write = "procedure P(var n: Integer); begin n := 42; end; "
	return []Case{
		{Name: "local", Source: write + "var x := 1; P(x); PrintLn(x);", Output: "42\n"},
		{Name: "lambda", Source: "var P := lambda(var n: Integer) begin n := 42; end; var x := 1; P(x); PrintLn(x);", Output: "42\n"},
		{Name: "aliases", Source: "procedure P(var x, y: Integer); begin x := 20; y := x + 22; end; var n := 1; P(n,n); PrintLn(n);", Output: "42\n"},
		{Name: "index", Source: write + "var a: array of Integer := [1,2]; P(a[1]); PrintLn(a[1]);", Output: "42\n"},
		{Name: "import", Units: map[string]string{"U.pas": "unit U; interface procedure P(var n: Integer); implementation " + write + "end."}, Source: "uses U; var x := 1; P(x); PrintLn(x);", Output: "42\n"},
	}
}
