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

func TestPropertyCallWrites(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallWrites())
}

func TestPropertyCallCompounds(t *testing.T) {
	for _, tc := range equivalence.PropertyCallCompounds() {
		t.Run(tc.Name, func(t *testing.T) { runPropertyIndexProgram(t, tc.Source, tc.Output, true) })
	}
}

func TestPropertyCallVisibility(t *testing.T) {
	checkBothModesCases(t, equivalence.PropertyCallVisibility())
}
