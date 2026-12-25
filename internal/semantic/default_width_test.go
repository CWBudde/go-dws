package semantic

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestIntegerDefaultWidth_ForwardSnapshot(t *testing.T) {
	program := parseProgram(t, `const Wide = 9007199254740992 + 1;
procedure P(X: Integer = Wide); forward;
procedure P(X: Integer); begin end;`)
	a := NewAnalyzer()
	if err := a.Analyze(program); err != nil {
		t.Fatal(err)
	}
	impl := program.Statements[2].(*ast.FunctionDecl)
	signature, ok := a.GetSemanticInfo().GetResolvedType(impl).(*types.FunctionType)
	if !ok || len(signature.DefaultValues) != 1 {
		t.Fatalf("missing bound default in %v", signature)
	}
	lit, ok := signature.DefaultValues[0].(*ast.IntegerLiteral)
	if !ok || lit.Value != 9007199254740993 || lit.TokenLiteral() != "9007199254740993" {
		t.Fatalf("bound default: %#v", signature.DefaultValues[0])
	}
}

func TestIntegerDefaultWidth_ForwardComparison(t *testing.T) {
	const header = `const Wide = 9007199254740992 + 1;
procedure P(X: Integer = Wide); forward;
procedure P(X: Integer = `
	const body = "); begin end;"
	expectNoErrors(t, header+"9007199254740993"+body)
	// These would match Wide if narrowed to 32 bits or rounded to a Float.
	for _, value := range []string{"1", "9007199254740992"} {
		t.Run(value, func(t *testing.T) {
			expectError(t, header+value+body, "default value at implementation does not match declaration or forward")
		})
	}
}

func TestIntegerDefaultWidth_Property(t *testing.T) {
	a, err := analyzeSource(t, `const Wide = 9007199254740992 + 1;
type TTest = class
 function GetItem(i: Integer): Integer; begin Result := i; end;
 property Item: Integer index Wide read GetItem default -Wide;
end;`)
	if err != nil {
		t.Fatal(err)
	}
	prop := a.GetClasses()["ttest"].Properties["Item"]
	if prop == nil || !prop.HasIndexValue || !prop.HasDefaultValue {
		t.Fatalf("missing property metadata: %+v", prop)
	}
	if prop.IndexValue != int64(9007199254740993) || prop.DefaultValue != int64(-9007199254740993) {
		t.Fatalf("index %T(%v), default %T(%v)", prop.IndexValue, prop.IndexValue, prop.DefaultValue, prop.DefaultValue)
	}
}

func TestIntegerDefaultWidth_LegacyScalar(t *testing.T) {
	a := NewAnalyzer()
	for _, value := range []any{int(5), int64(5)} {
		if got, ok := a.scalarParameterDefault(value, types.INTEGER); !ok || got != int64(5) {
			t.Errorf("Integer default from %T: %T(%v), known %v", value, got, got, ok)
		}
		if got, ok := a.scalarParameterDefault(value, types.FLOAT); !ok || got != float64(5) {
			t.Errorf("Float default from %T: %T(%v), known %v", value, got, got, ok)
		}
	}
}
