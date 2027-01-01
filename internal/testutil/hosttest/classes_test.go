package hosttest

import (
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/classes"
)

func runClasses(d driver) result {
	e, err := offline([]string{"Classes"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := classes.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestClassesStrings(t *testing.T) {
	requireDriver := func(t *testing.T, d driver) {
		t.Helper()
		if got := runClasses(d); got.state != matched {
			t.Fatalf("%s: %s", got.state, got.detail)
		}
	}
	t.Run("control", func(t *testing.T) { requireDriver(t, driver{source: "Print(VarToStr(3.14));", want: "3.14"}) })
	for _, name := range []string{"TStringBuilder", "TStrings", "TStrings2", "TStrings_in", "TStrings_names", "inference"} {
		t.Run(name, func(t *testing.T) { requireDriver(t, fixture(t, "ClassesLib/"+name)) })
	}
}

func TestClassesStringOperations(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"builder", `var a:=TStringBuilder.Create; var b:=a.Append('é').Append('😀');
PrintLn(a=b); PrintLn(b.Length); a.Clear; b+=42; Print(a.ToString);`, "True\n6\n42"},
		{"line endings", `var s:=TStrings.Create;
s.Text := 'one'#13#10#10'two'#13'three'#10;
PrintLn(s.Count); PrintLn(s.Text='one'#13#10#13#10'two'#13#10'three'#13#10);
s.Text:=''; PrintLn(s.Count); Print(s.Text='');`, "4\nTrue\n0\nTrue"},
		{"quoted fields", `var s:=TStrings.Create;
s.CommaText:='  "a b" , "c,d","e""f",,g h,';
PrintLn(s.Count); PrintLn(s[2]); PrintLn(s.CommaText);
s.Clear; s.Add(''); PrintLn(s.CommaText);
s.CommaText:='"a'#10'b"'; Print(s[0]='a'#10'b');`, "7\ne\"f\n\"a b\",\"c,d\",\"e\"\"f\",,g,h,\n\"\"\nTrue"},
		{"lookup and assignment", `var s:=TStringList.Create; s.Add('Hello'); s.Insert(0,'n=a=b');
PrintLn(s.Values['N']); PrintLn(s.IndexOfName('n')); PrintLn(s.IndexOf('HELLO')); PrintLn(s.Values['missing']);
s.CaseSensitive:=True; PrintLn(s.IndexOfName('N')); s.Values['n']:='';
s[0]:='New'; Print(s.Strings[0]);`, "a=b\n0\n1\n\n-1\nNew"},
		{"sort and find", `var s:=TStringList.Create; s.CommaText:='z,A,b'; s.Sort; PrintLn(s.CommaText);
s.Sorted:=True; PrintLn(s.Add('a')); s.Add('C'); PrintLn(s.CommaText);
var i:Integer; PrintLn(s.Find('c',i)); PrintLn(i); PrintLn(s.Find('e',i)); PrintLn(i);
s.Duplicates:=dupAccept; s.Add('b'); PrintLn(s.Count);
s.Duplicates:=dupError;
try s.Add('b'); except on e:Exception do PrintLn(e.Message); end;
try s[0]:='X'; except on e:Exception do PrintLn(e.Message); end;
Print(s.CommaText);`, "A,b,z\n0\nA,b,C,z\nTrue\n2\nFalse\n3\n5\nList does not allow duplicates\nList operation not allowed when sorted\nA,b,b,C,z"},
		{"bounds", `var s:=TStrings.Create; s.Add('a');
try Print(s[-1]); except on e:Exception do PrintLn(e.Message); end;
try s.Delete(1); except on e:Exception do PrintLn(e.Message); end;
try s[1]:='b'; except on e:Exception do PrintLn(e.Message); end;
try s.Exchange(0,2); except on e:Exception do PrintLn(e.Message); end;
Print(s[0]);`, "List index out of bounds (-1)\nList index out of bounds (1)\nList index out of bounds (1)\nList index out of bounds (2)\na"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := runClasses(driver{source: tc.source, want: tc.want}); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}
