package dwscript

import (
	"bytes"
	"testing"
)

func TestJSONNamespace_CheckedReceiver(t *testing.T) {
	const parser = `type TParser = class
   function Parse(s: String): Integer; begin Result := Length(s); end;
 end;
 procedure ReadBuiltin; begin PrintLn(JSON.Parse('17')); end;
 type THost = class
   FParser: TParser;
 `
	const body = `
   procedure Run; begin PrintLn(json.Parse('test')); ReadBuiltin; end;
 end;
 var host := new THost; host.FParser := new TParser; host.Run;`
	for _, member := range []string{
		"property JSON: TParser read FParser;",
		"function JSON: TParser; begin Result := FParser; end;",
	} {
		t.Run(member, func(t *testing.T) {
			var out bytes.Buffer
			engine, err := New(WithOutput(&out))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := engine.Eval(parser + member + body); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != "4\n17\n" {
				t.Errorf("output %q", got)
			}
		})
	}
}
