package equivalence

// OverloadReferences distinguishes the declaration captured by a delegate
// from an ordinary call with the same spelling and a different argument type.
func OverloadReferences() []Case {
	const signature = "type F=function(n:Float):String;\n"
	return []Case{
		{
			Name: "overloads/references",
			Source: signature + `function Pick(x:Integer): Integer; overload; forward;
function Pick(x:Float): String; overload; begin Result:='f'; end;
function Pick(x:Integer): Integer; begin Result:=2*x; end;
procedure UseIt(cb:F); begin Print(cb(2)); end;
var p:F:=@Pick; Print(p(3)); p:=Pick; Print(p(4)); Print(Pick(3));
p:=(Pick); Print(p(1)); p:=(@Pick); Print(p(2)); UseIt(Pick); UseIt(@Pick);`,
			Output: "ff6ffff",
		},
		{
			Name: "overloads/method-references",
			Source: signature + `type I=function(n:Integer):Integer;
type T=class
 n:Integer;
 function Pick(x:Integer): Integer; overload; begin Result:=n+x; end;
 function Pick(x:Float): String; overload; begin Result:='f'; end;
 procedure Run;
 begin var cb:F:=@Pick; Print(cb(1)); cb:=Pick; Print(cb(2)); end;
end;
var o:=new T; o.n:=4;
var p:F:=@o.Pick; Print(p(1)); p:=o.Pick; Print(p(1));
var q:I:=o.Pick; Print(q(1)); q:=@o.Pick; Print(q(2)); Print(o.Pick(3)); o.Run;`,
			Output: "ff567ff",
		},
		{
			Name: "overloads/class-references",
			Source: signature + `type T=class
 class function Pick(x:Integer): Integer; overload; begin Result:=x; end;
 class function Pick(x:Float): String; overload; begin Result:=ClassName; end;
end;
var p:F:=@T.Pick; Print(p(1)); p:=T.Pick; Print(p(1)); Print(T.Pick(3));`,
			Output: "TT3",
		},
		{
			Name: "overloads/unit-references",
			Units: map[string]string{"U.pas": `unit U; interface
function Pick(x:Integer): Integer; overload;
function Pick(x:Float): String; overload;
implementation
function Pick(x:Float): String; begin Result:='u'; end;
function Pick(x:Integer): Integer; begin Result:=x; end;
end.`},
			Source: "uses U;\n" + signature + `procedure UseIt(cb:F); begin Print(cb(2)); end;
var p:F:=U.Pick; Print(p(1)); p:=@Pick; Print(p(1)); Print(U.Pick(3));
p:=@U.Pick; Print(p(1)); UseIt(U.Pick);`,
			Output: "uu3uu",
		},
	}
}
