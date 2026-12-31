package dwscript

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestEngine_QualifiedBuiltin(t *testing.T) {
	checkBothModesCases(t, equivalence.QualifiedBuiltins())
}

func TestEngine_QualifiedBuiltinUnchecked(t *testing.T) {
	checkBothModesCases(t, equivalence.QualifiedBuiltins(), WithTypeCheck(false))
}
