package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestVariantStrictFixture(t *testing.T) {
	path := filepath.Join(fixturesRoot, "SimpleScripts", "variants_strict.pas")
	if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
		t.Fatal(detail)
	}
}

func TestVariantStrictEquality(t *testing.T) {
	for _, tc := range []struct {
		name, source, want string
	}{
		{"values matter", `var a: Variant := 1; var b: Variant := 2; PrintLn(a === b); PrintLn(a == b);`, "False\nFalse\n"},
		{"boolean and string", `var a: Variant := True; var b: Variant := 'True'; PrintLn(a === b); PrintLn(a === a);`, "False\nTrue\n"},
		{"uninitialized and null", `var a: Variant; var b: Variant := Null; PrintLn(a === b); PrintLn(a === a); PrintLn(b === b);`, "False\nTrue\nTrue\n"},
		{"scalar precedence", `PrintLn(1 + 2 === 3); PrintLn(1 == 1.0); PrintLn('a' === 'b'); PrintLn(True === False);`, "True\nTrue\nFalse\nFalse\n"},
		{"ordinal payloads", `type TColor = (Red, Green); type TDigit = 0..9;
 var d: TDigit := 1;
 var a: Variant := Green;
 var b: Variant := 1;
 PrintLn(a === b); PrintLn(Green === 1); PrintLn(d === 1);`, "True\nTrue\nTrue\n"},
		{"evaluate once", `var calls := 0;
 function Next: Variant;
 begin
  Inc(calls);
  Result := calls;
 end;
 PrintLn(Next() === Next()); PrintLn(calls);`, "False\n2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { assertOutput(t, runQuickwinScript(t, tc.source), tc.want) })
	}
}

func TestVariantStrictRejectsMismatchedStaticTypes(t *testing.T) {
	for _, source := range []string{
		`PrintLn(1 === 1.0);`,
		`var v: Variant := 1; PrintLn(v === 1);`,
	} {
		assertCompileError(t, source, "Invalid Operands")
	}
}
