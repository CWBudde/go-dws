package bytecode

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestRegisterUnwind(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"registry stack", `procedure Inner; begin PrintLn(GetStackTrace()); end; procedure Outer; begin Inner; end; Outer; PrintLn(Length(GetStackTrace()));`,
			"Inner [line: 1, column: 78]\nOuter [line: 1, column: 90]\n0\n"},
		{"fault stack", `procedure P; begin try PrintLn(5 div 0) except on e:Exception do begin PrintLn(e.Message); PrintLn(e.StackTrace) end end; end; P;`,
			"Division by zero in P [line: 1, column: 34]\n [line: 1, column: 128]\n"},
		{"typed rethrow", `type EParent=class(Exception) end;
type EChild=class(EParent) end;
type ESibling=class(EParent) end;
try
 try raise new EChild('x') except
  on s:ESibling do PrintLn('wrong');
  on e:EParent do begin PrintLn(e.ClassName); raise end;
 end
except
 on e:EParent do PrintLn(e.Message);
 on e:Exception do PrintLn('wrong');
end;`, "EChild\nx\n"},
		{"nested", `procedure Early;
 begin try raise Exception.Create('early') except PrintLn(ExceptObject.Message); Exit end end;
 try raise Exception.Create('outer') except
   Early; PrintLn(ExceptObject.Message);
   try try raise Exception.Create('inner') except raise Exception.Create('new') end;
   except PrintLn(ExceptObject.Message) end; PrintLn(ExceptObject.Message)
 end; PrintLn(ExceptObject=nil);`, "early\nouter\nnew\nouter\nTrue\n"},
		{"finally", `function F:Integer; begin try Exit(41) finally Inc(Result); end; end; PrintLn(F());
 for var i:=1 to 5 do try if i=2 then continue; if i=4 then break; PrintLn(i); finally PrintLn(10+i); end;`, "42\n1\n11\n12\n3\n13\n14\n"},
		{"callers", `procedure Inner;
begin
 PrintLn(CurrentStackTrace);
end;
procedure Outer;
begin
 Inner;
end;
Outer;`, "Inner [line: 3, column: 10]\nOuter [line: 7, column: 2]\n [line: 9, column: 1]\n"},
		{"rethrow keeps trace", `procedure Inner;
begin
 raise Exception.Create('boom');
end;
procedure Outer;
begin
 try Inner except raise end;
end;
try Outer except on e:Exception do PrintLn(e.StackTrace) end;`,
			"Inner [line: 3, column: 18]\nOuter [line: 7, column: 6]\n [line: 9, column: 5]\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkOutput(t, compileSource(t, tc.src), tc.want) })
	}
}

func compileUnits(t testing.TB, src string, files map[string]string) *Program {
	t.Helper()
	dir := t.TempDir()
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	result := frontend.Compile(src, filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	if result.HasFatalDiagnostics() || !result.SemanticSuccessful {
		t.Fatalf("frontend: %v", result.Diagnostics)
	}
	m, err := lower.Lower(result)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Compile(m)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRegisterUnits(t *testing.T) {
	const owner = `type Owner=class destructor Destroy; override; begin Print('d') end; end; var o:=new Owner; `
	files := map[string]string{
		"Base": `unit Base; interface implementation initialization var n:=4; Inc(n); Print('b'); finalization Print(n); end.`,
		"Leaf": `unit Leaf; interface uses Base; procedure Fail; implementation
procedure Fail;
begin
 raise Exception.Create('boom')
end;
initialization Print('l');
finalization Print('L'); end.`,
		"BadInit":    `unit BadInit; interface uses Leaf; implementation initialization Print('i'); Print(1 div 0); finalization Print('x'); end.`,
		"BadFinal":   `unit BadFinal; interface uses Leaf; implementation finalization Print('f'); Print(1 div 0); end.`,
		"Owned":      "unit Owned; interface implementation " + owner + "finalization Print('F'); end.",
		"OwnedDecl":  "unit OwnedDecl; interface implementation " + owner + "var n:=1 div 0; finalization Print('x'); end.",
		"OwnedInit":  "unit OwnedInit; interface uses Owned; implementation " + owner + "initialization Print('i'); Print(1 div 0); finalization Print('x'); end.",
		"OwnedFinal": "unit OwnedFinal; interface uses Owned; implementation " + owner + "finalization Print('f'); Print(1 div 0); end.",
	}
	for _, tc := range []struct{ name, src, out, fault string }{
		{"normal", `uses Leaf; Print('m');`, "blmL5", ""},
		{"early", `uses Leaf; try Print('m'); Exit; finally Print('q'); end;`, "blmqL5", ""},
		{"failing body", `uses Leaf; Print('m'); Print(1 div 0);`, "blmL5", "Division by zero"},
		{"failing init", `uses BadInit; Print('m');`, "bliL5", "Division by zero"},
		{"failing final", `uses BadFinal; Print('m');`, "blmfL5", "Division by zero"},
		{"owned failing declaration", `uses OwnedDecl; Print('m');`, "d", "Division by zero"},
		{"owned failing init", `uses OwnedInit; Print('m');`, "iFdd", "Division by zero"},
		{"owned failing final", `uses OwnedFinal; Print('m');`, "mfFdd", "Division by zero"},
		{"secondary final failure", `uses OwnedFinal; raise Exception.Create('primary');`, "fFdd", "User defined exception: primary"},
		{"trace", `uses Leaf;
try Fail except on e:Exception do PrintLn(e.StackTrace) end;`,
			"blLeaf.Fail [line: 4, column: 18]\n [line: 2, column: 5]\nL5", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileUnits(t, tc.src, files)
			for range 2 {
				got, err := p.Run(t.Context(), t.TempDir())
				if err != nil || got.Output != tc.out || (got.Failure == nil) != (tc.fault == "") || got.Failure != nil && !strings.Contains(got.Failure.Message, tc.fault) {
					t.Fatalf("got %q, %+v, %v", got.Output, got.Failure, err)
				}
			}
		})
	}
}

func TestRegisterGlobalLifetime(t *testing.T) {
	// Each global must remain live without consuming a level of exception
	// nesting. Both source and reloaded modules must stay within the limit.
	const owner = `type T=class destructor Destroy; override; begin Print('drop') end; end; `
	var many strings.Builder
	for i := 0; i <= maxNesting; i++ {
		fmt.Fprintf(&many, "var v%d:T; ", i)
	}
	globals := owner + many.String() + "var x:=new T; var y:=x; "
	for _, tc := range []struct{ name, unit, src, want string }{
		{"unit", globals + "finalization Print('f'); ", "uses Lib; Print('m');", "mfdrop"},
		{"program", "", globals + "Print('m');", "mdrop"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileUnits(t, tc.src, map[string]string{"Lib": "unit Lib; interface implementation " + tc.unit + "end."})
			checkOutput(t, p, tc.want)
			data, err := p.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			other, err := Load(data)
			if err != nil {
				t.Fatal(err)
			}
			checkOutput(t, other, tc.want)
		})
	}
}

