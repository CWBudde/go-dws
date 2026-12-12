package interp

import "testing"

func TestMethodResultAlias(t *testing.T) {
	for kind, instance := range map[string]string{"class": "var obj:=T.Create;", "record": "var obj:T;"} {
		script := func(body string) string {
			return "type T = " + kind + `
 procedure Take(x: Integer); begin end;
 function ReadIt(v: Integer): Integer;
 begin ` + body + ` end;
end; ` + instance + " PrintLn(obj.ReadIt(2));"
		}
		t.Run(kind+"/recursive", func(t *testing.T) {
			assertOutput(t, runQuickwinScript(t, script(`
 if v=0 then ReadIt:=1 else begin Result:=readIt(v-1); end;`)), "1\n")
		})
		t.Run(kind+"/shadow", func(t *testing.T) {
			assertCompileError(t, script("var Take:=1; Take(2); Result:=0;"), "'Take' is not a function")
		})
		t.Run(kind+"/missing", func(t *testing.T) {
			assertCompileError(t, script("Result:=ReadIt();"), "More arguments expected")
		})
	}
}
