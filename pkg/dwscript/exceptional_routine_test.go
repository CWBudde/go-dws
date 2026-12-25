package dwscript

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestEngine_ExceptionalRoutineLifetime(t *testing.T) {
	const fail = "raise Exception.Create('problem')"
	for _, tc := range []struct{ name, decl, call string }{
		{"separate assignment", "procedure Fail; begin var a:IInterface; a:=new TBox; " + fail + " end;", "Fail"},
		{"initialized", "procedure Fail; begin var a:IInterface:=new TBox; " + fail + " end;", "Fail"},
		{"nested block", "procedure Fail; begin begin var a:=Make(); " + fail + " end end;", "Fail"},
		{"nested call", "procedure Throw; begin " + fail + " end; procedure Fail; begin var a:=Make(); Throw end;", "Fail"},
		{"value parameter", "procedure Fail(a:IInterface); begin " + fail + " end;", "Fail(Make())"},
		{"const parameter", "procedure Fail(const a:IInterface); begin " + fail + " end;", "Fail(Make())"},
		{"result", "function Fail:IInterface; begin Result:=Make(); " + fail + " end;", "Fail()"},
		{"name alias", "function Fail:IInterface; begin Fail:=Make(); " + fail + " end;", "Fail()"},
		{"shared argument and result", "function Fail(a:IInterface):IInterface; begin Result:=a; " + fail + " end;", "Fail(Make())"},
		{"precondition", "procedure Fail(a:IInterface); require False : 'no'; begin PrintLn('body') end;", "Fail(Make())"},
		{"postcondition", "function Fail:IInterface; begin Result:=Make(); ensure False : 'no'; end;", "Fail()"},
		{"body error", "procedure Fail; begin var a:=Make(); var n:=0; PrintLn(1 div n) end;", "Fail"},
		{"local in try", "", "var a:=Make(); " + fail},
		{"local in nested handler", "", "try " + fail + " except var a:=Make(); raise end"},
		{"local in finally", "", "try " + fail + " finally var a:=Make(); end"},
		{"constructor", "type TH=class Item:IInterface:=Make(); constructor Create; begin " + fail + " end;end;", "var h:=new TH"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+tc.decl+`
     try `+tc.call+`; PrintLn('returned')
     except PrintLn('caught') end;
     PrintLn('after');`, "drop\ncaught\nafter\n")
		})
	}
}

func TestEngine_ResultNameLifetime(t *testing.T) {
	for _, src := range []string{
		"begin var Result:=Make(); PrintLn('inside') end;",
		"procedure P; begin var Result:IInterface; Result:=new TBox; PrintLn('inside') end; P;",
		"procedure P(Result:IInterface); begin PrintLn('inside') end; P(Make());",
		"procedure P; begin var rEsUlT:=Make(); PrintLn('inside'); Exit end; P;",
	} {
		t.Run(src, func(t *testing.T) {
			checkBindingLifetime(t, interfaceFixture+src+" PrintLn('after');", "inside\ndrop\nafter\n")
		})
	}
}

func TestEngine_UnwindLifetime(t *testing.T) {
	const declarations = interfaceFixture + `
   type TWatch=class(IInterface)
     destructor Destroy;override;begin PrintLn('first'); PrintLn('second'); inherited Destroy end;
   end;
   type TBad=class(IInterface)
     destructor Destroy;override;begin PrintLn('bad'); raise Exception.Create('cleanup') end;
   end;`
	for _, tc := range []struct{ name, src, want string }{
		{"ordinary release", `
     procedure P;
     begin var a:=new TWatch; PrintLn('in'); raise Exception.Create('primary') end;
     try P except on E:Exception do PrintLn(E.Message) end;
   `, "in\nfirst\nsecond\nprimary\n"},
		{"nested automatic failure", `
     procedure P;
     begin var a:=new TBad; a:=nil; PrintLn('unexpected') end;
     try P except on E:Exception do PrintLn(E.Message) end;
   `, "bad\ncleanup\n"},
		{"caught by inner handler", `
     procedure P;
     begin try var a:=new TBad; a:=nil; PrintLn('unexpected')
     except on E:Exception do PrintLn(E.Message) end; PrintLn('resumed') end;
     P;
   `, "bad\ncleanup\nresumed\n"},
		{"cleanup replaces failure", `
     procedure P;
     begin var a:=new TBad; raise Exception.Create('primary') end;
     try P except on E:Exception do PrintLn(E.Message) end;
   `, "bad\ncleanup\n"},
		{"other locals still release", `
     procedure P;
     begin var first:=new TWatch; var last:=new TBad; raise Exception.Create('primary') end;
     try P except on E:Exception do PrintLn(E.Message) end;
   `, "bad\nfirst\nsecond\ncleanup\n"},
		{"writable alias", `
     procedure P(var a:IInterface);
     begin a:=Make(); var b:=a; raise Exception.Create('primary') end;
     var held:IInterface; try P(held) except PrintLn('caught') end;
     PrintLn(Assigned(held)); held:=nil;
   `, "caught\nTrue\ndrop\n"},
		{"escaping alias", `
     var held:IInterface;
     function P:IInterface;
     begin Result:=Make(); held:=Result; raise Exception.Create('primary') end;
     try P() except PrintLn('caught') end;
     PrintLn(Assigned(held)); held:=nil;
   `, "caught\nTrue\ndrop\n"},
		{"result abandoned by destructor", `
     function P:IInterface;
     begin var b:=new TBad; Result:=Make() end;
     try var a:=P(); PrintLn('unexpected') except on E:Exception do PrintLn(E.Message) end;
   `, "bad\ndrop\ncleanup\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBindingLifetime(t, declarations+tc.src+" PrintLn('after');", tc.want+"after\n")
		})
	}
}

