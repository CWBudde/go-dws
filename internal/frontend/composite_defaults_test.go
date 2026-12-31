package frontend

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func mismatchAt(line, column int) string {
	return fmt.Sprintf("Syntax Error: Parameter 0 (x) - default value at implementation does not match declaration or forward [line: %d, column: %d]", line, column)
}

func TestCompile_CompositeDefaults(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, decl, impl string
		mismatch                 bool
	}{
		{"static named", "type T = array[0..1] of Integer; const D:T = [1,2];", "D", "[1,1+1]", false},
		{"static order", "type T = array[0..1] of Integer;", "[1,2]", "[2,1]", true},
		{"empty array", "type T = array of Integer;", "[]", "[]", false},
		{"dynamic storage", "type T = array of Integer;", "[]", "[1]", false},
		{"dynamic alias", "type V = array of Integer; type T = V;", "[1]", "[2,3]", false},
		{"fixed zero storage", "type T=array[0..1] of Integer;", "[]", "[0,0]", false},
		{"fixed changed storage", "type T=array[0..1] of Integer;", "[]", "[0,1]", true},
		{"promoted", "type V = array[0..1] of Float; type T = V;", "[1,2]", "[1.0,2.0]", false},
		{"set range", "type E=(A,B,C); type T=set of E;", "[A..C]", "[C,A,B,A]", false},
		{"set hole", "type E=(A,B,C); type T=set of E;", "[A..C]", "[C,A]", true},
		{"named set", "type E=(A,B,C); type T=set of E; const D:T = [A..B];", "D", "[B,A]", false},
		{"empty set", "type E=(A,B,C); type T=set of E;", "[]", "[]", false},
		{"changed set", "type E=(A,B,C); type T=set of E;", "[]", "[A]", true},
		{"named record", "type T=record a,b:Integer;end; const D:T=(a:1;b:2);", "D", "(B:1+1;A:1)", false},
		{"zero field", "type T=record a,b:Integer;end;", "(a:1)", "(b:0;a:1)", false},
		{"enum field", "type E=(A,B); type T=record n:Integer; e:E;end;", "(n:1)", "(n:1;e:A)", false},
		{"first enum ordinal", "type E=(A=2,B=4); type T=record n:Integer; e:E;end;", "(n:1;e:A)", "(n:1)", false},
		{"changed enum field", "type E=(A=2,B=4); type T=record n:Integer; e:E;end;", "(n:1)", "(n:1;e:B)", true},
		{"new field", "type T=record a,b:Integer;end;", "(a:1)", "(a:1;b:2)", true},
		{"record alias", "type R=record s:String;end; type T=R;", "(s:'a')", "(S:'A')", true},
		{"array of records", "type P=record a:Integer;end;type T=array[0..1] of P;", "[(a:1),(a:2)]", "[(a:1),(a:3)]", true},
		{"record of arrays", "type V=array[0..1] of Integer;type T=record a:V;end;", "(a:[1,2])", "(a:[1,1+1])", false},
		{"changed nested", "type V=array[0..1] of Integer;type T=record a:V;end;", "(a:[1,2])", "(a:[1,3])", true},
		{"omitted array field", "type V=array[0..1] of Integer;type T=record n:Integer; a:V;end;", "(n:1)", "(n:1;a:[0,0])", false},
		{"empty array field", "type V=array[0..1] of Integer;type T=record n:Integer; a:V;end;", "(n:1;a:[])", "(n:1;a:[0,0])", false},
		{"changed empty array field", "type V=array[0..1] of Integer;type T=record n:Integer; a:V;end;", "(n:1;a:[])", "(n:1;a:[0,1])", true},
		{"changed array field", "type V=array[0..1] of Integer;type T=record n:Integer; a:V;end;", "(n:1)", "(n:1;a:[0,1])", true},
		{"cannot fold", "type T=array[0..1] of Integer;", "[1,StrToInt('bad')]", "[1,0]", true},
		{"neither folds", "type T=array[0..1] of Integer;", "[1,StrToInt('bad')]", "[1,StrToInt('worse')]", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			header := "procedure Pick(x: T = " + tc.impl + "); "
			src := tc.prefix + "\nprocedure Pick(x: T = " + tc.decl + "); forward;\n" + header + "begin end;"
			var want []string
			if tc.mismatch {
				want = []string{mismatchAt(3, len(header)+1)}
			}
			assertCallableDiagnostics(t, src, want...)
		})
	}
}

