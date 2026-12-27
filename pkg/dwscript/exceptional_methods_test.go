package dwscript

import "testing"

func TestEngine_ExceptionalScopedResult(t *testing.T) {
	// Record methods execute in the caller's context. Lambdas propagate
	// exceptions from a cloned context before releasing their result.
	const fail = `begin Result:=Make(); raise Exception.Create('boom') end;`
	for _, tc := range []struct{ name, decl, call string }{
		{"record", `type TR=record function Fetch:IInterface; ` + fail + ` end; var r:TR;`, "r.Fetch()"},
		{"lambda", `type TGetter=function:IInterface; var f:TGetter:=function:IInterface ` + fail, "f()"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.decl+`
 try
   var i:IInterface:=`+tc.call+`;
   PrintLn('returned')
 except
   on E:Exception do PrintLn(E.Message)
 end;
 PrintLn('after');`, "drop\nboom\nafter\n")
		})
	}
}

func TestEngine_ExceptionalHelperResultAlias(t *testing.T) {
	checkBindingLifetime(t, interfaceFixture+`
 type TH=helper for Integer
   function Fetch:IInterface;
 end;
 function TH.Fetch:IInterface;
 begin
   Fetch:=Make();
   raise Exception.Create('boom')
 end;
 procedure Run;
 begin
   var n:=1;
   try
     n.Fetch()
   except
     on E:Exception do PrintLn(E.Message)
   end
 end;
 Run();
 PrintLn('after');`, "drop\nboom\nafter\n")
}
