package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCompile_OverloadBindings(t *testing.T) {
	const pair = `function Pick(n: Integer): Integer; overload; begin Result := n end;
 function Pick(s: String): Integer; overload; begin Result := 0 end;`
	for _, tc := range []struct {
		name, source, owner string
	}{
		{"free", pair + " pIcK(2);", ""},
		{"local", "procedure Outer; begin " + pair + " Pick(2); end; Outer();", ""},
		{"forward", `function Pick(n: Integer): Integer; overload; forward;
 function Pick(s: String): Integer; overload; begin Result := Pick(2) end;
 function Pick(i: Integer): Integer; begin Result := i end;`, ""},
		{"record", "type R = record " + pair + " end; var v: R; v.Pick(2);", "R"},
		{"helper", "type H = helper for Integer " + pair + " end; var v: Integer; v.Pick(2);", "H"},
		{"class", `type T = class
 function Pick(n: Integer): Integer; overload; virtual;
 function Pick(s: String): Integer; overload;
 end;
 function T.Pick(n: Integer): Integer; begin Result := n end;
 function T.Pick(s: String): Integer; begin Result := 0 end;
 var v: T; v.Pick(2);`, "T"},
		{"inherited helper", "type H = helper for Integer " + pair + " end; type U = helper(H) for Integer procedure Run; begin inherited Pick(2) end; end;", "H"},
		{"class method", `type T = class
 class function Pick(n: Integer): Integer; overload; static; begin Result:=n end;
 class function Pick(s: String): Integer; overload; static; begin Result:=0 end;
 end; T.Pick(2);`, "T"},
		{"inherited constructor", `type T = class
 constructor Create(n: Integer); overload; begin end;
 constructor Create(s: String); overload; begin end;
 end; type U=class(T) end; var v:=new U(2);`, "T"},
		{"implicit Self", "type T = class " + pair + " procedure Run; begin Pick(2) end; end;", "T"},
		{"inherited", "type T = class " + pair + " end; type U = class(T) procedure Run; begin inherited Pick(2) end; end;", "T"},
		{"new", `type T = class
 constructor Create(n: Integer); overload; begin end;
 constructor Create(s: String); overload; begin end;
 end; var v := new T(2);`, "T"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Compile(tc.source, "Main.pas", semantic.HintsLevelDisabled)
			if res.HasFatalDiagnostics() {
				t.Fatal(res.DiagnosticStrings())
			}
			var count int
			ast.Inspect(res.Program, func(node ast.Node) bool {
				switch node.(type) {
				case *ast.CallExpression, *ast.MethodCallExpression, *ast.InheritedExpression, *ast.NewExpression:
				default:
					return true
				}
				b, ok := res.SemanticInfo.GetOverload(node)
				if !ok {
					return true
				}
				count++
				checkIntegerOverload(t, b, tc.owner)
				checkOverloadMethod(t, tc.name, b.Method)
				result := res.SemanticInfo.GetResolvedType(node)
				if _, construction := node.(*ast.NewExpression); result == nil || !construction && result != types.INTEGER {
					t.Errorf("lost result type of %v: %v", node, result)
				}
				return true
			})
			if count != 1 {
				t.Errorf("got %d overload bindings, want one", count)
			}
		})
	}
}

func TestCompile_OverloadClassReceiver(t *testing.T) {
	const prefix = `type A=class
 class procedure P(x:Integer); overload; begin end;
 procedure P; overload; begin end;
 `
	for _, tail := range []string{
		"end; A.P;",
		"end; A.P();",
		"end; var meta:=A; meta.P;",
		"class procedure Run; begin P end; end; A.Run();",
	} {
		r := Compile(prefix+tail, "Main.pas", semantic.HintsLevelDisabled)
		if !r.HasFatalDiagnostics() || !strings.Contains(strings.Join(r.DiagnosticStrings(), "\n"), "Class method or constructor expected") {
			t.Errorf("%s: expected instance receiver diagnostic, got %v", tail, r.DiagnosticStrings())
		}
	}
	for _, tail := range []string{"end; A.P(1);", "end; A.Create.P;", "procedure Run; begin P end; end; A.Create.Run;"} {
		r := Compile(prefix+tail, "Main.pas", semantic.HintsLevelDisabled)
		if r.HasFatalDiagnostics() {
			t.Errorf("%s: %v", tail, r.DiagnosticStrings())
		}
	}
}

