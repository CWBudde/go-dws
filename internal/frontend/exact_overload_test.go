package frontend

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestCompile_ExactOverloadForward(t *testing.T) {
	const (
		pending  = `Syntax Error: The function "P" was forward declared but not implemented [line: 1, column: 11]`
		missing  = `Syntax Error: Overloaded procedure "P" must be marked with the "overload" directive [line: 2, column: 1]`
		conflict = `Syntax Error: Overload of "P" will be ambiguous with a previously declared version [line: 2, column: 1]`
		header   = "procedure P(x: Integer=1); overload; forward;\n"
	)
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"exact", "procedure P(x: Integer=1); begin end;", nil},
		{"folded", "procedure P(x: Integer=2-1); overload; begin end;", nil},
		{"omission", "procedure P(x: Integer); begin end;", nil},
		{"name", "procedure P(y: Integer); begin end;", []string{missing, pending}},
		{"different default", "procedure P(x: Integer=2); begin end;", []string{missing, pending}},
		{"different type", "procedure P(x: Float); begin end;", []string{missing, pending}},
		{"strict", "procedure P(x: type Integer); begin end;", []string{missing, pending}},
		{"var", "procedure P(var x: Integer); begin end;", []string{missing, pending}},
		{"const", "procedure P(const x: Integer); begin end;", []string{missing, pending}},
		{"lazy", "procedure P(lazy x: Integer); begin end;", []string{missing, pending}},
		{"kind", "function P(x: Integer): Integer; begin Result:=x; end;", []string{missing, pending}},
		{"different name marked", "procedure P(y: Integer); overload; begin end;", []string{conflict, pending}},
		{"different default marked", "procedure P(x:Integer=9); overload; begin end;", []string{conflict, pending}},
		{"different mode marked", "procedure P(var x:Integer); overload; begin end;", []string{conflict, pending}},
		{"new marked overload", "procedure P(x:Float); overload; begin end;", []string{pending}},
		{"scope", "procedure Outer; begin procedure P(x:Integer); begin end; P(1); end; Outer;", []string{pending}},
	} {
		t.Run(tc.name, func(t *testing.T) { assertCallableDiagnostics(t, header+tc.body, tc.want...) })
	}
	assertCallableDiagnostics(t, `function P(x: Integer): Integer; overload; forward;
function P(x: Integer): String; overload; begin Result:='s'; end;`, conflict,
		`Syntax Error: The function "P" was forward declared but not implemented [line: 1, column: 10]`)
	assertCallableDiagnostics(t, `type A = array [0..1] of Integer;
procedure P(x:A=[1,2]); overload; forward;
procedure P(x:A=[1,3]); begin end;`,
		`Syntax Error: Overloaded procedure "P" must be marked with the "overload" directive [line: 3, column: 1]`,
		`Syntax Error: The function "P" was forward declared but not implemented [line: 2, column: 11]`)
}

func TestCompile_ExactOverloadUnit(t *testing.T) {
	const missing = `Syntax Error: Overloaded procedure "P" must be marked with the "overload" directive [line: 6, column: 1, file: U]`
	const conflict = `Syntax Error: Overload of "P" will be ambiguous with a previously declared version [line: 6, column: 1, file: U]`
	const pending = `Syntax Error: The function "P" was forward declared but not implemented [line: 3, column: 11, file: U]`
	for _, tc := range []struct {
		header, tail string
		want         []string
	}{
		{"x:Integer", "", nil},
		{"x:Integer=1+1", "", nil},
		{"y:Integer", "", []string{missing, pending}},
		{"x:Integer=3", "", []string{missing, pending}},
		{"var x:Integer", "", []string{missing, pending}},
		{"x:type Integer", "", []string{missing, pending}},
		{"x:String", "", []string{missing, pending}},
		{"x:Integer=3", "overload;", []string{conflict, pending}},
		{"x:Boolean", "overload;", []string{pending}},
	} {
		t.Run(tc.header+tc.tail, func(t *testing.T) {
			dir := t.TempDir()
			src := `unit U;
interface
procedure P(x:Integer=2); overload;
procedure P(s:String); overload;
implementation
procedure P(` + tc.header + `); ` + tc.tail + ` begin end;
procedure P(s:String); begin Print(s); end;
end.`
			if err := os.WriteFile(filepath.Join(dir, "U.pas"), []byte(src), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, compat := range []bool{false, true} {
				res := CompileWithOptions("uses U;", Options{UnitSearchPaths: []string{dir}, DWScriptCompatibility: compat, HintsLevel: semantic.HintsLevelPedantic})
				if got := res.DiagnosticStrings(); !slices.Equal(got, tc.want) {
					t.Errorf("compat=%t: got %q want %q", compat, got, tc.want)
				}
			}
		})
	}
}

func TestCompile_ExactOverloadKeepsSiblings(t *testing.T) {
	const prefix = `procedure P(x: Integer=1); overload; forward;
procedure P(x: String); overload; forward;
procedure P(y: Integer); begin end;
procedure P(x: String); begin Print(x); end;
`
	for _, tc := range []struct {
		name, tail string
		pending    bool
	}{
		{"rejected", "", true},
		{"later match", "procedure P(x: Integer); begin Print(x); end;", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := []string{`Syntax Error: Overloaded procedure "P" must be marked with the "overload" directive [line: 3, column: 1]`}
			if tc.pending {
				want = append(want, `Syntax Error: The function "P" was forward declared but not implemented [line: 1, column: 11]`)
			}
			for _, compat := range []bool{false, true} {
				res := CompileWithOptions(prefix+tc.tail, Options{DWScriptCompatibility: compat, HintsLevel: semantic.HintsLevelPedantic})
				if got := res.DiagnosticStrings(); !slices.Equal(got, want) {
					t.Fatalf("compat=%t: got %q want %q", compat, got, want)
				}
				set := res.Analyzer.GetSymbolTable().GetOverloadSet("P")
				if len(set) != 2 || set[0].IsForward != tc.pending || set[1].IsForward || set[1].Type.(*types.FunctionType).Parameters[0] != types.STRING {
					t.Fatalf("forward state: %+v", set)
				}
				if res.SemanticInfo.GetResolvedType(res.Program.Statements[2].(*ast.FunctionDecl)) != nil {
					t.Fatal("mismatch acquired a binding")
				}
			}
		})
	}
}

