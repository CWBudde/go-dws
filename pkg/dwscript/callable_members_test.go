package dwscript

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestCallableMembers(t *testing.T) {
	checkBothModesCases(t, equivalence.CallableMembers())
}
