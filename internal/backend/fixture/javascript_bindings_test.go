package fixture

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
)

func TestJavaScriptGuardedASM(t *testing.T) {
	for _, tc := range []struct{ folder, name, suffix string }{
		{"SimpleScripts", "external", ".jstxt"},
		{"FunctionsString", "hextoint_err", ".txt"},
	} {
		dir := filepath.Join("..", "..", "..", "testdata", "fixtures", tc.folder)
		files := make(map[string]string)
		for _, suffix := range []string{".pas", tc.suffix} {
			name := tc.name + suffix
			contents, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			files[name] = string(contents)
		}
		root := fixtures(t, tc.folder, files)
		for _, p := range fixtureconfig.JavaScriptProfiles() {
			t.Run(tc.name+"/"+p.Name, func(t *testing.T) {
				r, err := RunJavaScriptCategory(t.Context(), root, tc.folder, p.Name, 10*time.Second)
				names := r.Passed
				if p.CompileOnly {
					names = r.Emitted
				}
				if err != nil || r.Scored() != 1 || !slices.Equal(names, []string{tc.name + ".pas"}) {
					t.Fatalf("report=%+v err=%v", r, err)
				}
			})
		}
	}
}

func TestJavaScriptBindings(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"callback.pas": `function Twice(x:Integer):Integer; begin Result:=x*2; end;
var i:=3;
asm
   @i = @Twice(@i) + 1;
   PrintLn(@i);
   PrintLn(typeof document);
   PrintLn(true);
   PrintLn([1, 2]);
   PrintLn(null);
end;
PrintLn(i);`,
		"callback.txt": "7\nundefined\nTrue\n[1,2]\nNull\n7\n",
		"alias.pas": `asm
   function jsCall(x) { return x+1; }
end;
function Next(i:Integer):Integer; external 'jsCall';
procedure Indirect; begin PrintLn(Next(40)); end;
Indirect; PrintLn(Next(41));`,
		"alias.txt": "41\n42\n",
		"unit.pas":  "uses Interop; Show;",
		"unit.txt":  "12\n",
		"cleanup.pas": `type T = class(IInterface)
  destructor Destroy; override; begin PrintLn('released'); end;
end;
var x: IInterface := new T;
var n: Integer;
asm @n=4; end;
PrintLn(n);
PrintLn(1 div 0);`,
		"cleanup.txt": "Errors >>>>\nRuntime Error: Division by zero\nResult >>>>\n4\nreleased\n",
	})
	dir := filepath.Join(root, "BuildScripts")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	const unit = `unit Interop;
interface procedure Show;
implementation
procedure Show;
begin
   var x:=1;
   asm @x += 11; end;
   PrintLn(x);
end;
end.`
	if err := os.WriteFile(filepath.Join(dir, "Interop.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", fixtureconfig.DefaultJSProfile, 10*time.Second)
	if err != nil || !slices.Equal(r.Passed, []string{"alias.pas", "callback.pas", "cleanup.pas", "unit.pas"}) {
		t.Fatalf("report=%+v err=%v", r, err)
	}
}

func TestJavaScriptASMScope(t *testing.T) {
	const code = "asm PrintLn(@Missing); end;"
	ordinary := frontend.CompileWithOptions(code, frontend.Options{Defines: []string{"JS_CODEGEN", "INLINE_MAGICS"}})
	if !ordinary.HasFatalDiagnostics() || !strings.Contains(strings.Join(ordinary.DiagnosticStrings(), "\n"), "before ASM") {
		t.Fatalf("ordinary script enabled asm: %v", ordinary.DiagnosticStrings())
	}
	r := fixtureconfig.AnalyzeJavaScript("SimpleScripts/bind.pas", code)
	if !r.HasFatalDiagnostics() || !strings.Contains(strings.Join(r.DiagnosticStrings(), "\n"), `Unknown name "Missing" [line: 1, column: 14]`) {
		t.Fatalf("binding was not checked: %v", r.DiagnosticStrings())
	}
}

func TestJavaScriptExternalLifetime(t *testing.T) {
	for name, source := range map[string]string{
		"alias with cleanup": `type T = class(IInterface)
			destructor Destroy; override; begin PrintLn('released'); end;
		end;
		var x: IInterface := new T;
		asm function bound(n) { return n+1; } end;
		function Next(n:Integer): Integer; external 'bound';
		procedure Indirect; begin PrintLn(Next(41)); end;
		Indirect;`,
		"initialized external": `var v external 'guestValue': Integer := 41;
		asm PrintLn(@v+1); PrintLn("released"); end;`,
	} {
		t.Run(name, func(t *testing.T) {
			root := fixtures(t, "SimpleScripts", map[string]string{"host.pas": source, "host.txt": "42\nreleased\n"})
			r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", fixtureconfig.DefaultJSProfile, 10*time.Second)
			if err != nil || !slices.Equal(r.Passed, []string{"host.pas"}) {
				t.Fatalf("report=%+v err=%v", r, err)
			}
		})
	}
}
