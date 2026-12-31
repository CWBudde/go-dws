package dwscript

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestConstructorSelection(t *testing.T) {
	for _, tc := range equivalence.ConstructorSelections() {
		t.Run(tc.Name, func(t *testing.T) {
			checkBothModesOutput(t, tc.Source, tc.Output)
			if tc.Name == "constructors/inherited" {
				checkBothModesOutput(t, strings.Replace(tc.Source, " overload;", "", 1), tc.Output)
			}
		})
	}
}
