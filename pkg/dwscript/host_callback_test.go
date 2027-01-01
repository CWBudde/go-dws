package dwscript

import (
	"fmt"
	"strings"
	"testing"
)

func TestHostCallbackLifetime(t *testing.T) {
	e := unitEngine(t)
	var saved func(int64) (int64, error)
	if err := e.RegisterFunction("Save", func(cb func(int64) (int64, error), fail bool) (int64, error) {
		saved = cb
		if fail {
			panic("stopped")
		}
		return cb(2)
	}); err != nil {
		t.Fatal(err)
	}
	if err := e.RegisterFunction("Late", func() string {
		_, err := saved(9)
		if err == nil {
			return "live"
		}
		return err.Error()
	}); err != nil {
		t.Fatal(err)
	}
	hostOutput(t, e, `function Twice(n:Integer):Integer; begin Print(n); Result:=n*2; end;
PrintLn(Save(Twice,false)); PrintLn(Late());
try Save(Twice,true); except on E:EHost do PrintLn('stopped'); end;
PrintLn(Late());`, "24\nhost call has ended\nstopped\nhost call has ended\n")
	if got, err := saved(10); got != 0 || err == nil || !strings.Contains(err.Error(), "ended") {
		t.Fatalf("after Run: %d %v", got, err)
	}
}

func TestHostCallbackException(t *testing.T) {
	e := unitEngine(t, unitGrants("MyEvents"))
	installUnit(t, e, HostUnit{Name: "MyEvents", Implicit: true, Source: `unit MyEvents;
interface
type TEvent = procedure(n:Integer);
procedure Send(cb:TEvent; n:Integer);external;
implementation end.`, Bindings: map[string]any{
		"Send": func(cb func(int64) error, n int64) error {
			err := cb(n)
			if err != nil && n != 0 {
				return fmt.Errorf("wrapped: %w", err)
			}
			return nil
		},
	}})
	hostOutput(t, e, `type EFromScript=class(Exception) end;
procedure Broken(n:Integer); begin raise EFromScript.Create(IntToStr(n)); end;
procedure Outer(n:Integer); begin Send(Broken,n+1); end;
Send(Broken,0);
try Send(Outer,1); except on E:EFromScript do PrintLn(E.Message); end;
PrintLn('ok');`, "2\nok\n")
}

func TestHostCallbackLookup(t *testing.T) {
	e := unitEngine(t)
	type callback func(int64) (string, error)
	var saved callback
	if err := e.RegisterFunction("ByName", func(c CallContext, name string, n int64) (string, error) {
		cb, err := LookupCallback[callback](c, name)
		if err != nil {
			return "", err
		}
		saved = cb
		return cb(n)
	}); err != nil {
		t.Fatal(err)
	}
	installUnit(t, e, HostUnit{Name: "Secret", Implicit: true, Source: `unit Secret; interface
implementation
function Hidden(n:Integer):String; begin Print('not reached'); Result:='hidden'; end;
end.`})
	hostOutput(t, e, `var prefix:='root';
function G(n:String):String; overload; begin Print('wrong'); end;
function G(n:Integer):String; overload; begin Result:=prefix+IntToStr(n); end;
function Other(n:String):String; begin Print('wrong'); end;
function Incorrect(n:Integer):Integer; begin Print('wrong'); end;
function Modify(var n:Integer):String; begin Print('wrong'); end;
procedure Inner;
begin
  function Local(n:Integer):String; begin Print('wrong'); end;
  var prefix:='inner';
  PrintLn(ByName('g',9));
  try ByName('Local',1); except on E:EHost do Print('L'); end;
end;
Inner;
try ByName('Missing',1); except on E:EHost do Print('M'); end;
try ByName('Other',1); except on E:EHost do Print('O'); end;
try ByName('Incorrect',1); except on E:EHost do Print('I'); end;
try ByName('Modify',1); except on E:EHost do Print('V'); end;
try ByName('Hidden',1); except on E:EHost do Print('H'); end;
try ByName('ByName',1); except on E:EHost do Print('B'); end;`, "root9\nLMOIVHB")
	if _, err := saved(1); err == nil {
		t.Fatal("named callback outlived call")
	}
}

func TestHostCallbackLookupValidation(t *testing.T) {
	if _, err := LookupCallback[int](CallContext{}, "f"); err == nil {
		t.Fatal("accepted non-function")
	}
	if _, err := LookupCallback[func(*int) error](CallContext{}, "f"); err == nil || !strings.Contains(err.Error(), "parameter") {
		t.Fatalf("unsupported signature: %v", err)
	}
	if _, err := LookupCallback[func() error](CallContext{}, "f"); err == nil || !strings.Contains(err.Error(), "ended") {
		t.Fatalf("zero context: %v", err)
	}
	e := unitEngine(t, WithTypeCheck(false))
	if err := e.RegisterFunction("Unchecked", func(c CallContext) error {
		_, err := LookupCallback[func() error](c, "TryMe")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	r, err := e.Eval("procedure TryMe; begin Print('bad'); end; Unchecked();")
	if err == nil || !strings.Contains(err.Error(), "type checking") || r == nil || r.Output != "" {
		t.Errorf("unchecked callback: %+v %v", r, err)
	}
}

func TestHostCallbackErrorIsolation(t *testing.T) {
	e := unitEngine(t, unitGrants("Relay"))
	var prior error
	installUnit(t, e, HostUnit{Name: "Relay", Implicit: true, Source: `unit Relay;
interface
type TEvent = procedure;
procedure Take(cb:TEvent);external;
procedure Retry;external;
implementation end.`, Bindings: map[string]any{
		"Take":  func(cb func() error) { prior = cb() },
		"Retry": func() error { return prior },
	}})
	hostOutput(t, e, `type ETaken = class(Exception) end;
procedure Broken; begin raise ETaken.Create('saved'); end;
Take(@Broken);
try Retry(); except on E:EHost do PrintLn(E.Message); end;`, "DWScript callback exception [ETaken]: saved\n")
}
