package fixture

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

// Keep a second driver after each probe. A script error must leave the
// report usable, while a host failure invalidates the entire category.
func checkJSInterop(t *testing.T, src, want string) {
	t.Helper()
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": src, "a.txt": want,
		"z.pas": "PrintLn(42);", "z.txt": "42\n",
	})
	for _, profile := range []string{
		"CompilationNormal", fixtureconfig.DefaultJSProfile,
		"ExecutionNonOptimizedWithInlineMagics", "ExecutionOptimizedObfuscatedSmartLinked",
	} {
		t.Run(profile, func(t *testing.T) {
			r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", profile, 10*time.Second)
			if err != nil {
				t.Fatal(err)
			}
			names := r.Passed
			if profile == "CompilationNormal" {
				names = r.Emitted
			}
			if !slices.Equal(names, []string{"a.pas", "z.pas"}) || r.Scored() != 2 || len(r.Skipped) != 0 {
				t.Fatalf("unexpected report: %+v", r)
			}
		})
	}
}

func TestJavaScriptNativeErrors(t *testing.T) {
	const prefix = "Errors >>>>\nRuntime Error: test\nResult >>>>\nbefore\n"
	for _, tc := range []struct{ name, src, want string }{
		{"native", `PrintLn('before'); asm throw new TypeError('test'); end;`, prefix},
		{"script shape", `PrintLn('before'); asm throw {ClassType: {}, FMessage: 'test'}; end;`, prefix},
		{"cleanup", `type T = class(IInterface)
  destructor Destroy; override; begin PrintLn('drop'); end;
end;
var x:IInterface:=new T;
PrintLn('before');
asm throw new Error('test'); end;`, prefix + "drop\n"},
		{"handled", `try asm throw new Error('test'); end;
except on e:Exception do PrintLn(e.Message); end;`, "test\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkJSInterop(t, tc.src, tc.want) })
	}
}

func TestJavaScriptExternalReferences(t *testing.T) {
	const declarations = `asm
  function jsCall(x) { return x+1; }
  const other = {base: 10, add(x) { return this.base+x; }};
end;
function Next(i:Integer):Integer; external 'jsCall';
function More(i:Integer):Integer; external 'other.add';
`
	t.Run("asm", func(t *testing.T) {
		checkJSInterop(t, declarations+`asm PrintLn(@Next(41)); PrintLn(@More(32)); end;`, "42\n42\n")
	})
	t.Run("stored", func(t *testing.T) {
		checkJSInterop(t, declarations+`type TNext = function(i:Integer):Integer;
var cb:TNext:=@Next;
var same:TNext:=@Next;
var otherFn:TNext:=@More;
PrintLn(cb(41));
PrintLn(otherFn(32));
asm PrintLn(@cb === @same); PrintLn(@cb === @otherFn); end;`, "42\n42\nTrue\nFalse\n")
	})
}

func TestJavaScriptDynamicArguments(t *testing.T) {
	t.Run("callback", func(t *testing.T) {
		checkJSInterop(t, `asm
  function GetDoIt() { return {DoIt: function(f) {f('hello')} } }
end;
function GetDoIt : Variant; external;
procedure SayIt(s : String); begin PrintLn(s); end;
var v := GetDoIt;
v.DoIt(@SayIt);`, "hello\n")
	})
	t.Run("integer", func(t *testing.T) {
		checkJSInterop(t, `var v: Variant;
asm @v={DoIt: function(i) {PrintLn(i+1);}}; end;
v.DoIt(41);`, "42\n")
	})
	t.Run("invocation", func(t *testing.T) {
		checkJSInterop(t, `var v: Variant;
asm @v=(i, f) => PrintLn(f(i+1)+1); end;
function Twice(x:Integer):Integer; begin Result:=x*2; end;
var calls:=0;
function Source:Integer; begin Inc(calls); Result:=20; end;
v(Source(), @Twice);
PrintLn(calls);`, "43\n1\n")
	})
}

func TestJavaScriptHostLifetime(t *testing.T) {
	const receiver = `type TBase=class
  procedure Speak; virtual; begin PrintLn('called'); end;
  destructor Destroy; override; begin PrintLn('drop'); end;
end;
var o:=new TBase;
var cb:procedure := @o.Speak;
o:=nil;
`
	const slot = `type T = class(IInterface)
  destructor Destroy; override; begin PrintLn('drop'); end;
end;
var x:IInterface:=new T;
PrintLn('before');
`
	for _, tc := range []struct{ name, src, want string }{
		{"ordinary", receiver + "cb(); cb:=nil;", "called\ndrop\n"},
		{"host", receiver + "asm @cb(); end; cb:=nil;", "called\ndrop\n"},
		{"retained", receiver + `asm globalThis.saved = @cb; PrintLn(globalThis.saved === @cb); end;
cb:=nil; asm globalThis.saved(); end;`, "True\ncalled\ndrop\n"},
		{"throwing", receiver + `asm @cb(); throw new Error('test'); end;`,
			"Errors >>>>\nRuntime Error: test\nResult >>>>\ncalled\ndrop\n"},
		{"clear", slot + `asm @x = null; end; PrintLn('after');`, "before\ndrop\nafter\n"},
		{"alias", slot + `var y:IInterface:=new T;
asm @x = @y; end;
y:=nil; PrintLn('after');`, "before\ndrop\nafter\ndrop\n"},
		{"element", slot + `var a:array of IInterface;
a.SetLength(1); a[0]:=x; x:=nil;
asm (@a)[0] = null; end; PrintLn('after');`, "before\ndrop\nafter\n"},
		{"resize", slot + `var a:array of IInterface;
a.SetLength(1); a[0]:=x; x:=nil;
asm (@a).length = 0; end; PrintLn('after');`, "before\ndrop\nafter\n"},
		{"delete", slot + `var a:array of IInterface;
a.SetLength(1); a[0]:=x; x:=nil;
asm delete (@a)[0]; end; PrintLn('after');`, "before\ndrop\nafter\n"},
		{"append", slot + `var a:array of IInterface;
a.SetLength(1); asm (@a).push(@x); end;
x:=nil; PrintLn('after');`, "before\nafter\ndrop\n"},
		{"copy", `type TA = array[0..0] of Integer;
var a,b: TA; a[0]:=41;
asm @b = @a; end;
a[0]:=5; PrintLn(b[0]);`, "41\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkJSInterop(t, tc.src, tc.want) })
	}
}

func TestJavaScriptControlTransfers(t *testing.T) {
	const source = `type T = class(IInterface)
  destructor Destroy; override; begin PrintLn('drop'); end;
end;
var x:IInterface:=new T;
for var i:=0 to 0 do begin
  asm `
	const end = ` end;
end;`
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": source + "return;" + end,
		"b.pas": source + "break;" + end,
		"c.pas": source + "continue;" + end,
		"z.pas": source + `function f() { return 'return'; }
for (let n=0;n<3;n++) { if (!n) continue; PrintLn(f()); break; }` + end,
		"z.txt": "return\ndrop\n",
	})
	for _, p := range []string{"CompilationNormal", fixtureconfig.DefaultJSProfile, "ExecutionOptimizedObfuscatedSmartLinked"} {
		t.Run(p, func(t *testing.T) {
			r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", p, 10*time.Second)
			if err != nil || r.Matched() != 1 || r.Scored() != 4 || len(r.Failed) != 3 {
				t.Fatalf("report=%+v err=%v", r, err)
			}
			for i, name := range []string{"a.pas", "b.pas", "c.pas"} {
				f := r.Failed[i]
				if f.Name != name || f.Stage != "backend" || !strings.Contains(f.Detail, "JavaScript") {
					t.Errorf("expected a JavaScript rejection for %s, got %+v", name, f)
				}
			}
		})
	}
}

