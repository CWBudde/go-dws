package dwscript

import (
	"strings"
	"testing"
)

func TestEarlyConstructionOverride(t *testing.T) {
	checkBothModesOutput(t, `type TB = class procedure Go; virtual; abstract; end;
var c := TC.Create;
type TC = class(TB) procedure Go; override; begin Print("ok"); end; end;
c.Go;`, "ok")
}

func TestEarlyConstructionClassReference(t *testing.T) {
	const classes = `type TB = class procedure Go; virtual; abstract; end;
type TC = class(TB) end;
type TD = class(TC) procedure Go; override; begin Print("ok"); end; end;`
	const use = `type TM = class of TC; var m: TM := TD; var c := `
	for _, tt := range []struct{ form, col string }{
		{"m.Create", "3"}, {"m.Create()", "3"}, {"new m", "7"}, {"new (m)", "8"},
	} {
		t.Run(tt.form, func(t *testing.T) {
			construct := use + tt.form + ";"
			checkBothModesOutput(t, strings.Join([]string{construct, classes, "c.Go;"}, "\n"), "ok")
			checkBothModesOutput(t, strings.Join([]string{classes, construct, "c.Go;"}, "\n"), "ok")
			// A concrete and an abstract target share the same static type.
			// Check the selected target before its constructor can run.
			checkBothModesOutput(t, classes+"\n"+construct+`
c.Go;
m := TC;
try
  `+tt.form+`;
  Print("created");
except
  on E: Exception do Print(E.Message);
end;`, "okTrying to create an instance of an abstract class [line: 8, column: "+tt.col+"]")
		})
	}
}