func TestRegisterUnitStack(t *testing.T) {
	p := compileUnits(t, "uses Test_Unit;", map[string]string{
		"Test_Unit": `unit Test_Unit; interface implementation
procedure P(n:Integer); begin Print(n); if n<2 then P(n+1); end;
initialization P(1);
finalization Print('done'); end.`,
	})
	var out strings.Builder
	failure, err := p.Execute(t.Context(), Options{MaxRecursionDepth: 1, Output: &out})
	if err != nil || failure == nil || !strings.Contains(failure.Message, "Maximal recursion exceeded (1)") || out.String() != "1" {
		t.Fatalf("got %q, %+v, %v", out.String(), failure, err)
	}
	out.Reset()
	failure, err = p.Execute(t.Context(), Options{MaxRecursionDepth: 2, Output: &out})
	if err != nil || failure != nil || out.String() != "12done" {
		t.Fatalf("got %q, %+v, %v", out.String(), failure, err)
	}
}

func TestRegisterUnhandled(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"raise site", `procedure P; begin raise Exception.Create('oops'); end; procedure Q; begin P; end; Q;`,
			"User defined exception: oops [line: 1, column: 50]\nQ [line: 1, column: 76]\n [line: 1, column: 84]"},
		{"re-raise", `procedure Handler;
begin
 raise ExceptObject;
end;
try
 PrintLn(5 div 0);
except
 Handler;
end;`, "Division by zero [line: 6, column: 12] [line: 3, column: 20]\n [line: 8, column: 2]"},
		{"record method", `type R=record procedure M; begin PrintLn(5 div 0) end; end; var a:R; a.M;`,
			"Division by zero [line: 1, column: 44]\n [line: 1, column: 72]"},
		{"runtime fault", `procedure P; begin PrintLn(5 div 0); end; procedure Q; begin P; end; Q;`,
			"Division by zero in P [line: 1, column: 30]\nQ [line: 1, column: 62]\n [line: 1, column: 70]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := compileSource(t, tc.src)
			got, err := p.Run(t.Context(), t.TempDir())
			if err != nil || got.Output != "" || got.Failure == nil {
				t.Fatalf("got %+v, %v", got, err)
			}
			if msg := got.Failure.Diagnostic(); msg != tc.want {
				t.Fatalf("got %q, want %q", msg, tc.want)
			}
		})
	}
}

func TestRegisterReferenceBounds(t *testing.T) {
	checkOutput(t, compileSource(t, `procedure P(var value:Integer); begin PrintLn(value); end;
var a:array of Integer;
try P(a[1]); except on e:Exception do PrintLn(e.Message) end;`),
		"Upper bound exceeded! Index 1 [line: 3, column: 11]\n")
}