func TestJavaScriptHostShadowing(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"position", `asm function $position() { PrintLn('wrong'); } end;
PrintLn(42); PrintLn('$position');`, "42\n$position\n"},
		{"record", `type TPoint = record x: Integer; end;
asm function $assign() { PrintLn('wrong'); } function $writable() { return null; } end;
var p,q:TPoint; p.x:=42; q:=p; PrintLn(q.x);`, "42\n"},
		{"routine", `function F:Integer;
begin
  asm var $callDepth=123; function $enter() { PrintLn('wrong'); } end;
  Result:=42;
end;
var total:=0; for var i:=1 to 1025 do total+=F(); PrintLn(total);`, "43050\n"},
		{"handler", `asm function $hostException() { PrintLn('wrong'); } end;
try asm throw new Error('test'); end;
except on e: Exception do PrintLn(e.Message); end;`, "test\n"},
		{"regex", `asm PrintLn('$'); end; PrintLn(HexToInt('2A'));`, "$\n42\n"},
		{"flow", `asm const $L0=9, $error=1, $pc=2, $dispatch=3; end;
for var i:=1 to 2 do begin
  try PrintLn(i); except PrintLn('wrong'); end;
end;`, "1\n2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkJSInterop(t, tc.src, tc.want) })
	}
}

func TestJavaScriptExternalScope(t *testing.T) {
	const imported = `asm function hostFn() { return 1; } end;
function ReadHost:Integer; external 'hostFn';
procedure Show; begin PrintLn(ReadHost()); end;
Show;
`
	const cleanup = `type T = class(IInterface)
  destructor Destroy; override; begin PrintLn('drop'); end;
end;
var x:IInterface:=new T;
`
	for _, tc := range []struct{ name, src, want string }{
		{"branch", imported + `if True then begin
  asm const hostFn=()=>2; end; PrintLn(ReadHost()); Show;
end;
Show;`, "1\n2\n1\n1\n"},
		{"loop", imported + `for var i:=2 to 3 do begin
  asm const hostFn=()=>@i; end; PrintLn(ReadHost());
end;
Show;`, "1\n2\n3\n1\n"},
		{"exception", imported + `try
  asm const hostFn=()=>2; end; PrintLn(ReadHost());
  asm throw new Error('test'); end;
except Show; end;
Show;`, "1\n2\n1\n1\n"},
		{"routine", imported + `procedure Local;
begin
  asm const hostFn=()=>2; end;
  PrintLn(ReadHost()); Show;
end;
Local; Show;`, "1\n2\n1\n1\n"},
		{"cleanup", cleanup + imported + `x:=nil; Show;`, "1\ndrop\n1\n"},
		{"sibling", cleanup + imported + `x:=nil;
asm function other(hostFn) { PrintLn(hostFn); } other('other'); end;
Show;`, "1\ndrop\nother\n1\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { checkJSInterop(t, tc.src, tc.want) })
	}
}