func TestEngine_UnhandledCleanupLifetime(t *testing.T) {
	const code = `
   type TBad=class
     destructor Destroy;override;begin PrintLn('drop');raise Exception.Create('cleanup failed') end;
   end;
   var held:=new TBad;`
	engine, err := New(WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(code)
	if err == nil || !strings.Contains(err.Error(), "cleanup failed") || result == nil || result.Output != "drop\n" {
		t.Fatalf("got %+v and %v, want output and uncaught cleanup exception", result, err)
	}
}

func TestEngine_UnwindReplacesControlFlow(t *testing.T) {
	for _, signal := range []string{"Exit", "Break", "Continue"} {
		t.Run(signal, func(t *testing.T) {
			checkBindingLifetime(t, `
     type TBad=class(IInterface)
       destructor Destroy;override;begin PrintLn('bad'); raise Exception.Create('cleanup') end;
     end;
     procedure P;
     begin
       for var i:=1 to 1 do begin
         try var a:=new TBad; `+signal+`;
         except PrintLn('caught'); PrintLn('resumed') end;
         PrintLn('after try');
       end;
     end;
     P;
     PrintLn('done');`, "bad\ncaught\nresumed\nafter try\ndone\n")
		})
	}
}

func TestEngine_UnwindDepth(t *testing.T) {
	const source = `
   var n:=0;
   type EAgain=class(Exception)
     destructor Destroy;override;
   end;
   destructor EAgain.Destroy;
   begin
     Inc(n);
     if n<24 then raise EAgain.Create('again');
   end;
   type TBad=class
     destructor Destroy;override;begin raise EAgain.Create('cleanup') end;
   end;
   procedure P;
   begin var a:=new TBad; raise EAgain.Create('first') end;
   try P except
     on E:Exception do PrintLn(E.Message)
   end;
   PrintLn('after');
 `
	checkBindingLifetime(t, source, "again\nafter\n")
	engine, err := New(WithMaxRecursionDepth(8), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(source)
	if err != nil || result.Output != "Maximal recursion exceeded (8)\nafter\n" {
		t.Fatalf("got %+v and %v, want caught recursion failure", result, err)
	}
}

func TestEngine_HandlerCleanupLifetime(t *testing.T) {
	checkBindingLifetime(t, `
   type TWatch=class(IInterface)
     destructor Destroy;override;begin PrintLn(ExceptObject.Message) end;
   end;
   try
     try raise Exception.Create('test')
     except var x:=new TWatch; PrintLn('inside'); raise end;
   except PrintLn(ExceptObject.Message) end;
   PrintLn('done');
 `, "inside\ntest\ntest\ndone\n")
}

func TestEngine_UnwindFinalizationLimit(t *testing.T) {
	const source = `
 type EAgain=class(Exception)
   destructor Destroy;override;
 end;
 destructor EAgain.Destroy;begin PrintLn('drop');raise EAgain.Create('again') end;
 raise EAgain.Create('first');`
	const limit = 8
	engine, err := New(WithMaxRecursionDepth(limit), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(source)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		result, err := engine.Run(program)
		if err == nil || !strings.Contains(err.Error(), "recursion") || !strings.Contains(err.Error(), "finalization") {
			t.Fatalf("expected recursion error during finalization, got %v", err)
		}
		// The original owner and at most one replacement per generation.
		if result == nil || result.Output != strings.Repeat("drop\n", limit+1) {
			t.Fatalf("unexpected or repeated finalization: %+v", result)
		}
	}
}

func TestEngine_UnwindFinalizationAtLimit(t *testing.T) {
	engine, err := New(WithMaxRecursionDepth(2), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Eval(`
 type EAgain=class(Exception) destructor Destroy;override;end;
 var n:=0;
 destructor EAgain.Destroy;
 begin
   Inc(n); PrintLn(n);
   if n<3 then raise EAgain.Create('again');
 end;
 raise EAgain.Create('first');`)
	if err == nil || !strings.Contains(err.Error(), "again") || strings.Contains(err.Error(), "recursion") || result == nil || result.Output != "1\n2\n3\n" {
		t.Fatalf("want two replacements and the last exception, got %+v and %v", result, err)
	}
}

func TestEngine_ExceptionalHostArgument(t *testing.T) {
	const source = interfaceFixture + `
 procedure Consume(left:IInterface; x:Integer; right:IInterface);
 begin PrintLn('unexpected call') end;
 function Later:IInterface;
 begin PrintLn('unexpected argument');Result:=new TBox end;
 procedure P;
 begin Consume(Make(),FailHost()+FailHost(),Later()) end;
 try P except on E:EHost do PrintLn(E.Message) end;
 PrintLn('done');`
	for _, checked := range []bool{true, false} {
		t.Run(fmt.Sprintf("checked=%t", checked), func(t *testing.T) {
			engine, err := New(WithTypeCheck(checked), WithOutput(nil))
			if err != nil {
				t.Fatal(err)
			}
			calls := 0
			if err := engine.RegisterFunction("FailHost", func() (int64, error) { calls++; return 0, errors.New("host failed") }); err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(source)
			if err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				result, err := engine.Run(program)
				if calls != i+1 {
					t.Fatalf("host calls after run %d: %d", i+1, calls)
				}
				if err != nil || result == nil || result.Output != "drop\nhost failed\ndone\n" {
					t.Fatalf("want only the argument before the failure released, got %+v and %v", result, err)
				}
			}
		})
	}
}
