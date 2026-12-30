package lower_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/irexec"
	"github.com/cwbudde/go-dws/internal/testutil/jsexec"
)

func checkedUnits(t *testing.T, src string, files map[string]string) *frontend.Result {
	t.Helper()
	dir := t.TempDir()
	for name, source := range files {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := frontend.Compile(src, filepath.Join(dir, "Main.dws"), semantic.HintsLevelDisabled)
	if r.HasFatalDiagnostics() || !r.SemanticSuccessful {
		t.Fatalf("compile: %v", r.Diagnostics)
	}
	return r
}

func TestLower_UnitInitialization(t *testing.T) {
	files := map[string]string{
		"Base": `unit Base; interface
			var Value: Integer := 10;
			function ReadValue: Integer;
			implementation
			function ReadValue: Integer; begin Result:=Value end;
			initialization Inc(Value); PrintLn('Base');
			end.`,
		"LeftUnit": `unit LeftUnit; interface uses Base;
			function Next: Integer;
			implementation
			var i:=ReadValue();
			function Next: Integer; begin Inc(i); Result:=i end;
			initialization PrintLn('Left'); PrintLn(Next);
			end.`,
		"RightUnit": `unit RightUnit; interface
			function Next: Integer;
			implementation uses Base;
			var i:=20;
			function Next: Integer; begin Inc(i); Result:=i end;
			initialization PrintLn('Right'); PrintLn(Next());
			end.`,
		"Pick": `unit Pick; interface
			procedure Select(x: Integer); overload;
			procedure Select(x: Float); overload;
			implementation
			procedure Select(x: Float); begin Print('F') end;
			procedure Select(x: Integer); begin Print('I') end;
			end.`,
		"ImplicitSection": `unit ImplicitSection;
			procedure Show; begin PrintLn('shown') end;`,
	}
	for _, tc := range []struct{ name, src, want string }{
		{"control", "PrintLn('main');", "main\n"},
		// All declarations run before any initialization. Both branches depend
		// on Base; a tie between siblings goes to the last registered unit.
		{"diamond", `uses LeftUnit, RightUnit;
			procedure Caller; begin var i:=42; PrintLn(leftunit.Next()); PrintLn(i); end;
			Caller; PrintLn(RightUnit.Next); PrintLn(Next());`,
			"Base\nRight\n21\nLeft\n11\n12\n42\n22\n23\n"},
		{"storage", `uses Base; procedure SetValue(var n: Integer); begin n:=15 end;
			Inc(Base.Value); PrintLn(Value);
			var Value:=19; PrintLn(Base.Value); PrintLn(Value); SetValue(Base.Value); PrintLn(ReadValue);`,
			"Base\n12\n12\n19\n15\n"},
		{"overloaded", "uses Pick; Select(1); Pick.Select(1.25);", "IF"},
		{"sectionless", "uses ImplicitSection; Show; ImplicitSection.Show();", "shown\nshown\n"},
		{"driver", `unit Main; interface uses Base; implementation
			initialization PrintLn(Base.ReadValue()); end.`, "Base\n11\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := checkedUnits(t, tc.src, files)
			m := verified(t, r)
			if ir.Dump(m) != ir.Dump(verified(t, r)) {
				t.Fatal("lowering the same checked unit graph changed the output")
			}
			program, err := irexec.Target().Compile(t.Context(), m, "")
			if err != nil {
				t.Fatal(err)
			}
			for range 2 {
				got, err := program.Run(t.Context(), "")
				if err != nil || got.Failure != nil || got.Output != tc.want {
					t.Fatalf("run: %+v, %v, want %q\n%s", got, err, tc.want, ir.Dump(m))
				}
			}
		})
	}
}

