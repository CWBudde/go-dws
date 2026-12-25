package semantic_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

func TestExternalPropertyReceiver_ImportedJSON(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "fixtures")
	for _, name := range []string{"varisarray", "varisclear", "varisnumeric", "varisstr2"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(root, "FunctionsVariant", name+".pas")
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			result := frontend.CompileWithOptions(strings.TrimPrefix(string(src), "\uFEFF"), frontend.Options{
				Filename: path, UnitSearchPaths: []string{filepath.Join(root, "BuildScripts")}, Defines: []string{"JS_CODEGEN"},
			})
			if result.HasFatalDiagnostics() {
				t.Fatal(result.DiagnosticStrings())
			}
			calls := 0
			ast.Inspect(result.Program, func(node ast.Node) bool {
				call, ok := node.(*ast.MethodCallExpression)
				if !ok || !ident.Equal(call.Method.Value, "Parse") {
					return true
				}
				calls++
				checkExternalParse(t, result.SemanticInfo, call)
				return true
			})
			if calls == 0 {
				t.Fatal("no Parse calls")
			}
		})
	}
}

func checkExternalParse(t *testing.T, info *ast.SemanticInfo, call *ast.MethodCallExpression) {
	t.Helper()
	id, ok := call.Object.(*ast.Identifier)
	if !ok {
		t.Fatalf("receiver %T", call.Object)
	}
	decl, bound := info.UnitRoutine(id)
	if info.IsJSONNamespace(id) || !bound || decl == nil || !decl.IsExternalProperty || decl.ExternalName != "JSON" {
		t.Errorf("missing lexical property binding for %s", id)
	}
	class, ok := info.GetResolvedType(id).(*types.ClassType)
	if !ok || class.Name != "JJSON" || !info.IsImplicitCall(id) {
		t.Errorf("missing property call metadata on %s", id)
	}
	sig, ok := info.GetResolvedType(call.Method).(*types.FunctionType)
	if !ok || len(sig.Parameters) != 1 || sig.Parameters[0] != types.STRING || sig.ReturnType != types.VARIANT {
		t.Errorf("missing checked method signature on %s", call)
	}
	if info.GetResolvedType(call) != types.VARIANT {
		t.Errorf("lost declared return type of %s", call)
	}
}

func TestExternalPropertyReceiver_Binding(t *testing.T) {
	const decl = `type Service=class external
 function Decode(s:String):Integer; external 'decode';
 function Fetch:Variant; external 'fetch';
 function Encode(s:String):String; overload; external 'encode';
 function Encode(i:Integer):String; overload; external 'encode';
 end;
 function Active:Service; external 'current' property;`
	for _, tc := range []struct{ name, source, diagnostic string }{
		{"external property", `var n:=Active.Decode('x'); var s:=Active.Encode(n);`, ""},
		{"external variant", `var v:=Active.Fetch().one[1].two;`, ""},
		{"ordinary variant", `var v:Variant; PrintLn(v.unknown);`, `There is no accessible member with name "unknown" for type Variant`},
		{"unknown member", `Active.NoSuchMethod(3);`, `There is no accessible member with name "NoSuchMethod" for type Service`},
		{"wrong arity", `Active.Decode();`, "More arguments expected"},
		{"shadow", `procedure P(Active:Integer); begin Active.Decode('x'); end;`, `There is no accessible member with name "Decode" for type Integer`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := frontend.CompileWithOptions(decl+tc.source, frontend.Options{Defines: []string{"JS_CODEGEN"}})
			if tc.diagnostic != "" {
				if !result.HasFatalDiagnostics() || !strings.Contains(strings.Join(result.DiagnosticStrings(), "\n"), tc.diagnostic) {
					t.Errorf("want %q, got %v", tc.diagnostic, result.DiagnosticStrings())
				}
				return
			}
			if result.HasFatalDiagnostics() {
				t.Fatal(result.DiagnosticStrings())
			}
			ast.Inspect(result.Program, func(node ast.Node) bool {
				call, ok := node.(*ast.MethodCallExpression)
				if !ok || !ident.Equal(call.Method.Value, "Encode") {
					return true
				}
				b, ok := result.SemanticInfo.GetOverload(call)
				if !ok || b.Signature == nil || len(b.Signature.Parameters) != 1 || b.Signature.Parameters[0] != types.INTEGER {
					t.Error("wrong overload selection")
				}
				return true
			})
		})
	}
}

func TestExternalPropertyReceiver_Profile(t *testing.T) {
	const source = `type Service=class external function ReadValue:Variant; external 'read'; end;
 function Active:Service; external 'current' property;`
	for _, tc := range []struct {
		name, source string
		defines      []string
	}{
		{"no JS profile", source + `PrintLn(Active.ReadValue().missing);`, nil},
		{"ordinary receiver", `type Local=class function ReadValue:Variant; begin Result:=1 end; end; var v:Local; PrintLn(v.ReadValue().missing);`, []string{"JS_CODEGEN"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result := frontend.CompileWithOptions(tc.source, frontend.Options{Defines: tc.defines})
			if !result.HasFatalDiagnostics() || !strings.Contains(strings.Join(result.DiagnosticStrings(), "\n"), "There is no accessible member") {
				t.Errorf("unexpected diagnostics %v", result.DiagnosticStrings())
			}
		})
	}
}

func TestExternalPropertyReceiver_OtherBindings(t *testing.T) {
	host := types.NewFunctionType([]types.Type{types.STRING}, types.INTEGER)
	host.Name = "Fetch"
	calls := map[*ast.Identifier]*types.FunctionType{}
	result := frontend.CompileWithOptions(`
 function Pick(x:Integer):Integer; overload; begin Result:=x end;
 function Pick(x:String):String; overload; begin Result:=x end;
 var v:=JSON.Parse('1');
 var w:=Fetch('1');
 var n:=Pick(1);
 `, frontend.Options{Defines: []string{"JS_CODEGEN"}, HostFunctions: map[string]*types.FunctionType{"fetch": host}, HostCalls: calls})
	if result.HasFatalDiagnostics() {
		t.Fatal(result.DiagnosticStrings())
	}
	var sawBuiltin, sawHost, sawOverload bool
	ast.Inspect(result.Program, func(node ast.Node) bool {
		switch call := node.(type) {
		case *ast.MethodCallExpression:
			sawBuiltin = result.SemanticInfo.GetResolvedType(call) == types.JSON_VARIANT && !result.SemanticInfo.IsImplicitCall(call.Object)
		case *ast.CallExpression:
			if id, ok := call.Function.(*ast.Identifier); ok {
				switch ident.Normalize(id.Value) {
				case "fetch":
					sawHost = calls[id] == host && result.SemanticInfo.GetResolvedType(call) == types.INTEGER
				case "pick":
					b, ok := result.SemanticInfo.GetOverload(call)
					sawOverload = ok && b.Signature != nil && b.Signature.ReturnType == types.INTEGER
				}
			}
		}
		return true
	})
	if !sawBuiltin || !sawHost || !sawOverload {
		t.Fatalf("JSON=%t host=%t overload=%t", sawBuiltin, sawHost, sawOverload)
	}
}
