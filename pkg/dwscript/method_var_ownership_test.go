package dwscript

import (
	"fmt"
	"testing"
)

func TestEngine_MethodVarStorage(t *testing.T) {
	const methods = interfaceFixture + `
		type TOps = class
		  procedure Clear(var x: IInterface); begin x := nil end;
		  procedure Fill(var x: IInterface); begin x := Make() end;
		  procedure ForwardFill(var x: IInterface); begin Fill(x) end;
		  procedure Trade(var x, y: IInterface); begin Swap(x, y) end;
		end;
		var o := new TOps;
	`
	// Bare variables rely on the evaluator to transfer ownership. Live
	// aggregate setters already do that work, even under a method wrapper.
	for _, slot := range []struct{ name, setup, expr string }{
		{"variable", "var v: IInterface;", "v"},
		{"element", "var a: array of IInterface; a.SetLength(1);", "a[0]"},
		{"field", "type TH = class item: IInterface; end; var h := new TH;", "h.item"},
		{"record", "type TR = record item: IInterface; end; var r: TR;", "r.item"},
		{"class variable", "type TH = class class var item: IInterface; end;", "TH.item"},
		{"map", "var m: array[String] of IInterface;", "m['k']"},
	} {
		for _, action := range []struct{ name, body string }{
			{"clear", "var keep := Make(); %[1]s := keep; o.Clear(%[1]s); PrintLn('held'); keep := nil;"},
			{"fill", "o.Fill(%[1]s); PrintLn('held'); %[1]s := nil;"},
			{"forward", "o.ForwardFill(%[1]s); PrintLn('held'); %[1]s := nil;"},
			{"swap", "var keep := Make(); o.Trade(%[1]s, keep); PrintLn('held'); %[1]s := nil;"},
		} {
			t.Run(slot.name+"/"+action.name, func(t *testing.T) {
				body := fmt.Sprintf(action.body, slot.expr)
				source := methods + slot.setup + "\n" + body + " PrintLn('after');"
				checkBindingLifetime(t, source, "held\ndrop\nafter\n")
			})
		}
	}
}
