package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCompile_ConditionalNilBranches(t *testing.T) {
	const name = "ifthenelse_expression4"
	source := fixtureSource(t, name+".pas")
	assertDiagnostics(t, source, name+".pas", fixtureExpectation(t, name+".txt"))

	// ReadIfExpr retains the other branch's type even after reporting the error.
	result := Compile(source, name+".pas", semantic.HintsLevelPedantic)
	for i, want := range []string{"Integer", "String"} {
		decl := result.Program.Statements[i+1].(*ast.VarDeclStatement)
		if got := result.SemanticInfo.GetType(decl.Value); got == nil || got.Name != want {
			t.Errorf("conditional %d has type %v, want %s", i+1, got, want)
		}
	}
}

func TestCompile_ConditionalNilReferences(t *testing.T) {
	assertDiagnostics(t, `var b: Boolean;
var obj: TObject;
var a := if b then obj else nil;
var c := if b then nil else obj;
var cls: class of TObject;
var d := if b then nil else cls;
var e := if b then cls else nil;`, "references.pas", nil)
}
