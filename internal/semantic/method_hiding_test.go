package semantic

import (
	"os"
	"testing"
)

func TestMethodOverloadHiding(t *testing.T) {
	// Both scripts call Test(123), Test and Test(12.5). Only the middle
	// class's parameterless declaration differs in its overload directive.
	for _, tc := range []struct {
		suite          string
		wantError      string
		wantCandidates int
	}{
		{"OverloadsPass", "", 3},
		{"OverloadsFail", `semantic error: There is no overloaded version of "Test" that can be called with these arguments at 34:3`, 2},
	} {
		t.Run(tc.suite, func(t *testing.T) {
			source, err := os.ReadFile("../../testdata/fixtures/" + tc.suite + "/meth_overload_hide.pas")
			if err != nil {
				t.Fatal(err)
			}
			a, err := analyzeSource(t, string(source))
			candidates := a.getMethodOverloadsInHierarchy("test", a.getClassType("TSubTest"))
			if len(candidates) != tc.wantCandidates {
				for _, c := range candidates {
					t.Log(c.Signature)
				}
				t.Errorf("got %d candidates, want %d", len(candidates), tc.wantCandidates)
			}
			if tc.wantError == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != tc.wantError {
				t.Errorf("got %v, want %s", err, tc.wantError)
			}
		})
	}
}

func TestMethodHidingSuppressesInheritedImplicitCall(t *testing.T) {
	expectError(t, `
type TBase = class
   procedure Test; begin end;
end;
type TChild = class(TBase)
   procedure Test(n: Integer); begin end;
end;
var obj: TChild;
obj.Test;
`, "More arguments expected")
}
