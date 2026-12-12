package dwscript

import (
	"bytes"
	"testing"
)

func TestCaseMixedNumericLabels(t *testing.T) {
	var out bytes.Buffer
	engine, err := New(WithTypeCheck(true), WithOutput(&out))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(`
 case 1.0 of 1: PrintLn('integer'); end;
 case 2 of
   2.5: PrintLn('rounded');
   2.0: PrintLn('float');
 end;`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = engine.Run(program); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "integer\nfloat\n" {
		t.Fatalf("output = %q", got)
	}
}
