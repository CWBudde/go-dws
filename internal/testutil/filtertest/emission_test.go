package filtertest

import (
	"errors"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/filter"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestJSFilterOutput(t *testing.T) {
	html, err := render(driver{name: "page", source: `<script>/*start*/<%pas2js PrintLn('</script>'); %>/*end*/</script>`})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(html, "process.") || strings.Count(html, "</script>") != 1 || !strings.HasPrefix(html, "<script>/*start*/") || !strings.HasSuffix(html, "/*end*/</script>") {
		t.Fatal("wrong script boundaries or Node host in browser output")
	}
}

var linkedPage = driver{
	name: "link",
	source: `<script>function Print(s){document.write(s,'|')}
		function Use(callback){callback()}
		<%pas2js
		  procedure NeverCalled;begin Print('unreachable-body');end;
		  procedure AlsoDead;begin NeverCalled;end;
		  procedure InlineOnly;begin Print('from-asm');end;
		  procedure CalledBack;begin Print('from-callback');end;
		  procedure Use(callback: procedure);external;
		  function Initialize:Integer;begin Print('initialize'); Result:=41;end;
		  var n:=Initialize();
		  Print(15.625+7.125);
		  Print((173+18)*3);
		  Print(IntToStr(9223372036854775807+1));
		  asm @InlineOnly(); end;
		%></script><script>Print('between');
		<%pas2js
		  Use(@CalledBack);
		  n+=1;
		  Print(n);
		  Print('</ScRiPt>'.Length);
		%></script>`,
	want: "initialize|22.75|573|-9223372036854775808|from-asm|between|from-callback|42|9|",
}

func TestFilterOptimizations(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts filter.Options
	}{
		{"ordinary", filter.Options{}},
		{"fold", filter.Options{Optimize: true}},
		{"link", filter.Options{SmartLink: true}},
		{"both", filter.Options{Optimize: true, SmartLink: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, err := renderWith(linkedPage, tc.opts)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(code, "unreachable-body") == tc.opts.SmartLink || strings.Contains(code, "AlsoDead") == tc.opts.SmartLink {
				t.Error("dead routines did not follow smart linking")
			}
			if strings.Contains(code, "22.75") != tc.opts.Optimize {
				t.Error("constant expression did not follow optimization")
			}
			if strings.Contains(code, "573n") != tc.opts.Optimize {
				t.Error("nested integer arithmetic did not follow optimization")
			}
			for _, mark := range []string{"from-asm", "from-callback", "initialize", "between"} {
				if !strings.Contains(code, mark) {
					t.Errorf("dropped %q", mark)
				}
			}
			if strings.Count(code, "</script>") != 2 || strings.Contains(code, "</ScRiPt>") {
				t.Error("script terminator escaped the generated string")
			}
		})
	}
}

func TestDynamicCallChecksArguments(t *testing.T) {
	_, messages, err := compileDriver(driver{name: "call", source: `<%pas2js var obj: Variant; obj.run(unknownArgument); %>`}, filter.Options{})
	if err == nil || !strings.Contains(strings.Join(messages, "\n"), "unknownArgument") {
		t.Fatalf("unchecked dynamic arguments: %v", messages)
	}
}

func TestBrokenInlineScriptStopsLinking(t *testing.T) {
	d := driver{name: "broken", source: `<script><%pas2js asm let x = ; end; %></script>`}
	got, err := renderWith(d, filter.Options{SmartLink: true})
	if err == nil || !strings.Contains(err.Error(), "generated JavaScript") || got != "" {
		t.Fatalf("got %d bytes and %v", len(got), err)
	}
}

func TestBrowserRoutineDiagnostics(t *testing.T) {
	for _, tc := range []struct{ name, source, message string }{
		{"body", "var f:=procedure begin MissingName; end;", "MissingName"},
		{"indexed argument", "var v:Variant;v['method'](MissingArg);", "MissingArg"},
		{"await at top level", "var x:=await 1;", "async"},
		{"nested await", "async procedure P;begin var f:=procedure begin var x:=await 2;end;end;", "async"},
		{"malformed async", "async var n:=1;", "Procedure or function expected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, messages, err := compileDriver(driver{name: tc.name, source: "<%pas2js " + tc.source + " %>"}, filter.Options{})
			if err == nil || !strings.Contains(strings.Join(messages, "\n"), tc.message) {
				t.Fatalf("want %q, got %v", tc.message, messages)
			}
		})
	}
}

// Upstream FailureScripts only compiles. In particular an empty expectation
// must be a successful compilation, never an empty browser observation.
func TestJSFilterScriptsFail(t *testing.T) {
	for _, d := range inventory(t, "JSFilterScriptsFail", failNames) {
		t.Run(d.name, func(t *testing.T) {
			run, messages, err := compileDriver(d, filter.Options{})
			var ce *dwscript.CompileError
			if d.want == "" && (run == nil || err != nil) || d.want != "" && (run != nil || !errors.As(err, &ce)) {
				t.Fatalf("unexpected compilation status: %v", err)
			}
			got := ""
			if len(messages) > 0 {
				got = strings.Join(messages, "\n") + "\n"
			}
			if err := d.compare("compiler messages", got, nil); err != nil {
				t.Fatalf("%v\nall diagnostics: %s", err, got)
			}
		})
	}
}
