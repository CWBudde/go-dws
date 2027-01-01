package hosttest

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript/classes"
	"github.com/cwbudde/go-dws/pkg/dwscript/ziplib"
)

func runClasses(d driver) result {
	e, err := offline([]string{"Classes", "System.Zip"})
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := classes.Register(e); err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	if err := ziplib.Register(e); err != nil {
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

func TestClassesObjects(t *testing.T) {
	for _, name := range []string{"subclass1", "TList", "TStrings_objects", "contained"} {
		t.Run(name, func(t *testing.T) {
			if got := runClasses(fixture(t, "ClassesLib/"+name)); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

const tracedItem = `type TItem=class
   ID:String;
   constructor Create(tag:String); begin ID:=tag; end;
   destructor Destroy; override; begin Print('-'+ID); end;
   function LabelText:String; virtual; begin Result:=ID; end;
end;
type TDerived=class(TItem)
   function LabelText:String; override; begin Result:='sub'+ID; end;
end;
`

func TestClassesObjectLifetime(t *testing.T) {
	for _, tc := range []struct{ name, source, want string }{
		{"control", "var a:=TDerived.Create('A'); Print(a.LabelText); a:=nil; Print('done');", "subA-Adone"},
		{"list ownership", `var a:=TList.Create; a+=TItem.Create('A'); a.Add(TItem.Create('B'));
 Print(a.Count); a.Delete(0); Print(a.Count); a[0]:=TItem.Create('C'); Print('r');
 a.Add(a[0]); Print(a.Remove(a[0])); Print(a.Count); a.Clear; Print('c');
 a+=TItem.Create('D'); Print('end');`, "2-A1-Br01-Ccend-D"},
		{"list identity", `var a:=TList.Create; var b:=TDerived.Create('B'); var c:=TDerived.Create('B');
 a.Add(b); a.Insert(0,nil); Print(a[0]=nil); Print(a[1]=b); Print(a.IndexOf(c)); Print(a.Remove(c));
 Print((a.Items[1] as TItem).LabelText); Print(b in a); Print(c not in a);
 a[1]:=a[1]; a-=b; Print(a.Count); a.Free; Print('free'); b:=nil; c:=nil;`, "TrueTrue-1-1subBTrueTrue1free-B-B"},
		{"nil operators", `var a:=TList.Create; a+=nil; Print(nil in a); Print(a.IndexOf(nil)); a-=nil; Print(nil not in a);`, "True0True"},
		{"strings ownership", `var a:=TStringList.Create; a.AddObject('c',TItem.Create('C')); a.AddObject('b',TDerived.Create('B'));
 a.Add('a'); a.Sort; Print(a.CommaText); Print(a.IndexOfObject(nil));
 Print((a.Objects[1] as TItem).LabelText); a.Exchange(1,2); a.Move(1,0); Print(a[0]);
 a.Objects[0]:=TItem.Create('D'); Print('r'); a.Delete(2); Print('d');
 a.Text:='next'; Print(a.Objects[0]=nil); a.Objects[0]:=TItem.Create('E'); a.Free; Print('end');`, "a,b,c0subBc-Cr-Bd-DTrue-Eend"},
		{"sorted objects", `var a:=TStringList.Create; a.Sorted:=True; a.AddObject('a',TItem.Create('A'));
 a.AddObject('A',TItem.Create('B')); Print((a.Objects[0] as TItem).ID);
 a.Sorted:=False; a[0]:='b'; Print(a.IndexOfObject(a.Objects[0])); a.Clear; Print('end');`, "-BA0-Aend"},
		{"shared owners", `var a:=TList.Create; var b:=TStringList.Create;
 a.Add(TItem.Create('X')); b.AddObject('one',a[0]); b.AddObject('two',a[0]);
 a.Free; Print('a'); b.Delete(0); Print('b'); b.Objects[0]:=b.Objects[0];
 Print((b.Objects[0] as TItem).ID); b.Clear; Print('c');`, "abX-Xc"},
		{"destructor reads replacement", `var a:=TStrings.Create;
 type TWatcher=class
    destructor Destroy; override;
    begin
       Print(a.Count); Print((a.Objects[0] as TItem).ID);
    end;
 end;
 a.AddObject('old',TWatcher.Create); a.Objects[0]:=TItem.Create('Y');
 Print('r'); a.Free; Print('end');`, "1Yr-Yend"},
		{"teardown on exception", `procedure Fail;
 begin
   var a:=TList.Create; a+=TItem.Create('F');
   raise Exception.Create('stop');
 end;
 try Fail; except Print('caught'); end;`, "-Fcaught"},
		{"object bounds", `var a:=TList.Create; var b:=TStrings.Create;
 try Print(a[0]=nil); except on e:Exception do Print(e.Message); end;
 try b.Objects[-1]:=nil; except on e:Exception do Print(e.Message); end;
 Print(a.Count); Print(b.Count);`, "List index out of bounds (0)List index out of bounds (-1)00"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := runClasses(driver{source: tracedItem + tc.source, want: tc.want}); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

func TestClassesCompression(t *testing.T) {
	for _, name := range []string{"TStringBuilder", "deflate_compressor", "zip_in_memory"} {
		t.Run(name, func(t *testing.T) {
			if got := runClasses(fixture(t, "ClassesLib/"+name)); got.state != matched {
				t.Fatalf("%s: %s", got.state, got.detail)
			}
		})
	}
}

func TestClassesCompressionByteMismatch(t *testing.T) {
	d := fixture(t, "ClassesLib/deflate_compressor")
	d.want = strings.Replace(d.want, "CB48CDC9C9CF20850000", "CB48CDC9C9CF20850001", 1)
	if got := runClasses(d); got.state != mismatch || !strings.Contains(got.detail, "CB48CDC9C9CF20850000") {
		t.Fatalf("expected visible byte mismatch: %+v", got)
	}
}

func TestClassesBuilderSurvivesArgument(t *testing.T) {
	for _, call := range []string{"b.Append(Arg());", "b+=Arg();"} {
		src := `var b:=TStringBuilder.Create;
   function Arg:Integer; begin b:=nil; Print('arg '); Result:=42; end; ` + call + ` Print(b=nil);`
		if got := runClasses(driver{source: src, want: "arg True"}); got.state != matched {
			t.Errorf("%s: %s %s", call, got.state, got.detail)
		}
	}
}
