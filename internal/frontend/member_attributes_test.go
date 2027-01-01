package frontend

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCompile_MemberAttributes(t *testing.T) {
	const prelude = `type
  MarkAttribute = class(TCustomAttribute)
    constructor Create(n: Integer); begin end;
  end;
`
	for _, tc := range []struct {
		name, source string
		want         []string
	}{
		{"type control", "[Mark(1)] T = class end;", nil},
		{"members", `T = class
   [Mark(1)][Mark(2)] Field: Integer;
   [Mark(3)] property Value: Integer read Field;
   [Mark(4)] procedure Run; begin end;
   [TCustomAttribute] class procedure Reset; static; begin end;
 end;`, nil},
		{"not an attribute", "T = class [TObject] F: Integer; end;", []string{`Syntax Error: Subclass of TCustomAttribute expected [line: 5, column: 12]`}},
		{"unsupported constant", "T = class [Mark(0)] const C = 1; F: Integer; end;", []string{`Syntax Error: Dangling attribute declaration [line: 5, column: 11]`}},
		{"unsupported visibility", "T = class [Mark(0)] published F: Integer; end;", []string{`Syntax Error: Dangling attribute declaration [line: 5, column: 11]`}},
	} {
		t.Run(tc.name, func(t *testing.T) { assertDiagnostics(t, prelude+tc.source, "", tc.want) })
	}
}

func TestCompile_UnitAttributeBindings(t *testing.T) {
	dir := t.TempDir()
	const source = `unit Tags;
interface
type MarkAttribute = class(TCustomAttribute)
  constructor Create(n: Integer); overload;
  constructor Create(s: String); overload;
end;
type [Mark(1)] TBox<T> = class
  [Mark(2)][Mark('tag')] Value: T;
  [Mark(3)] property Item: T read Value;
  [Mark(4)] procedure Clear; virtual; abstract;
end;
implementation
constructor MarkAttribute.Create(n: Integer); begin end;
constructor MarkAttribute.Create(s: String); begin end;
end.`
	if err := os.WriteFile(filepath.Join(dir, "Tags.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	r := CompileWithOptions(`uses Tags; var a: TBox<Integer>; var b: TBox<String>;`, Options{UnitSearchPaths: []string{dir}})
	if r.HasFatalDiagnostics() {
		t.Fatal(r.DiagnosticStrings())
	}
	unit, _ := r.UnitRegistry.GetUnit("Tags")
	var owners []types.Type
	var args []string
	seen := map[*ast.NewExpression]bool{}
	visit := func(node ast.Node) bool {
		c, ok := node.(*ast.ClassDecl)
		if !ok || len(c.Name.Attributes) == 0 {
			return true
		}
		owner := r.SemanticInfo.GetResolvedType(c)
		if owner == nil || slices.Contains(owners, owner) {
			t.Fatalf("missing or duplicate owner for %s", c.Name)
		}
		owners = append(owners, owner)
		args = append(args, checkedAttributeArgs(t, r.SemanticInfo, c, seen)...)
		return true
	}
	ast.Inspect(unit.Declaration, visit)
	ast.Inspect(r.Program, visit)
	if len(owners) != 2 || len(args) != 10 {
		t.Fatalf("owners %v, got %v", owners, args)
	}
	for i := 0; i < len(args); i += 5 {
		want := []string{owners[i/5].(*types.ClassType).Name + ":1:Integer", "Value:2:Integer", "Value:tag:String", "Item:3:Integer", "Clear:4:Integer"}
		if !slices.Equal(args[i:i+5], want) {
			t.Errorf("got %v, want %v", args[i:i+5], want)
		}
	}
}

func checkedAttributeArgs(t *testing.T, info *ast.SemanticInfo, c *ast.ClassDecl, seen map[*ast.NewExpression]bool) []string {
	t.Helper()
	var args []string
	for _, id := range []*ast.Identifier{c.Name, c.Fields[0].Name, c.Properties[0].Name, c.Methods[0].Name} {
		for _, a := range id.Attributes {
			expr := a.(*ast.NewExpression)
			if expr.ClassName.Value != "Mark" || seen[expr] {
				t.Fatalf("mutated or shared constructor at %v", expr.Pos())
			}
			seen[expr] = true
			class, ok := info.GetResolvedType(expr).(*types.ClassType)
			if !ok || class.Name != "MarkAttribute" {
				t.Fatalf("unbound constructor at %v", expr.Pos())
			}
			binding, ok := info.GetOverload(expr)
			if !ok || binding.Owner != class || binding.Method == nil || !binding.Method.IsConstructor {
				t.Fatalf("missing overload at %v", expr.Pos())
			}
			args = append(args, id.Value+":"+expr.Arguments[0].TokenLiteral()+":"+binding.Signature.Parameters[0].String())
		}
	}

	return args
}

func TestCompile_SharedFieldAttribute(t *testing.T) {
	// Multiple targets share one written constructor. Check it exactly once.
	assertDiagnostics(t, "type T = class [TObject] X, Y: Integer; end;", "", []string{
		`Syntax Error: Subclass of TCustomAttribute expected [line: 1, column: 17]`,
	})
}

func TestCompile_QualifiedAttribute(t *testing.T) {
	dir := t.TempDir()
	const unit = `unit Tags; interface type MarkAttribute=class(TCustomAttribute); implementation end.`
	if err := os.WriteFile(filepath.Join(dir, "Tags.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Tags.Mark()", "Tags.Mark", "Tags.MarkAttribute"} {
		r := CompileWithOptions("uses Tags; type ["+name+"] T = class ["+name+"] F: Integer; end;", Options{UnitSearchPaths: []string{dir}})
		if r.HasFatalDiagnostics() {
			t.Errorf("%s: %v", name, r.DiagnosticStrings())
		}
	}
}