func checkIntegerOverload(t *testing.T, b ast.OverloadBinding, owner string) {
	t.Helper()
	if b.Signature == nil || len(b.Signature.Parameters) != 1 || b.Signature.Parameters[0] != types.INTEGER || b.Builtin {
		t.Fatalf("wrong signature: %+v", b)
	}
	decl := b.Declaration
	if decl == nil || decl.Body == nil || len(decl.Parameters) != 1 || decl.Parameters[0].Name.Value == "s" {
		t.Fatalf("wrong implementation: %+v", b)
	}
	if got := overloadOwnerName(b.Owner); got != owner {
		t.Errorf("owner %q, want %q", got, owner)
	}
}

func checkOverloadMethod(t *testing.T, name string, method *types.MethodInfo) {
	t.Helper()
	switch name {
	case "class":
		if method == nil || !method.IsVirtual {
			t.Error("missing virtual slot declaration")
		}
	case "class method":
		if method == nil || !method.IsClassMethod || !method.IsStatic {
			t.Error("missing static class method")
		}
	case "new", "inherited constructor":
		if method == nil || !method.IsConstructor {
			t.Error("missing constructor")
		}
	}
}

func overloadOwnerName(owner types.Type) string {
	switch o := owner.(type) {
	case *types.RecordType:
		return o.Name
	case *types.HelperType:
		return o.Name
	case *types.ClassType:
		return o.Name
	}
	return ""
}

