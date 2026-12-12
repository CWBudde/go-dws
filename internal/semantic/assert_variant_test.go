package semantic

import "testing"

func TestAssertConditionTypes(t *testing.T) {
	for _, source := range []string{
		`Assert(True);`,
		`var v: Variant; Assert(v);`,
		`var v: Variant := 1; aSsErT(v, 'condition');`,
		`type TCondition = Variant; var v: TCondition := True; Assert(v);`,
		`type TCondition = Boolean; var v: TCondition := True; Assert(v);`,
		`function Condition: Variant; begin Result := True; end; Assert(Condition());`,
	} {
		t.Run(source, func(t *testing.T) { expectNoErrors(t, source) })
	}
}

func TestAssertRejectsInvalidArguments(t *testing.T) {
	for _, tt := range []struct{ source, diagnostic string }{
		{`Assert(1);`, "Boolean expected"},
		{`Assert('true');`, "Boolean expected"},
		{`Assert(1.0);`, "Boolean expected"},
		{`Assert(True, 1);`, "String expected"},
		{`var v: Variant := True; Assert(v, 1);`, "String expected"},
		{`Assert();`, "Expression expected"},
		{`Assert(True, 'message', 1);`, `")" expected`},
	} {
		t.Run(tt.source, func(t *testing.T) { expectError(t, tt.source, tt.diagnostic) })
	}
}
