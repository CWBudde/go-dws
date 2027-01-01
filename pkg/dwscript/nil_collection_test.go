package dwscript

import (
	"strings"
	"testing"
)

func TestNilCollectionReceiver(t *testing.T) {
	const source = `type TChild=class
    procedure Show; begin if Self=nil then Print('nil') else Print('live'); end;
    procedure IncIfNil(var i:Integer); begin if Self=nil then Inc(i); end;
    procedure Dynamic; virtual; begin Print('unexpected'); end;
 end;
 var obj:TObject;
 var child:TChild;
 `
	for _, tc := range []struct{ name, body, want string }{
		{"typed control", "child.Show; obj:=TChild.Create; TChild(obj).Show;", "nillive"},
		{"cast", "TChild(obj).Show; TChild(nil).Show;", "nilnil"},
		{"explicit", "TChild(obj).Show(); TChild(nil).Show();", "nilnil"},
		{"reference", "var n:=1; TChild(obj).IncIfNil(n); Print(n);", "2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, check := range []bool{true, false} {
				hostOutput(t, unitEngine(t, WithTypeCheck(check)), source+tc.body, tc.want)
			}
		})
	}
	if _, err := unitEngine(t).Eval(source + "TChild(obj).Dynamic;"); err == nil || !strings.Contains(err.Error(), "Object not instantiated") {
		t.Fatalf("virtual call on nil: %v", err)
	}
}

func TestNilObjectOperator(t *testing.T) {
	const set = `type TSet=class
  function Has(o:TObject):Boolean; begin Result:=o=nil; end;
  procedure AddOne(o:TObject); begin Print(o=nil); end;
  class operator += TObject uses AddOne;
  class operator in TObject uses Has;
 end;
 var s:=TSet.Create;
 `
	for _, tc := range []struct{ name, body, want string }{
		{"object control", "s+=TObject.Create; Print(TObject.Create in s);", "FalseFalse"},
		{"nil argument", "s+=nil; Print(nil in s);", "TrueTrue"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, check := range []bool{true, false} {
				hostOutput(t, unitEngine(t, WithTypeCheck(check)), set+tc.body, tc.want)
			}
		})
	}
	noHostCompile(t, unitEngine(t), set+"s+=42;")
}
