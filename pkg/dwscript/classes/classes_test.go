package classes_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/classes"
)

func TestClassesGrantAndIsolation(t *testing.T) {
	engine := func(grant bool) *dwscript.Engine {
		t.Helper()
		var caps dwscript.Capabilities
		if grant {
			caps.HostUnits = []string{"classes"}
		}
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(caps))
		if err != nil {
			t.Fatal(err)
		}
		if err = classes.Register(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	compiler := engine(false)
	p, err := compiler.Compile(`uses Classes;
 Print('start:');
 var a:=TStringBuilder.Create; var b:=TStringBuilder.Create;
 a.Append('x'); b.Append('y'); var snapshot:=a.ToString;
 a.Clear; a.Append('z');
 var s:=TStrings.Create; s+=snapshot; s+=b.ToString; s+=a.ToString;
 Print(s.CommaText);`)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := compiler.Run(p); err == nil || !strings.Contains(err.Error(), "Classes") || r != nil && r.Output != "" {
		t.Fatalf("ungranted run: %+v, %v", r, err)
	}
	for range 2 {
		if r, err := engine(true).Run(p); err != nil || r.Output != "start:x,y,z" {
			t.Fatalf("granted run: %+v, %v", r, err)
		}
	}
	for _, source := range []string{"TStrings.Create.LoadFromFile('x');", "TStrings.Create.SaveToFile('x');", "Print(ParseComma('a,b'));", "TStringBuilder.Create.Append(1,2);"} {
		if _, err := compiler.Compile(source); err == nil {
			t.Errorf("compiled %s", source)
		}
	}
}

func TestClassesEdit(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"Classes"}}))
	if err != nil {
		t.Fatal(err)
	}
	if err = classes.Register(e); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, source, want string }{
		{"empty", `PrintLn(s.CommaText=''); s.CommaText:=''; Print(s.Count);`, "True\n0"},
		{"quotes", `s.CommaText:='  "é "" e" , a,'; PrintLn(s[0]); Print(s.CommaText);`, "é \" e\n\"é \"\" e\",a,"},
		{"line break", `s.Text:=#13#10#10'test'#0'other'; PrintLn(s.Count); Print(s.CommaText);`, "3\n,,test"},
		{"move", `s.CommaText:='c,a,b'; s.Move(0,2); PrintLn(s.CommaText); s.Move(2,1); Print(s.CommaText);`, "a,b,c\na,c,b"},
		{"names", `s.Add('Mé=Été'); s.Add('no name'); PrintLn(s.Values['mé']); s.ValueFromIndex[0]:='été';
 PrintLn(s[0]); PrintLn(s.Names[1]=''); s.Values['missing']:=''; Print(s.Count);`, "Été\nMé=été\nTrue\n2"},
		{"sorted insertion", `s.Sorted:=True; s.Add('z'); s.Add('A'); s.Add('a'); s.Add('B'); PrintLn(s.CommaText);
 s.CaseSensitive:=True; s.Add('a'); PrintLn(s.CommaText); PrintLn(s.IndexOf('a'));
 try s.Insert(0,'first'); except Print('caught'); end;`, "A,B,z\nA,B,a,z\n2\ncaught"},
		{"out of range", `try s.Insert(4294967296,'x'); except on e:Exception do Print(e.Message); end;
 Print(s.Count);`, "List index out of bounds (4294967296)0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := e.Eval("var s:=TStringList.Create; " + tc.source)
			if err != nil || r.Output != tc.want {
				t.Fatalf("got %+v, %v, want %q", r, err, tc.want)
			}
		})
	}
}