func TestCompile_ExactOverloadMethod(t *testing.T) {
	for _, owner := range []string{"class", "record field:Integer;", "helper for Integer"} {
		t.Run(owner, func(t *testing.T) {
			const mismatch = `Syntax Error: There is no overloaded version of "Pick" declared with these arguments [line: 5, column: 13]`
			const missing = `Syntax Error: Method "Pick" of class "T" not implemented [line: 2, column: 12]`
			const other = `Syntax Error: Method "Pick" of class "T" not implemented [line: 3, column: 12]`
			prefix := "type T=" + owner + `
 procedure Pick(x:Integer=2); overload;
 procedure Pick(s:String); overload;
end;
`
			good := "procedure T.Pick(x:Integer); begin end;\n"
			sibling := "procedure T.Pick(s:String); begin end;\n"
			assertCallableDiagnostics(t, prefix+sibling+good)
			assertCallableDiagnostics(t, prefix+"procedure T.Pick(x:Integer=1+1); begin end;\n"+sibling)
			for _, body := range []string{"y:Integer", "x:Integer=3", "x:type Integer", "var x:Integer"} {
				bad := "procedure T.Pick(" + body + "); begin end;\n"
				assertCallableDiagnostics(t, prefix+bad, mismatch, missing, other)
				assertCallableDiagnostics(t, prefix+bad+sibling, mismatch, missing)
				assertCallableDiagnostics(t, prefix+bad+sibling+good, mismatch)
			}
		})
	}
}

func TestCompile_OverloadReference(t *testing.T) {
	const prefix = `type F=function(n:Float):String;
function Pick(x:Integer): Integer; overload; begin Result:=1; end;
function Pick(x:Float): String; overload; begin Result:='f'; end;
`
	for _, ref := range []string{"Pick", "@Pick", "(Pick)", "(@Pick)"} {
		t.Run(ref, func(t *testing.T) {
			for _, compat := range []bool{false, true} {
				res := CompileWithOptions(prefix+"var p:F:="+ref+"; Print(p(1)); Print(Pick(1));", Options{DWScriptCompatibility: compat})
				if got := res.DiagnosticStrings(); len(got) != 0 {
					t.Fatal(got)
				}
				var uses []*ast.FunctionDecl
				ast.Inspect(res.Program, func(node ast.Node) bool {
					if id, ok := node.(*ast.Identifier); ok && id.Value == "Pick" && id.Pos().Line == 4 {
						b, ok := res.SemanticInfo.GetOverload(id)
						if !ok || b.Signature == nil || b.Declaration == nil {
							t.Fatalf("missing binding at %v", id.Pos())
						}
						uses = append(uses, b.Declaration)
					}
					return true
				})
				if len(uses) != 2 || uses[0].Pos().Line != 3 || uses[1].Pos().Line != 2 {
					t.Fatalf("reference/call targets: %v", uses)
				}
			}
		})
	}
	assertCallableDiagnostics(t, prefix+"var s:String:=Pick(1);", `Syntax Error: Cannot assign Integer to String variable 's' [line: 4, column: 1]`)
}
