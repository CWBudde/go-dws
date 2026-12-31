package dwscript

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestPropertyCallReads(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallReads())
}

func TestPropertyCallDirectives(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallDirectives())
}
