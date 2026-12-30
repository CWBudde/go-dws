//go:build filterbrowser

package filtertest

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/cwbudde/go-dws/internal/filter"
)

// Exercise the actual template compiler and page, including any ordinary
// JavaScript between blocks. A failed stage never supplies an empty result.
func checkScripts(t *testing.T, drivers []driver) {
	t.Helper()
	checkScriptsWith(t, drivers, filter.Options{})
}

func checkScriptsWith(t *testing.T, drivers []driver, opts filter.Options) {
	t.Helper()
	var pages []string
	var prefixes []string
	var ready []driver
	for _, d := range drivers {
		run, messages, err := compileDriver(d, opts)
		if err != nil {
			t.Run(d.name, func(t *testing.T) { t.Fatal(d.compare("compile", "", err)) })
			continue
		}
		html, err := run()
		if err != nil {
			t.Run(d.name, func(t *testing.T) { t.Fatal(d.compare("template", "", err)) })
			continue
		}
		pages = append(pages, html)
		ready = append(ready, d)
		prefix := ""
		if len(messages) > 0 {
			prefix = "Errors >>>>\n" + strings.Join(messages, "\n") + "\nResult >>>>\n"
		}
		prefixes = append(prefixes, prefix)
	}
	if len(pages) == 0 {
		t.Fatal("no browser scripts compiled")
	}
	got, err := observe(t.Context(), pages, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range ready {
		t.Run(d.name, func(t *testing.T) {
			r := got[i]
			var problem error
			if r.Error != "" {
				problem = errors.New(r.Error)
			}
			if err := d.compare("browser", prefixes[i]+r.Body, problem); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestJSFilterScripts(t *testing.T) {
	checkScripts(t, inventory(t, "JSFilterScripts", jsNames))
}

func TestBrowserOptimizations(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts filter.Options
	}{
		{"ordinary", filter.Options{}},
		{"optimize", filter.Options{Optimize: true}},
		{"smart link", filter.Options{SmartLink: true}},
		{"combined", filter.Options{Optimize: true, SmartLink: true}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkScriptsWith(t, []driver{linkedPage}, tc.opts) })
	}
}

func TestBrowserPromiseOrder(t *testing.T) {
	bothProfiles(t, checkPromiseOrder)
}

func checkPromiseOrder(t *testing.T, opts filter.Options) {
	t.Helper()
	const host = `<body><script>
		let resolve, finish;
		const word = new Promise(r=>resolve=r);
		globalThis.testSettled = new Promise(r=>finish=r);
		function Print(n){document.body.append(n+'|')}
		function Fetch(){return word}
		function Reject(){return Promise.reject(new Error("broken"))}
		<%pas2js
			function Fetch:Variant; external;
			procedure Finish; external 'finish';`
	const end = `%>resolve('after');</script></body>`
	cases := []struct{ name, source, before, after string }{
		{"order", `
			async procedure Work;
			begin
				Print('before');
				var value:=await Fetch();
				Print(value);
				Finish;
			end;
			Work;
			Print('sync');
		`, "before|sync|", "before|sync|after|"},
		{"await result", `
			async function Two:Integer;begin Result:=2;end;
			async procedure Work;
			begin
				var value:=await (Two());
				Print(value+1);
				Finish;
			end;
			Work();
			Print('sync');
		`, "sync|", "sync|3|"},
		{"rejection", `
			function Reject:Variant;external;
			async procedure Work;
			begin
				try
					var value:=await Reject();
					Print(value);
				except
					on E:Exception do Print(E.Message);
				end;
				Finish;
			end;
			Work;
		`, "", "Error, broken|"},
		{"pending calls are not recursion", `
			var done:=0;
			async function Word:String;
			begin
				Result:=String(await Fetch());
			end;
			async procedure Work;
			begin
				var value:=await Word();
				Inc(done);
				if done=1030 then begin Print(value); Finish; end;
			end;
			for var i:=1 to 1030 do Work;
			Print(done);
		`, "0|", "0|after|"},
	}
	var pages []string
	for _, tc := range cases {
		page, err := renderWith(driver{name: tc.name, source: host + tc.source + end}, opts)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		pages = append(pages, page)
	}
	got, err := observePages(t.Context(), pages, 5*time.Second, true)
	if err != nil {
		t.Fatal(err)
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got[i].Body != tc.before || got[i].Settled != tc.after || got[i].Error != "" {
				t.Fatalf("got %+v, want %q then %q", got[i], tc.before, tc.after)
			}
		})
	}
}

func TestBrowserCallbacks(t *testing.T) {
	checkScripts(t, []driver{
		{"independent counters", `<script>function Print(n){document.write(n,'|')}
		<%pas2js type Counter=function:Integer;
			function Make(n:Integer):Counter;
			begin
				function Next:Integer;begin n+=1;Result:=n;end;
				Result:=@Next;
			end;
			var a:=Make(0); var b:=Make(10); Print(a()); Print(b()); Print(a());
		%></script>`, "1|11|2|"},
		{"page holds callback", `<script>let held;
		function Save(f){held=f}
		<%pas2js procedure Save(f:function(n:Integer):Integer);external;
			procedure Build(n:Integer);
			begin
				Save(lambda (x:Integer):Integer n+=x;Result:=n;end);
				n+=1;
			end;
			Build(3);
		%>document.write(held(2),'|',held(3))</script>`, "6|9"},
		{"typed round trip", `<script>function Print(n){document.write(n,'|')}
		const inc=x=>x+1;
		<%pas2js type TFunc=function(n:Integer):Integer;
			var v external 'inc':Variant; var f:TFunc:=v;
			Print(f(2)); Print(Variant(@f)=v);
		%></script>`, "3|true|"},
		{"callback reads global", `<script>let held;
		function Save(f){held=f}
		<%pas2js
			type T=class n:Integer;end;
			var o:=new T; o.n:=8;
			procedure Save(f:function:Integer);external;
			function ReadIt:Integer;begin Result:=o.n;end;
			Save(@ReadIt);
		%>document.write(held())</script>`, "8"},
	})
}

func TestJSBlockOrder(t *testing.T) {
	checkScripts(t, []driver{
		{"separate tags", `<script>function Print(n){document.write(n)}
  <%pas2js var n:=1; Print(n) %></script>+<script>
  <%pas2js n+=2; Print(n) %></script>`, "1+3"},
		{"adjacent", `<script>function Print(n){document.write(n)}
  <%pas2js %><%pas2js Print(2)%><%pas2js%><%pas2js Print(3)%></script>`, "23"},
		{"terminator", `<script>function Print(s){document.write(s.length)}
  <%pas2js Print('</ScRiPt>'); %></script>`, "9"},
		{"host", `<script>function Print(n){document.write(typeof n)}
  function PrintLn(n){document.write('line'+n)}
  <%pas2js Print(3);Print(True);PrintLn(42) %></script>`, "numberbooleanline42"},
	})
}

func TestPageBindings(t *testing.T) {
	checkScripts(t, []driver{
		{"lexical alias", `<script>let g_local=7; function Print(n){document.write(n)}
		<%pas2js var local:=3; var alias external 'g_local':Integer;
			Print(alias); alias+=local; %>Print(g_local)</script>`, "710"},
		{"method context", `<script>const thing={n:12, get(){return this.n}};
		function Print(n){document.write(n)}
		<%pas2js function readIt:Integer; external 'thing.get'; Print(ReadIt()); %></script>`, "12"},
		{"property keys", `<script>const data={Before:4};
		<%pas2js type T=class external
			property P:Integer read external 'Before' write external 'After';
		end;
		var o external 'data':T;
		o.p:=o.P+3; %>document.write(JSON.stringify(data))</script>`, `{"Before":4,"After":7}`},
	})
}

func TestInlineJavaScript(t *testing.T) {
	checkScripts(t, []driver{
		{"literals", `<script><%pas2js
			var n:=1;
			asm
			// @absent end %>
			const x = {str: "a \" end @missing } %>"};
			/* end @n++ */
			@n += 3;
			document.write(x.str + @n);
			end; %></script>`, `a " end @missing } %>4`},
		{"script end", `<script><%pas2js asm document.write("</ScrIPt>".length); end; %></script>`, "9"},
		{"scope", `<script>function Print(n){document.write(n)}
			<%pas2js var n:=1; procedure Add; var n:=2; begin asm @N++; end; Print(n); end;
			Add; Print(n); %></script>`, "31"},
		{"routine value", `<script><%pas2js
			function Plus(n:Integer):Integer;begin Result:=n+1;end;
			asm document.write(@pLUS(7)); end; %></script>`, "8"},
	})
}

func TestBrowserDynamicValues(t *testing.T) {
	checkScripts(t, []driver{
		{"loop binding", `<script>function Print(n){document.write(n)}
		<%pas2js procedure Check;
		begin
			var obj:Variant:=new JObject; obj.first:=3; obj.second:=4;
			for var name in obj do begin
				var f := lambda (k:Integer):Integer
					for var name in [5] do Result := name+k;
				end;
				Print(name); Print(f(Integer(obj[name])));
			end;
		end;
		Check; %></script>`, "first8second9"},
		{"index once", `<script>function Print(n){document.write(n)}
		<%pas2js var v:Variant:=new JObject; var count:=0;
			function Key:String;begin Inc(count);Result:='key';end;
			v.key:=5; v[Key()]+=2; Print(count); Print(v.key); %></script>`, "17"},
		{"missing values", `<script>function Print(n){document.write(n,'|')}
		<%pas2js var v:Variant:=new JObject;
			Print(Defined(v.Absent)); Print(TypeOf(v.Absent));
			v.x:=null; Print(Defined(v.x)); Print(TypeOf(v.x)); Print(v.x); %></script>`, "false|undefined|true|object|null|"},
		{"live receiver", `<script>function Print(n){document.write(n, '|')}
		<%pas2js var v:Variant; asm @v={n:1, add(x){ this.n += x; return this }}; end;
		Print(v.add(3).add(5).n); Print(v.n); Print(v.add(0)=v); %></script>`, "9|9|true|"},
		{"typed view", `<script>function Print(n){document.write(n)}
		<%pas2js type Numbers=array of Integer;
			var v:Variant; asm @v=[3,4]; end; var a:=Numbers(v);
			a[1]:=7; Print(v[1]); v[0]:=8; Print(a[0]); %></script>`, "78"},
	})
}
