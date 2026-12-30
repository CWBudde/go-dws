package filtertest

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/filter"
)

var namedPage = driver{
	name: "names",
	source: `<script>let $dwsResume0="page",g_HiddenTotal=6,fn_HiddenFunction=8,a=2;
 function PublicOutput(s){document.write(s,'|')}
 <%pas2js
    procedure Show(s:Variant);external 'PublicOutput';
    var first external 'g_HiddenTotal':Integer;
    var second external 'fn_HiddenFunction':Integer;
    var HiddenTotal:=first+second;
    function HiddenFunction(HiddenParameter:Integer):Integer;
    begin
       var HiddenLocal:=HiddenParameter+1;
       Result:=HiddenLocal;
    end;
    type TVisible=record published KeptName:Integer; end;
    var item:TVisible;
    item.KeptName:=HiddenFunction(HiddenTotal);
    var obj:Variant:=new JObject;
    obj.Payload:=item;
    Show(obj.Payload.KeptName);
 %>PublicOutput($dwsResume0);
 <%pas2js
    first:=HiddenTotal;
    asm PublicOutput(a); end;
 %>PublicOutput(g_HiddenTotal);PublicOutput(fn_HiddenFunction);</script>`,
	want: "15|page|2|14|8|",
}

func TestBrowserObfuscation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		opts    filter.Options
		private bool
	}{
		{"original", filter.Options{}, true},
		{"renamed", filter.Options{Obfuscate: true}, false},
		{"release", filter.Options{Release: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, err := renderWith(namedPage, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"HiddenParameter", "HiddenLocal", `"HiddenFunction"`} {
				if strings.Contains(code, name) != tc.private {
					t.Errorf("unexpected private name visibility for %s", name)
				}
			}
			for _, name := range []string{"KeptName", "PublicOutput", "g_HiddenTotal", "fn_HiddenFunction", "$dwsResume0", "$dwsResume1"} {
				if !strings.Contains(code, name) {
					t.Errorf("lost public or page binding %s", name)
				}
			}
			again, err := renderWith(namedPage, tc.opts)
			if err != nil || again != code {
				t.Errorf("unstable result: %v", err)
			}
		})
	}
}

func TestFilterReleasePreset(t *testing.T) {
	got, err := renderWith(linkedPage, filter.Options{Release: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"unreachable-body", "InlineOnly", "CalledBack", "$position(", "15.625"} {
		if strings.Contains(got, marker) {
			t.Errorf("release retained %q", marker)
		}
	}
	for _, marker := range []string{"22.75", "573n", "from-asm", "from-callback"} {
		if !strings.Contains(got, marker) {
			t.Errorf("release lost %q", marker)
		}
	}
}

const singleMethod = `<script>function Print(n){document.write(n)}
<%pas2js
	type Base = class procedure Speak; virtual; begin Print('B'); end; end;
	var stepSize:=1;
	var obj:=new Base;
	for var i:=1 to 2 step stepSize do obj.Speak;
%></script>`

const overriddenMethod = `<script>function Print(n){document.write(n)}
<%pas2js
	type Base = class procedure Speak; virtual; begin Print('B'); end; end;
	type Child = class(Base) procedure Speak; override; begin Print('C'); end; end;
	procedure Say(o:Base);begin o.Speak;end;
	Say(new Base); Say(new Child);
%></script>`

func TestFilterReleaseDispatch(t *testing.T) {
	for _, release := range []bool{false, true} {
		opts := filter.Options{Release: release}
		code, err := renderWith(driver{name: "single", source: singleMethod}, opts)
		if err != nil {
			t.Fatal(err)
		}
		for _, marker := range []string{"FOR loop STEP should be strictly positive", ".methods.set(", "Trying to call an abstract method"} {
			if strings.Contains(code, marker) == release {
				t.Errorf("release=%t: wrong presence of %q", release, marker)
			}
		}
		code, err = renderWith(driver{name: "override", source: overriddenMethod}, opts)
		if err != nil || !strings.Contains(code, ".methods.set(") {
			t.Errorf("release=%t: lost dispatch table, %v", release, err)
		}
	}
}
