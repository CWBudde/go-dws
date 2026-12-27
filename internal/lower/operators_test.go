package lower_test

import "testing"

func TestLower_OperatorTargets(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"global", `type Item=class end; function Equal(a,b:Item):String;begin Result:='eq';end; operator =(Item,Item):String uses Equal; var i:Item; Print(i=i);`, "eq"},
		{"in", `type Item=class function Check(n:Integer):Boolean;begin Result:=n>2;end; class operator in Integer uses Check; end; var i:=new Item; Print(3 in i);`, "True"},
		{"compound", `type Item=class procedure Add(n:Integer);begin Print(n);end; class operator += Integer uses Add;end; type Child=class(Item) end; var i:=new Child; i+=5;`, "5"},
		{"with", `with a:=3,b:=2 do begin with c:=a*b do Print(c);Print(a);end;`, "63"},
		{"receiver", `type Item=class n:Integer=4; procedure Run; virtual; destructor Destroy; override; begin Print('end');end;end; var i:=new Item; procedure Item.Run; begin i:=nil; Print(n);end; i.Run;`, "4end"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}