func runUnitJS(t *testing.T, r *frontend.Result, want, failure string) {
	t.Helper()
	m := verified(t, r)
	if ir.Dump(m) != ir.Dump(verified(t, r)) {
		t.Fatal("unstable unit lowering")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	dir := t.TempDir()
	program, err := jsexec.Target().Compile(ctx, m, dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := program.Run(ctx, dir)
	if err != nil || got.Output != want {
		t.Fatalf("output %q, err %v, failure %v; want %q\n%s", got.Output, err, got.Failure, want, ir.Dump(m))
	}
	if got.Failure == nil {
		if failure != "" {
			t.Fatalf("expected failure %q", failure)
		}
	} else if failure == "" || got.Failure.Message != failure {
		t.Fatalf("failure %v; want %q", got.Failure, failure)
	}
}

func TestLower_UnitLifecycleFixtures(t *testing.T) {
	dir := filepath.Join("..", "..", "testdata", "fixtures", "BuildScripts")
	for _, name := range []string{
		"init_order1", "init_order2", "init_order3", "init_order4", "init_order5", "init_order6",
		"circular_dependency2", "circular_dependency3",
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(dir, name+".dws")
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			expected, err := os.ReadFile(filepath.Join(dir, name+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			r := frontend.CompileWithOptions(string(src), frontend.Options{
				Filename: file, UnitSearchPaths: []string{dir}, Defines: []string{"CONDITION", "JS_CODEGEN"},
			})
			if r.HasFatalDiagnostics() {
				t.Fatal(r.DiagnosticStrings())
			}
			runUnitJS(t, r, strings.ReplaceAll(string(expected), "\r\n", "\n"), "")
		})
	}
}

func TestLower_UnitFinalization(t *testing.T) {
	files := map[string]string{
		"Base": `unit Base; interface implementation
 initialization var n:=4; Inc(n); Print('b');
 finalization Print(n);
 end.`,
		"Leaf": `unit Leaf; interface uses Base; implementation
 initialization Print('l');
 finalization Print('L');
 end.`,
		"Failing": `unit Failing; interface uses Base; implementation
 initialization Print('f'); Print(1 div 0);
 finalization Print('F');
 end.`,
		"Twice": `unit Twice; interface uses BadFinal; implementation
 finalization Print('y'); raise new Exception('first');
 end.`,
		"BadFinal": `unit BadFinal; interface uses Base; implementation
 finalization Print('x'); Print(1 div 0);
 end.`,
		"Owned": `unit Owned; interface uses Base; implementation
 type T=class destructor Destroy; override; begin Print('d') end; end;
 var a:=new T;
 initialization var b:=a;
 finalization Print('o');
 end.`,
	}
	for _, tc := range []struct{ name, src, want, err string }{
		{"normal", `uses Leaf; Print('m');`, "blmL5", ""},
		{"exit", `uses Leaf; Print('m'); Exit;`, "blmL5", ""},
		{"nested transfer", `uses Leaf; try Print('t'); Exit; finally Print('q'); end;`, "bltqL5", ""},
		{"unconditional throw", `uses Leaf; raise new Exception('boom');`, "blL5", "boom"},
		{"runtime error", `uses Leaf; Print('m'); Print(1 div 0);`, "blmL5", "Division by zero"},
		{"failed initialization", `uses Failing;`, "bf5", "Division by zero"},
		{"two finalizer errors", `uses Twice;`, "byx5", "first"},
		{"failed finalization", `uses BadFinal;`, "bx5", "Division by zero"},
		{"release", `uses Owned; Print('m');`, "bmo5d", ""},
		{"release during unwind", `uses Owned; raise new Exception('boom');`, "bo5d", "boom"},
		{"driver", `unit Main; interface uses Leaf; implementation initialization var v:='m'; Print(v); finalization Print(v); end.`, "blmmL5", ""},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checkedUnits(t, tc.src, files), tc.want, tc.err) })
	}
}

func TestLower_UnitTypeSection(t *testing.T) {
	r := checkedUnits(t, `unit Main;
 interface
 type
   ITest = interface procedure Run; end;
   TTest = class(TObject, ITest) procedure Run; end;
 implementation
 procedure TTest.Run; begin Print('called'); end;
 initialization
   var t:=new TTest; t.Run;
 end.`, nil)
	runUnitJS(t, r, "called", "")
}

func TestLower_ImplementationCycle(t *testing.T) {
	r := checkedUnits(t, "uses FirstUnit; Show;", map[string]string{
		"FirstUnit": `unit FirstUnit; interface var Text: String := 'first'; procedure Show; implementation uses OtherUnit;
 procedure Show; begin PrintOther; Print(OtherText); end; end.`,
		"OtherUnit": `unit OtherUnit; interface var OtherText: String := 'other'; procedure PrintOther; implementation uses FirstUnit;
 procedure PrintOther; begin Print(Text); end; end.`,
	})
	runUnitJS(t, r, "firstother", "")
}

func TestLower_ForwardUnitBinding(t *testing.T) {
	r := checkedUnits(t, "uses FirstUnit; Show;", map[string]string{
		"FirstUnit": `unit FirstUnit; interface
 procedure Show;
 procedure WriteValue(i:Integer); overload;
 procedure WriteValue(s:String); overload;
 implementation uses OtherUnit;
 procedure Show; begin ShowOther; end;
 procedure WriteValue(s:String); begin Print(s); end;
 procedure WriteValue(i:Integer); begin Print(i); end;
 end.`,
		"OtherUnit": `unit OtherUnit; interface procedure ShowOther; implementation uses FirstUnit;
 procedure ShowOther; begin WriteValue('value='); FirstUnit.WriteValue(3); end; end.`,
	})
	runUnitJS(t, r, "value=3", "")
}

func TestLower_UnusedUnitExternal(t *testing.T) {
	r := checkedUnits(t, "uses U; Print('ok');", map[string]string{"U": `unit U; function Something:Integer; external 'something';`})
	runUnitJS(t, r, "ok", "")
}

func TestLower_UnsupportedUnitExternal(t *testing.T) {
	r := checkedUnits(t, "uses U; Something();", map[string]string{"U": `unit U; function Something:Integer; external 'something';`})
	m, err := lower.Lower(r)
	var gap *lower.UnsupportedError
	if m != nil || !errors.As(err, &gap) {
		t.Fatalf("expected unsupported external, got %v, %v", m, err)
	}
}

func TestLower_UnsupportedUnitFile(t *testing.T) {
	const external = "function Something: Integer; external 'something';"
	files := map[string]string{
		"Body": "unit Body; interface " + external + `
procedure Q;
implementation
procedure Q;
begin
  Something();
end;
end.`,
		"Quiet": "unit Quiet; interface " + external + " end.",
	}
	for _, tc := range []struct {
		name, src, file string
		line            int
	}{
		{"unit body", "uses Quiet, Body;", "Body.pas", 6},
		{"main program", "uses Quiet;\nSomething();", "", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := lower.Lower(checkedUnits(t, tc.src, files))
			var gap *lower.UnsupportedError
			if m != nil || !errors.As(err, &gap) {
				t.Fatalf("expected unsupported external, got %v, %v", m, err)
			}
			file := gap.File
			if file != "" {
				file = filepath.Base(file)
			}
			if file != tc.file || gap.Pos.Line != tc.line {
				t.Errorf("gap in %q at %s, want %q line %d", file, gap.Pos, tc.file, tc.line)
			}
		})
	}
}