func TestCompile_OverloadUnit(t *testing.T) {
	dir := t.TempDir()
	const source = `unit Numbers; interface
 function Pick(n: Integer): Integer; overload;
 function Pick(s: String): Integer; overload;
 implementation
 function Pick(n: Integer): Integer; begin Result := n end;
 function Pick(s: String): Integer; begin Result := Pick(3) end;
 end.`
	if err := os.WriteFile(filepath.Join(dir, "Numbers.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	res := Compile("uses Numbers; Numbers.Pick('x');", filepath.Join(dir, "Main.pas"), semantic.HintsLevelDisabled)
	if res.HasFatalDiagnostics() {
		t.Fatal(res.DiagnosticStrings())
	}
	var checked bool
	ast.Inspect(res.Program, func(node ast.Node) bool {
		call, ok := node.(*ast.MethodCallExpression)
		if !ok {
			return true
		}
		b, bound := res.SemanticInfo.GetOverload(call)
		body, lexical := res.SemanticInfo.UnitRoutine(call.Method)
		if !bound || !lexical || body == nil || b.Declaration != body || b.Signature.Parameters[0] != types.STRING {
			t.Fatalf("unit target %+v, want %p", b, body)
		}
		ast.Inspect(body, func(child ast.Node) bool {
			if inner, ok := child.(*ast.CallExpression); ok {
				picked, bound := res.SemanticInfo.GetOverload(inner)
				if !bound || picked.Signature.Parameters[0] != types.INTEGER || picked.Declaration == nil || picked.Declaration.Body == nil {
					t.Fatalf("unit body target %+v", picked)
				}
				checked = true
			}
			return true
		})
		return false
	})
	if !checked {
		t.Fatal("missing nested unit call")
	}
}

func TestCompile_OverloadBuiltin(t *testing.T) {
	res := Compile(`function IntToStr(v: Variant): String; overload; begin Result := 'x' end;
 IntToStr(1); IntToStr('abc');`, "Main.pas", semantic.HintsLevelDisabled)
	if res.HasFatalDiagnostics() {
		t.Fatal(res.DiagnosticStrings())
	}
	var sites []*ast.CallExpression
	ast.Inspect(res.Program, func(node ast.Node) bool {
		if call, ok := node.(*ast.CallExpression); ok {
			sites = append(sites, call)
		}
		return true
	})
	if len(sites) != 2 {
		t.Fatalf("got %d calls", len(sites))
	}
	for i, call := range sites {
		b, ok := res.SemanticInfo.GetOverload(call)
		callee, found := res.SemanticInfo.GetOverload(call.Function)
		if !ok || !found || b != callee || b.Builtin != (i == 0) || (b.Declaration == nil) != b.Builtin {
			t.Errorf("%v: %+v", call, b)
		}
	}
	res.SemanticInfo.Clear()
	if _, ok := res.SemanticInfo.GetOverload(sites[0]); ok {
		t.Fatal("Clear retained overloads")
	}
}

func TestCompile_ImplicitOverloadBindings(t *testing.T) {
	const pair = `function Pick(n: Integer): Integer; overload; begin Result := n end;
 function Pick(s: String = 'default'): Integer; overload; begin Result := 0 end;`
	for _, tc := range []struct{ name, source string }{
		{"bare", pair + " Pick;"},
		{"bare method", "type T = class " + pair + " end; var v: T; v.Pick;"},
		{"bare helper", "type H = helper for Integer " + pair + " end; var v: Integer; v.Pick;"},
		{"bare record on implicit Self", "type R = record " + pair + " procedure Run; begin Pick; end; end;"},
		{"bare member on implicit Self", "type T = class " + pair + " procedure Run; begin Pick; end; end;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := Compile(tc.source, "Main.pas", semantic.HintsLevelDisabled)
			if res.HasFatalDiagnostics() {
				t.Fatal(res.DiagnosticStrings())
			}
			var count int
			ast.Inspect(res.Program, func(node ast.Node) bool {
				stmt, ok := node.(*ast.ExpressionStatement)
				if !ok {
					return true
				}
				b, bound := res.SemanticInfo.GetOverload(stmt.Expression)
				if !bound || b.Signature.Parameters[0] != types.STRING || b.Declaration == nil || res.SemanticInfo.GetResolvedType(stmt.Expression) != types.INTEGER {
					t.Errorf("%v: wrong binding %+v or result %v", stmt, b, res.SemanticInfo.GetResolvedType(stmt.Expression))
				}
				count++
				return false
			})
			if count != 1 {
				t.Errorf("got %d statements", count)
			}
		})
	}
}

func compileOverloadFixture(t *testing.T, category, name string) *Result {
	t.Helper()
	path := filepath.Join("..", "..", "testdata", "fixtures", category, name+".pas")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	res := Compile(string(src), path, semantic.HintsLevelDisabled)
	if res.HasFatalDiagnostics() {
		t.Fatal(res.DiagnosticStrings())
	}
	return res
}

func TestCompile_HelperOperatorBindings(t *testing.T) {
	res := compileOverloadFixture(t, "HelpersPass", "helper_as_overload")
	var operators, uses int
	var selected [2]*ast.FunctionDecl
	ast.Inspect(res.Program, func(node ast.Node) bool {
		var index int
		switch op := node.(type) {
		case *ast.OperatorDecl:
			if op.BindingOverload != 0 {
				t.Error("checking mutated the operator declaration")
			}
			index = operators
			operators++
		case *ast.BinaryExpression:
			if _, ok := op.Left.(*ast.Identifier); !ok {
				return true
			}
			index = uses
			uses++
		default:
			return true
		}
		b, ok := res.SemanticInfo.GetOverload(node)
		if !ok || b.Declaration == nil || b.Signature == nil || overloadOwnerName(b.Owner) != "TVec2Helper" || b.HelperIndex != index {
			t.Fatalf("wrong helper binding for %v: %+v", node, b)
		}
		if _, decl := node.(*ast.OperatorDecl); decl {
			selected[index] = b.Declaration
		} else if b.Declaration != selected[index] {
			t.Fatalf("operator %v lost source identity", node)
		}
		return true
	})
	if operators != 2 || uses != 2 {
		t.Errorf("got %d operators, %d uses", operators, uses)
	}
}

func TestCompile_OverloadMetaclass(t *testing.T) {
	res := compileOverloadFixture(t, "OverloadsPass", "overload_on_metaclass")
	count := 0
	ast.Inspect(res.Program, func(node ast.Node) bool {
		if member, ok := node.(*ast.MemberAccessExpression); ok && member.Member.Value == "ClassName" {
			if b, bound := res.SemanticInfo.GetOverload(member); bound && !b.Builtin {
				t.Errorf("metaclass bound to instance method %+v", b)
			}
			count++
		}
		return true
	})
	if count != 3 {
		t.Fatalf("checked %d ClassName reads", count)
	}
}

func TestCompile_OverloadStaticRecord(t *testing.T) {
	res := compileOverloadFixture(t, "SimpleScripts", "record_method_static")
	count := 0
	ast.Inspect(res.Program, func(node ast.Node) bool {
		switch node.(type) {
		case *ast.CallExpression, *ast.MethodCallExpression:
		default:
			return true
		}
		b, bound := res.SemanticInfo.GetOverload(node)
		if !bound {
			return true
		}
		if b.Method == nil || !b.Method.IsClassMethod || b.Declaration == nil || b.Declaration.Body == nil {
			t.Fatalf("%v: missing class method %+v", node, b)
		}
		params := b.Signature.ConstParams
		if len(params) != 2 || !params[0] || params[1] != b.Declaration.Parameters[1].IsConst {
			t.Fatalf("%v: wrong const parameters %v", node, params)
		}
		count++
		return true
	})
	if count != 2 {
		t.Fatalf("checked %d Sum calls", count)
	}
}
