package dwscript

import "testing"

func TestEngine_ClosureCycleLifetime(t *testing.T) {
	const code = interfaceFixture + `
 type TAction = procedure;
 var saved: TAction;
 procedure Save;
 begin
   var x := Make();
   var depth := 2;
   var left, right: TAction;
 `
	for _, tc := range []struct{ name, setup, want string }{
		{"recursive", `
   left := lambda begin
     if depth > 0 then begin Dec(depth); left() end else PrintLn(x)
   end;
   saved := left;`, "TInterfaceSymbol\nend\ndrop\n"},
		{"mutual", `
   left := lambda begin right() end;
   right := lambda begin
     if depth > 0 then begin Dec(depth); left() end else PrintLn(x)
   end;
   saved := left;`, "TInterfaceSymbol\nend\ndrop\n"},
		{"explicit break", `
   left := lambda begin left := nil; PrintLn(x) end;
   saved := left;`, "TInterfaceSymbol\ndrop\nend\n"},
		{"object field", `
   type THolder = class action: TAction; end;
   var h := new THolder;
   h.action := lambda begin PrintLn(x); if not Assigned(h) then PrintLn('gone') end;
   saved := h.action;`, "TInterfaceSymbol\nend\ndrop\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, code+tc.setup+`
 end;
 Save();
 saved();
 saved := nil;
 PrintLn('end');`, tc.want)
		})
	}
}
