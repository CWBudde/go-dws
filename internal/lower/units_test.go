package lower_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/irexec"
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

func TestLower_UnitFinalization(t *testing.T) {
	r := checkedUnits(t, "uses U;", map[string]string{"U": `unit U; interface implementation
		initialization PrintLn('start');
		finalization PrintLn('finish');
		end.`})
	m, err := lower.Lower(r)
	var gap *lower.UnsupportedError
	if m != nil || !errors.As(err, &gap) || gap.Construct != "unit finalization" || gap.Pos.Line != 3 {
		t.Fatalf("expected positioned finalization gap, got %v, %v", m, err)
	}
}

func TestLower_RejectsImplementationCycle(t *testing.T) {
	r := checkedUnits(t, "uses FirstUnit;", map[string]string{
		"FirstUnit": `unit FirstUnit; interface implementation uses OtherUnit; end.`,
		"OtherUnit": `unit OtherUnit; interface implementation uses FirstUnit; end.`,
	})
	m, err := lower.Lower(r)
	var gap *lower.UnsupportedError
	if m != nil || !errors.As(err, &gap) || gap.Construct != "unavailable unit dependency" {
		t.Fatalf("expected a unit cycle gap, got %v, %v", m, err)
	}
}
