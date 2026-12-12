package semantic

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/parser"
	"github.com/cwbudde/go-dws/pkg/ast"
)

// The indexed compatibility probe must not add a receiver analysis when the
// member turns out to be an ordinary method. The interface-property probe also
// hands its analyzed receiver to the fallback, retaining one diagnostic per read.
func TestIndexedCompatibilityReceiverAnalyzedOnce(t *testing.T) {
	const prefix = "type TInner = class function Items: array of Integer; begin Result := [1]; end; end;\ntype TOuter = class FInner: TInner; property Inner: TInner read FInner; deprecated 'old'; end;\nvar Obj := new TOuter;\n"
	tests := []struct{ name, body, want string }{
		{"deprecated receiver", "var A := Obj.Inner.Items()[0];", `Warning: "Inner" has been deprecated: old [line: 4, column: 14]`},
		{"unknown receiver", "var A := Obj.Missing.Items()[0];", `There is no accessible member with name "Missing" for type TOuter at 4:14`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			analyzer, _ := analyzeSource(t, prefix+tt.body)
			errs := analyzer.Errors()
			if len(errs) != 1 || errs[0] != tt.want {
				t.Fatalf("receiver diagnostics = %q, want [%q]", errs, tt.want)
			}
		})
	}
}

func TestPropertyReadBindings(t *testing.T) {
	const source = `
type TBase = class
 Field: Integer;
 function Get(I, J: Integer): Integer; begin Result := I + J; end;
 property Value: Integer read Field reintroduce;
 property Pair[I, J: Integer]: Integer read Get reintroduce;
end;
type TChild = class(TBase)
 function Sum: Integer;
end;
function TChild.Sum: Integer;
begin
 Result := Self.Value() + Value() + inherited Value
         + Self.Pair()[1,2] + Pair()[1,2] + inherited Pair[1,2];
end;`
	p := parser.New(lexer.New(source))
	program := p.ParseProgram()
	if len(p.Errors()) > 0 {
		t.Fatal(p.Errors())
	}
	a := NewAnalyzer()
	if err := a.Analyze(program); err != nil {
		t.Fatal(a.Errors())
	}
	seen := make(map[ast.Expression]bool)
	modes := make(map[ast.PropertyReadMode]int)
	ast.Inspect(program, func(n ast.Node) bool {
		expr, ok := n.(ast.Expression)
		if !ok || seen[expr] {
			return true
		}
		b := a.GetSemanticInfo().PropertyRead(expr)
		if b == nil {
			return true
		}
		seen[expr] = true
		if b.Owner != "TBase" || b.Property == nil || b.Read.Member.Value != b.Property.Name || b.Read.Object == nil {
			t.Fatalf("incomplete binding for %T: %+v", expr, b)
		}
		root := checkPropertyReadIndices(t, expr, b)
		checkPropertyReadReceiver(t, root, b)
		modes[b.Mode]++
		return true
	})
	if len(modes) != 3 || len(seen) != 6 {
		t.Fatalf("bound reads by mode: %v", modes)
	}
}

func checkPropertyReadIndices(t *testing.T, expr ast.Expression, b *ast.PropertyReadBinding) ast.Expression {
	t.Helper()
	root := expr
	if outer, ok := expr.(*ast.IndexExpression); ok {
		inner, ok := outer.Left.(*ast.IndexExpression)
		if !ok || len(b.Indices) != 2 || b.Indices[0] != inner.Index || b.Indices[1] != outer.Index {
			t.Fatal("lost original index order")
		}
		root = inner.Left
	} else if len(b.Indices) != 0 {
		t.Fatal("unexpected scalar indices")
	}

	return root
}

func checkPropertyReadReceiver(t *testing.T, root ast.Expression, b *ast.PropertyReadBinding) {
	t.Helper()
	switch call := root.(type) {
	case *ast.MethodCallExpression:
		if b.Mode != ast.PropertyReadExplicit || b.Read.Object != call.Object {
			t.Fatal("lost explicit receiver")
		}
	case *ast.InheritedExpression:
		if b.Mode != ast.PropertyReadInherited {
			t.Fatal("lost inherited dispatch")
		}
	case *ast.CallExpression:
		if b.Mode != ast.PropertyReadImplicit {
			t.Fatal("lost implicit dispatch")
		}
	default:
		t.Fatalf("unexpected binding on %T", root)
	}
}
