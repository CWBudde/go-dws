//go:build filterbrowser

package filtertest

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/filter"
)

// ReleaseScripts runs the same inputs and expectations in a fresh compiler
// with all release options. Keep a distinct result for each driver.
func TestJSFilterScriptsRelease(t *testing.T) {
	checkScriptsWith(t, inventory(t, "JSFilterScripts", jsNames), filter.Options{Release: true})
}

func TestBrowserReleaseControls(t *testing.T) {
	const controls = `<script>function Print(n){document.write(n,'|')}
 <%pas2js
 procedure RequirePositive(x:Integer);
 require x>0;
 begin Print(x) end;
 try RequirePositive(-1) except on E:Exception do Print('contract') end;
 var s:='abc'; var i:=5;
 try Print(s[i]) except on E:Exception do Print('range') end;
 var a:array of String:=['a','b'];
 try Print(a[i]) except on E:Exception do Print('array') end;
 %></script>`
	for _, tc := range []struct {
		name string
		want string
		opts filter.Options
	}{
		{"ordinary", "contract|range|array|", filter.Options{}},
		{"renamed", "contract|range|array|", filter.Options{Obfuscate: true}},
		{"release", "-1|undefined|undefined|", filter.Options{Release: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkScriptsWith(t, []driver{
				linkedPage, namedPage, {"guards", controls, tc.want},
				{"single target", singleMethod, "BB"}, {"overrides", overriddenMethod, "BC"},
			}, tc.opts)
		})
	}
}
