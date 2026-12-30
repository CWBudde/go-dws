//go:build filterbrowser

package filtertest

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/filter"
)

func bothProfiles(t *testing.T, run func(*testing.T, filter.Options)) {
	t.Helper()
	t.Run("ordinary", func(t *testing.T) { run(t, filter.Options{}) })
	t.Run("release", func(t *testing.T) { run(t, filter.Options{Release: true}) })
}

// Each pair checks a host/guest boundary in both readable and minified code.
func TestBrowserInterop(t *testing.T) {
	const pre = `<script>function Print(x){document.write(String(x),"|")}`
	const end = `%></script>`
	pages := []driver{
		{"external root", pre + `class A{} <%pas2js type T=class external 'A' end;
			var o:=new T; Print(o is T); Print(o is TObject);
			var obj:=new TObject; Print(obj is TObject);` + end, "Errors >>>>\nWarning: Incompatible types: \"T\" and \"TObject\" [line: 2, column: 41]\nResult >>>>\ntrue|false|true|"},
		{"indexed call", pre + `<%pas2js
			var calls:=0;
			function Key:String;begin Inc(calls);Result:='f';end;
			var v:Variant; asm @v={n:1,f(x){return this.n+=x},F(){return this.n+10}}; end;
			Print(v[Key()](2)); Print(v.F()); Print(v['f'](4)); Print(calls);` + end, "3|13|7|1|"},
		{"dynamic call chain", pre + `<%pas2js
			var v:Variant; asm @v={n:2, make(){return (x)=>this.n+x}}; end;
			Print(v['make']()(5)); Print(v.make()(4));` + end, "7|6|"},
		{"nested sequence", pre + `<%pas2js begin Print('a'); %>Print('b');<%pas2js Print('c');end; ` + end, "a|b|c|"},
		{"nested scope", pre + `<%pas2js var n:=1; begin var m:=2;begin Print(n); %>Print('b');<%pas2js Print(m); end; %>Print('d');<%pas2js end; Print(n);` + end, "1|b|2|d|1|"},
		{"inherited constructor", pre + `class A{constructor(n){Print(typeof n);Print(n);this.value=n}}
   <%pas2js type T=class external 'A'
     value:Integer;
     constructor Create(n:Integer);
   end;
   type U=class(T) y:Integer:=4;end;
   var o:=new U(7); Print(o.value+o.y); Print(o is T); Print(o is U);` + end, "number|7|11|true|true|"},
		{"mixed array views", pre + `<%pas2js
    var v:Variant; asm @v=[1,2]; end;
    type Numbers=array of Integer;
    type Floats=array of Float;
    var a:=Numbers(v); var f:=Floats(v); Print(a[0]+1); Print(f[0]+1.5);
    a[0]:=4; Print(f[0]+1.5); f[1]:=6; Print(a[1]+1);
    asm Print(@a===@v); Print(@f===@v); end;
   ` + end, "2|2.5|5.5|7|true|true|"},
		{"page shadows", pre + `let g_local=7; <%pas2js var local:=9; asm Print(g_local); Print(@local); end;` + end, "7|9|"},
		{"asm shadows", pre + `<%pas2js var n:=9; asm const g_n = 3; Print(@n); Print(g_n); end;` + end, "9|3|"},
		{"private record", pre + `<%pas2js var v:Variant:=new JObject;
   v.x:=record visible:=2; private secret:=4; public other:=8; published ok:=1;end;
   asm Print(JSON.stringify(@v)); end;` + end, `{"x":{"ok":1,"visible":2}}|`},
		{"fractional cast", pre + `<%pas2js
     var v:Variant:=12.3;Print(Integer(v));v:=-12.7;Print(Integer(v));v:=12.5;Print(Integer(v));v:=13.5;Print(Integer(v));
   ` + end, "12|-13|12|14|"},
		{"interpolation", pre + "<%pas2js var n:=7; asm Print(`a${@n}b`); Print(`\\${@n}`); Print(`${({val:`${@n+2}`}).val}`); end;" + end, "a7b|${@n}|9|"},
	}
	bothProfiles(t, func(t *testing.T, opts filter.Options) { checkScriptsWith(t, pages, opts) })
}
