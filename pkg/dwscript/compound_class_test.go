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