func TestCompile_DefaultClassConstants(t *testing.T) {
	assertCallableDiagnostics(t, `type A=class protected const N=7; end;
type B=class(A) end;
type C=class(B) procedure Pick(x:Integer=N); end;
procedure C.Pick(x:Integer=7); begin Print(x); end;`)
	assertCallableDiagnostics(t, `type A=class private const N=7; end;
type B=class(A) procedure Pick(x:Integer=N); begin Print(x); end; end;`,
		`Syntax Error: Member symbol "N" is not visible from this scope [line: 2, column: 42]`)
	const prefix = `type T=class const N=2; const D=N+5; procedure Pick(x:Integer=D); end;
procedure T.Pick(x:Integer=`
	assertCallableDiagnostics(t, prefix+"7); begin Print(x); end;")
	assertCallableDiagnostics(t, prefix+"2); begin Print(x); end;", mismatchAt(2, 30))
	for _, owner := range []string{"class", "record", "helper for Integer"} {
		src := "type T=" + owner + ` const D=StrToInt('bad'); procedure Pick(x:Integer=D); end;
procedure T.Pick(x:Integer=0); begin Print(x); end;`
		assertCallableDiagnostics(t, src, mismatchAt(2, 30))
	}
}

func TestCompile_DefaultImplementationSites(t *testing.T) {
	for _, tc := range []struct {
		name, decl, impl string
		mismatch         bool
	}{
		{"omit", " = [1,2]", "", false},
		{"repeat", " = [1,2]", " = [1,1+1]", false},
		{"add", "", " = [1,2]", true},
		{"replace", " = [1,2]", " = [1,3]", true},
	} {
		const prefix = "type Pair = array[0..1] of Integer;\n"
		dec := "procedure Pick(x: Pair" + tc.decl + ");"
		for _, owner := range []string{"forward", "class", "record i: Integer;", "helper for Integer", "unit"} {
			t.Run(owner+"/"+tc.name, func(t *testing.T) {
				header := "procedure T.Pick(x: Pair" + tc.impl + ");"
				var want []string
				if owner == "forward" || owner == "unit" {
					header = "procedure Pick(x: Pair" + tc.impl + ");"
				}
				line, column := 3, len(header)
				if owner == "forward" || owner == "unit" {
					column += 2
				}
				if owner == "unit" {
					line = 6
				}
				if tc.mismatch {
					want = []string{mismatchAt(line, column)}
				}
				body := header + " begin end;"
				switch owner {
				case "forward":
					assertCallableDiagnostics(t, prefix+dec+" forward;\n"+body, want...)
				case "unit":
					if tc.mismatch {
						want[0] = strings.TrimSuffix(want[0], "]") + ", file: U]"
					}
					dir := t.TempDir()
					unit := "unit U;\ninterface\n" + prefix + dec + "\nimplementation\n" + body + "\nend."
					if err := os.WriteFile(filepath.Join(dir, "U.pas"), []byte(unit), 0600); err != nil {
						t.Fatal(err)
					}
					for _, compat := range []bool{false, true} {
						res := CompileWithOptions("uses U;", Options{UnitSearchPaths: []string{dir}, DWScriptCompatibility: compat})
						if got := res.DiagnosticStrings(); !slices.Equal(got, want) || res.HasFatalDiagnostics() != tc.mismatch {
							t.Errorf("compatibility=%t: got %q want %q", compat, got, want)
						}
					}
				default:
					assertCallableDiagnostics(t, prefix+"type T = "+owner+" "+dec+" end;\n"+body, want...)
				}
			})
		}
	}
}
