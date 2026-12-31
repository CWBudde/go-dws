package dwscript

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestRecordIndexReads(t *testing.T) {
	checkBothModesCases(t, equivalence.RecordIndexReads())
	t.Run("class control", func(t *testing.T) {
		checkBothModesOutput(t, `type T = class
 function Get(var x: Integer): Integer; begin Inc(x); Result := x; end;
 property P[var a: Integer]: Integer read Get; default;
end;
var obj := new T; var i := 3;
Print(obj.P[i]); Print(i); Print(obj[i]); Print(i);`, "4455")
	})
}

func TestRecordIndexWrites(t *testing.T) {
	checkBothModesCases(t, equivalence.RecordIndexWrites())
	for _, tc := range equivalence.IndexCompounds() {
		t.Run(tc.Name, func(t *testing.T) {
			runPropertyIndexProgram(t, tc.Source, tc.Output, true)
		})
	}
}

func TestRecordIndexAccessors(t *testing.T) {
	checkBothModesCases(t, equivalence.RecordIndexAccessors())
}
