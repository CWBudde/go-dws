package js_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/backend/js"
)

func TestObfuscate_PrivateNamesAndSize(t *testing.T) {
	// Shadow both a DWScript global and names used by the Node runtime.
	// Keep the capture live across a mutation of the enclosing local.
	const src = `var process:=10;
function switch(process:Integer):Integer;
begin
  var HiddenAccumulator:=process;
  var let:=lambda(BigInt:Integer)=>HiddenAccumulator+BigInt;
  Inc(HiddenAccumulator);
  Result:=let(1);
end;
PrintLn(switch(40)); PrintLn(process);`
	m := checked(t, src, "")
	for _, rename := range []bool{false, true} {
		var n int
		for _, size := range []bool{false, true} {
			opts := js.Options{Obfuscate: rename, OptimizeForSize: size}
			code := emitWith(t, m, opts)
			t.Logf("obfuscate=%v size=%v bytes=%d", rename, size, len(code))
			if code != emitWith(t, m, opts) {
				t.Fatalf("%+v emitted different bytes", opts)
			}
			if strings.Contains(code, "fn_switch") == rename {
				t.Errorf("%+v private routine identifier", opts)
			}
			if size && len(code) >= n {
				t.Errorf("obfuscate=%v size optimization grew from %d to %d bytes", rename, n, len(code))
			}
			n = len(code)
			for _, ext := range []string{".cjs", ".mjs"} {
				execute(t, code, ext, "42\n10\n", "")
			}
		}
	}
}

func TestObfuscate_Bindings(t *testing.T) {
	for _, tc := range []struct{ name, src string }{
		{"published", `type TVisible=record published KeptName:Integer; end;
var item:TVisible;
item.KeptName:=42;
var obj:Variant;
asm @obj={}; end;
obj.Payload:=item;
asm PrintLn((@obj).Payload.KeptName); end;`},
		{"reserved", `asm globalThis.default = {value:41, run(n) { return this.value+n; }}; end;
function ReadHost(n:Integer):Integer; external 'default.run';
PrintLn(ReadHost(1));`},
		{"lexical shadow", `asm function parseInt(n) { return n+1; } end;
function ReadHost(n:Integer):Integer; external 'parseInt';
PrintLn(ReadHost(41));`},
		{"dotted", `asm globalThis.$write = {value:41, run(n) { return this.value+n; }}; end;
function ReadHost(n:Integer):Integer; external '$write.run';
PrintLn(ReadHost(1));`},
		{"routine", `asm globalThis['fn'+'_Hidden'] = n => n+1; end;
function Hidden(n:Integer):Integer; begin Result:=n-1; end;
function ReadHost(n:Integer):Integer; external 'fn_Hidden';
PrintLn(ReadHost(Hidden(42)));`},
		{"lexical runtime", `asm function $write(n) { return n+1; } end;
function ReadHost(n:Integer):Integer; external '$write';
PrintLn(ReadHost(41));`},
		{"lexical text", `asm const g_Host = 0; function $printText(n) { return n+1; } end;
function ReadHost(n:Integer):Integer; external '$printText';
PrintLn(ReadHost(41));`},
		{"lexical imports", `asm function $page(n) { return n+1; } end;
function ReadHost(n:Integer):Integer; external '$page';
PrintLn(ReadHost(41));`},
		{"lexical binding", `var i:Integer;
asm
  function $pageBinding() { return {}; }
  @i = 42;
end;
PrintLn(i);`},
		{"runtime", `asm globalThis.$write = n => n+1; end;
function ReadHost(n:Integer):Integer; external '$write';
PrintLn(ReadHost(41));`},
	} {
		for _, rename := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/obfuscate=%v", tc.name, rename), func(t *testing.T) {
				opts := js.Options{Optimize: true, SmartLink: true, Obfuscate: rename, OptimizeForSize: rename}
				code := linkHarness(t, tc.src, opts)
				if code != linkHarness(t, tc.src, opts) {
					t.Fatal("inconsistent binding emission")
				}
				for _, ext := range []string{".cjs", ".mjs"} {
					execute(t, code, ext, "42\n", "")
				}
			})
		}
	}
}

func TestObfuscate_Diagnostics(t *testing.T) {
	const src = `procedure HiddenProcedure;
begin
  raise Exception.Create('boom')
end;
try HiddenProcedure except on e:Exception do PrintLn(e.StackTrace) end;`
	m := checked(t, src, "")
	for _, opts := range []js.Options{{Obfuscate: true}, {Optimize: true, SmartLink: true, Obfuscate: true, OptimizeForSize: true}} {
		code := emitWith(t, m, opts)
		containsSymbols(t, code, []string{"HiddenProcedure"}, []string{"fn_HiddenProcedure"})
		for _, ext := range []string{".cjs", ".mjs"} {
			execute(t, code, ext, "HiddenProcedure [line: 3, column: 19]\n [line: 5, column: 5]\n", "")
		}
	}
}
