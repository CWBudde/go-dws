package dwscript

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestHelperOwners(t *testing.T) {
	checkBothModesCases(t, equivalence.HelperOwners())
}

func TestHelperRanking(t *testing.T) {
	checkBothModesCases(t, equivalence.HelperRanking())
	checkBothModesCases(t, equivalence.HelperArguments())
}

// Parent-helper syntax is a port extension, independent of target inheritance.
func TestParentHelperOverloadOwnership(t *testing.T) {
	checkBothModesOutput(t, `type H = helper for Integer
 function Pick(v: Integer): String; overload; begin Result := 'I'; end;
 function Pick(v: String): String; overload; begin Result := 'S'; end;
end;
type J = helper(H) for Integer end;
type K = helper(J) for Integer
 function Pick(v: Integer): String; overload; begin Result := 'K'; end;
end;
var n := 1; Print(n.Pick(2)); Print(J.Pick(n,'a')); Print(H.Pick(n,2));`, "KSI")
}
