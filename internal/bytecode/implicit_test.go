package bytecode_test

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

// Exercise each formerly ambiguous bare call and its non-call controls.
// Explicitly execute nested callers so dropped calls cannot pass silently.
func TestVMParityRoutineStatements(t *testing.T) {
	const q = "procedure Q; begin PrintLn(42); end;\n"
	const class = "type T = class x: Integer; procedure Q; begin PrintLn(42); end; end;\nvar o := new T;\n"
	const fn = "var f := lambda begin PrintLn(42); end;\n"
	const helper = "type H = helper for Integer procedure Q; end;\nprocedure H.Q; begin PrintLn(42); end;\nvar i := 3;\n"
	checkVMParity(t, []equivalence.Case{
		{Name: "grouped bare", Source: q + "((q));", Output: "42\n"},
		{Name: "bare in routine", Source: q + "procedure P; begin Q; end; P();", Output: "42\n"},
		{Name: "grouped bare recursion", Source: q + "var n:=1; procedure P; begin PrintLn(n); if n=1 then begin n:=42; ((p)); end; end; P();", Output: "1\n42\n"},
		{Name: "index collision", Source: q + "procedure P; begin PrintLn(3); q(); end; P();", Output: "3\n42\n"},
		{Name: "lambda", Source: q + "var f := lambda begin Q(); end; f();", Output: "42\n"},
		{Name: "routine reference", Source: q + "var f:=@Q; f();", Output: "42\n"},
		{Name: "shadowed indirect", Source: q + "procedure P; begin var q := lambda begin PrintLn(7); end; Q(); end; P();", Output: "7\n"},
		{Name: "captured shadow", Source: q + "procedure P(q: Integer); begin var f := lambda begin Q; PrintLn(Q); end; f(); end; P(7);", Output: "7\n"},
		{Name: "builtin", Source: "PrintLn;", Output: "\n"},
		{Name: "builtin in routine", Source: "procedure P; begin Randomize; end; P(); PrintLn(1);", Output: "1\n"},
		{Name: "method", Source: class + "(o.Q);", Output: "42\n"},
		{Name: "routine variable", Source: fn + "f;", Output: "42\n"},
		{Name: "local routine variable", Source: "procedure P; begin " + fn + "f; end; P();", Output: "42\n"},
		{Name: "field", Source: class + "o.x; PrintLn(o.x);", Output: "0\n"},
		{Name: "primitive helper", Source: helper + "i.Q;", Output: "42\n"},
		{Name: "exception object", Source: "try PrintLn(1); except ExceptObject; end;", Output: "1\n"},
		{Name: "shadowed builtin", Source: "procedure P(PrintLn: Integer); begin PrintLn; end; P(1); PrintLn(7);", Output: "7\n"},
	})
}
