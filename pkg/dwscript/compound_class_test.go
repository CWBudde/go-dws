package dwscript

import "testing"

func TestCompoundClassOperator(t *testing.T) {
	const bag = `type TBag = class
   Text: String;
   function Push(s: String): Integer;
   begin
      Text := Text + s;
      Result := Length(Text);
   end;
   class operator += String uses Push;
 end;
 `
	for _, tc := range []struct{ name, source, want string }{
		{"procedure control", `type TCounter = class
   N: Integer;
   procedure IncBy(i: Integer); begin N := N + i; end;
   class operator += Integer uses IncBy;
 end;
 var c:=TCounter.Create; c += 1; c += 2; Print(c.N);`, "3"},
		{"discard index", bag + `var b:=TBag.Create; var alias:=b;
 b += 'x'; b += 'y'; Print(b=alias); Print(b.Text);`, "Truexy"},
		{"no property write", bag + `type TBox=class
   Bag:TBag;
   procedure Store(b:TBag); begin Print('write'); Bag:=b; end;
   property Items:TBag read Bag write Store;
 end;
 var box:=TBox.Create; box.Bag:=TBag.Create; box.Items += 'x'; Print(box.Bag.Text);`, "x"},
		{"preserve rebind", `type TCounter=class
    procedure Add(i:Integer);
    class operator += Integer uses Add;
 end;
 var c:=TCounter.Create;
 procedure TCounter.Add(i:Integer); begin c:=nil; end;
 c+=1; Print(c=nil);`, "True"},
		{"variant fallback", `type TBuilder=class
   procedure AnyValue(v:Variant); begin Print(VarToStr(v)); end;
   procedure Word(s:String); begin Print('word'); end;
   class operator += Variant uses AnyValue;
   class operator += String uses Word;
 end;
 var b:=TBuilder.Create; b+=42; b+='abc'; b+=3.14;`, "42word3.14"},
		{"nearest variant", bag + `type TChild=class(TBag)
   function Store(v:Variant):Integer; begin Text:='child'; Result:=0; end;
   class operator += Variant uses Store;
 end;
 var b:=TChild.Create; b+='abc'; Print(b.Text);`, "child"},
		{"indexed receiver", bag + `var a:array of TBag; a.Add(TBag.Create);
 var reads:=0; function Idx:Integer; begin Inc(reads); Result:=0; end;
 a[Idx()] += 'x'; Print(reads); Print(a[0].Text);`, "1x"},
		{"exception", bag + `type TChild=class(TBag)
   function Fail(i:Integer):Integer; begin raise Exception.Create('stop'); end;
   class operator += Integer uses Fail;
 end;
 var b:=TChild.Create;
 try b+=1; except on e:Exception do Print(e.Message); end;
 b+='ok'; Print(b.Text);`, "stopok"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, check := range []bool{true, false} {
				t.Run(map[bool]string{true: "checked", false: "unchecked"}[check], func(t *testing.T) {
					e := unitEngine(t, WithTypeCheck(check))
					hostOutput(t, e, tc.source, tc.want)
				})
			}
		})
	}
}

func TestCompoundClassOperatorStaticTarget(t *testing.T) {
	const types = `type TBase=class
   procedure Add(i:Integer); begin Print('base'); end;
   class operator += Integer uses Add;
 end;
 type TChild=class(TBase)
   procedure Other(v:Variant); begin Print('child'); end;
   class operator += Variant uses Other;
 end;
 `
	for _, tc := range []struct{ name, source string }{
		{"field control", `type TBox=class Item:TBase; end; var x:=TBox.Create; x.Item:=TChild.Create; x.Item+=1;`},
		{"variable", `var item:TBase; item:=TChild.Create; item+=1;`},
		{"parameter", `procedure Push(item:TBase);begin item+=1; end; Push(TChild.Create);`},
		{"var parameter", `procedure Push(var item:TBase);begin item+=1; end; var b:TBase; b:=TChild.Create; Push(b);`},
		{"implicit field", `type TBox=class Item:TBase; procedure Push; begin Item+=1; end; end;
 var x:=TBox.Create; x.Item:=TChild.Create; x.Push;`},
		{"property", `type TBox=class FItem:TBase; property Item:TBase read FItem write FItem; end;
 var x:=TBox.Create; x.Item:=TChild.Create; x.Item+=1;`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hostOutput(t, unitEngine(t), types+tc.source, "base")
			hostOutput(t, unitEngine(t, WithTypeCheck(false)), types+tc.source, "child")
		})
	}
	noHostCompile(t, unitEngine(t), types+`var item:TBase; item:=TChild.Create; item+='text';`)
	// The declaration selects the operator, but the selected method can
	// itself be virtual.
	hostOutput(t, unitEngine(t), `type TBase=class
   procedure Add(i:Integer); virtual; begin Print('base'); end;
   class operator += Integer uses Add;
 end;
 type TChild=class(TBase)
   procedure Add(i:Integer); override; begin Print('override'); end;
   procedure Other(v:Variant); begin Print('child'); end;
   class operator += Variant uses Other;
 end;
 var item:TBase; item:=TChild.Create; item+=1;`, "override")
}

func TestCompoundClassOperatorLifetime(t *testing.T) {
	const item = `type TItem=class
    function Push(n:Integer): Integer; begin Print('push '); Result:=n; end;
    class operator += Integer uses Push;
    destructor Destroy; override; begin Print('drop '); end;
 end;
 `
	const variable = `var a:=TItem.Create;
 function Arg:Integer; begin a:=nil; Print('arg '); Result:=1; end;
 `
	for _, tc := range []struct{ name, source, want string }{
		{"method control", variable + `a.Push(Arg());`, "arg push drop end"},
		{"variable", variable + `a+=Arg();`, "arg push drop end"},
		{"field", `type TBox=class Item:TItem; end;
 var x:=TBox.Create; x.Item:=TItem.Create;
 function Arg:Integer; begin x.Item:=nil; Print('arg '); Result:=1; end;
 x.Item+=Arg();`, "arg push drop end"},
		{"array", `var arr:array of TItem; arr.Add(TItem.Create);
 function Arg:Integer; begin arr[0]:=nil; Print('arg '); Result:=1; end;
 arr[0]+=Arg();`, "arg push drop end"},
		{"reference", variable + `procedure Invoke(var it:TItem);begin it+=Arg(); end; Invoke(a);`, "arg push drop end"},
		{"failed argument", `var a:=TItem.Create;
 function Arg:Integer; begin a:=nil; Print('arg '); raise Exception.Create('stop'); end;
 try a+=Arg(); except Print('caught '); end;`, "arg drop caught end"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := item + tc.source + ` Print('end');`
			for _, check := range []bool{true, false} {
				hostOutput(t, unitEngine(t, WithTypeCheck(check)), source, tc.want)
			}
		})
	}
}
