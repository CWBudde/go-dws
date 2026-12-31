package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCompile_ConstructorSelection(t *testing.T) {
	const source = `type A=class
 constructor Create(N:Integer=7); overload;
end;
type B=class(A) end;
type C=class(B) end;
constructor A.Create(N:Integer); begin Print(N); end;
var m:class of C:=C;
C.Create; C.Create(); C.Create(8);
new C; new C(); new C(8);
m.Create; m.Create(); m.Create(8);
new m; new m(); new m(8);`
	for _, compat := range []bool{false, true} {
		res := CompileWithOptions(source, Options{DWScriptCompatibility: compat})
		if got := res.DiagnosticStrings(); len(got) != 0 {
			t.Fatalf("compat=%t: %q", compat, got)
		}
		var count int
		for _, stmt := range res.Program.Statements {
			value, ok := stmt.(*ast.ExpressionStatement)
			if !ok || value.Pos().Line < 8 {
				continue
			}
			b, bound := res.SemanticInfo.GetOverload(value.Expression)
			if !bound || !selectsOriginalConstructor(b) {
				t.Fatalf("wrong selection at %v: %+v", value.Pos(), b)
			}
			count++
		}
		if count != 12 {
			t.Fatalf("checked %d sites, want 12", count)
		}
	}
}

func selectsOriginalConstructor(b ast.OverloadBinding) bool {
	owner, _ := b.Owner.(*types.ClassType)
	return owner != nil && owner.Name == "A" && b.Method != nil && !b.Method.IsSynthesized &&
		b.Method.DeclaringClass == owner && b.Declaration != nil && b.Declaration.Pos().Line == 6 &&
		b.Signature != nil && len(b.Signature.DefaultValues) == 1 && b.Signature.DefaultValues[0] != nil
}

func TestCompile_ConstructorSelectionDiagnostics(t *testing.T) {
	const zero = "  constructor Create; overload; begin end;"
	const number = "  constructor Create(N:Integer=7); overload; begin end;"
	const str = "  constructor Create(s:String='s'); overload; begin end;"
	for _, pair := range [][2]string{{zero, number}, {number, zero}, {number, str}, {str, number}} {
		assertCallableDiagnostics(t, "type A=class\n"+pair[0]+"\n"+pair[1]+"\nend;",
			`Syntax Error: Overload of "Create" will be ambiguous with a previously declared version [line: 3, column: 3]`)
	}
	assertCallableDiagnostics(t, `type A=class constructor Create(N:Integer=7); overload; begin Print(N); end; end;
type B=class(A) constructor Create(x:String); begin Print(x); end; end;
type C=class(B) end;
C.Create(); new C; C.Create(8);
C.Create;
var x:=C.Create;`,
		"Syntax Error: More arguments expected [line: 4, column: 3]",
		"Syntax Error: More arguments expected [line: 4, column: 17]",
		`Syntax Error: Argument 0 expects type "String" instead of "Integer" [line: 4, column: 29]`,
		"Syntax Error: More arguments expected [line: 5, column: 3]",
		"Syntax Error: More arguments expected [line: 6, column: 10]")
	assertCallableDiagnostics(t, `type A=class constructor Build(x:Integer); overload; begin Print(x); end; end;
A.Build();`, `Syntax Error: There is no overloaded version of "Build" that can be called with these arguments [line: 2, column: 3]`)
}
