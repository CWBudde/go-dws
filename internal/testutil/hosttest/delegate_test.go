package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestDelegateCalls(t *testing.T) {
	for _, name := range []string{"eventL0", "eventL1", "eventL2", "funcptr delphi funcptr", "method funcptr delphi funcptr", "script delphi script", "method script delphi script"} {
		t.Run(name, func(t *testing.T) {
			d := fixture(t, "DelegateLib/"+name)
			if row := runDelegate(d); row.state != matched {
				t.Fatal(row)
			}
		})
	}
}

func TestDelegateReentry(t *testing.T) {
	d := driver{name: "reentry", source: `uses Test.Delegate;
type TReceiver=class
  procedure Fire(sender:TObject);
  begin
    PrintLn(Self=sender);
    if sender<>nil then CallEvent(Self.Fire,nil);
  end;
end;
function Twice(n:Integer):String; begin Result:=IntToStr(n*2); end;
function More(n:Integer):String; begin Result:=CallMe('Twice',n+1); end;
var x:=TReceiver.Create;
CallEvent(x.Fire,x);
PrintLn(CallFunc(More,2));
`, want: "True\nFalse\n6\n"}
	if row := runDelegate(d); row.state != matched {
		t.Fatal(row)
	}
}

func TestDelegateFactory(t *testing.T) {
	d := fixture(t, "DelegateLib/method delegate")
	d.source = "uses Factory; Stuff.DoIt('ready');"
	d.want = "ready\n"
	if row := runDelegate(d); row.state != matched {
		t.Fatal(row)
	}
}

type notifyEvent func(dwscript.Object) error
type scriptFunc func(int64) (string, error)

func delegateUnit() dwscript.HostUnit {
	return dwscript.HostUnit{
		Name: "Test.Delegate", Implicit: true,
		Source: `unit Test.Delegate;
interface
type TNotifyEvent = procedure(Sender: TObject);
type TFunc = function(a: Integer): String;
procedure CallEvent(event: TNotifyEvent; obj: TObject); external;
function CallFunc(func: TFunc; value: Integer): String; external;
function CallMe(name: String; value: Integer): String; external;
implementation
end.`,
		Bindings: map[string]any{
			"CallEvent": func(event notifyEvent, obj dwscript.Object) error { return event(obj) },
			"CallFunc":  func(f scriptFunc, n int64) (string, error) { return f(n) },
			"CallMe": func(c dwscript.CallContext, name string, n int64) (string, error) {
				f, err := dwscript.LookupCallback[scriptFunc](c, name)
				if err != nil {
					return "", err
				}
				return f(n)
			},
		},
	}
}

func delegateEngine(d driver) (*dwscript.Engine, error) {
	units := []string{"Test.Delegate"}
	if d.support != "" {
		units = append(units, "Factory")
	}
	e, err := offline(units)
	if err != nil {
		return nil, err
	}
	if err = e.RegisterUnit(delegateUnit()); err != nil {
		return nil, err
	}
	if d.support != "" {
		if err = e.RegisterUnit(dwscript.HostUnit{Name: "Factory", Source: d.support}); err != nil {
			return nil, err
		}
	}
	return e, nil
}

func runDelegate(d driver) result {
	e, err := delegateEngine(d)
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestDelegateThrows(t *testing.T) {
	d := driver{name: "throw", source: `type ECallback=class(Exception) end;
var failure:=ECallback.Create('original');
procedure RaiseEvent(sender:TObject); begin raise failure; end;
function RaiseFunc(n:Integer):String; begin raise failure; end;
try CallEvent(RaiseEvent,nil); except on E:ECallback do PrintLn(E=failure); end;
try CallFunc(RaiseFunc,1); except on E:ECallback do PrintLn(E=failure); end;
try CallMe('RaiseFunc',2); except on E:ECallback do PrintLn(E=failure); end;
try CallMe('Unknown',1); except on E:EHost do PrintLn('unknown'); end;`, want: "True\nTrue\nTrue\nunknown\n"}
	if row := runDelegate(d); row.state != matched {
		t.Fatal(row)
	}
}
