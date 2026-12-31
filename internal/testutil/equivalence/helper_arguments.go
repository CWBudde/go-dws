package equivalence

// HelperArguments exercises arguments that need a shared parameter type, and
// checks evaluation after the compiler has picked a declaration.
func HelperArguments() []Case {
	const callback = "type F = function(i: Integer): Integer;\n"
	const open = "type H = helper for Integer\n"
	const calls = "end;\nvar n:=1;\n"
	const effects = `var count:=0;
function Receiver: Integer; begin Print('R'); Result:=5; end;
function Index: Integer; begin Print('I'); Result:=0; end;
function Next: Integer; begin count+=1; Print('L'); Result:=count; end;
`
	return []Case{
		{
			Name: "helper-args/common-callback",
			Source: callback + `function Fn(i: Integer): Integer; overload; begin Result:=2*i; end;
function Fn(s: String): Integer; overload; begin Result:=99; end;
` + open + ` function Pick(v:F; x:Integer):Integer; overload; begin Result:=v(x); end;
 function Pick(v:F; x:String):Integer; overload; begin Result:=v(4); end;
 function Run:Integer; begin Result:=Pick(Fn,7); end;
` + calls + `Print(n.Pick(Fn,3)); Print(H.Pick(n,@Fn,'a'));
Print(n.Pick((Fn),4)); Print(n.Pick((@Fn),5));
Print(n.Pick(lambda(i)=>i*2,6)); Print(n.Run());`,
			Output: "688101214",
		},
		{
			Name: "helper-args/conflicting-callback",
			Source: callback + "type G = function(s: String): Integer;\n" + open + ` function Pick(v:F):String; overload; begin Result:='I'; end;
 function Pick(v:G):String; overload; begin Result:='S'; end;
` + calls + `Print(n.Pick(lambda(i:Integer)=>i*2));
Print(H.Pick(n,lambda(s:String)=>Length(s))); Print(n.Pick(nil));`,
			Output: "ISI",
		},
		{
			Name: "helper-args/function-or-value",
			Source: `type F = function: Integer;
function Fn: Integer; begin Result:=2; end;
` + open + ` function Pick(v:F):String; overload; begin Result:='F'; end;
 function Pick(v:Integer):String; overload; begin Result:='I'; end;
` + calls + `Print(n.Pick(Fn)); Print(n.Pick(@Fn)); Print(n.Pick(Fn()));`,
			Output: "IFI",
		},
		{
			Name: "helper-args/common-nil-array",
			Source: `type T = class end;
type Items = array of Integer;
` + open + ` function Pick(t:T; a:Items; x:Integer):String; overload; begin Result:='I'+IntToStr(Length(a)); end;
 function Pick(t:T; a:Items; x:String):String; overload; begin Result:='S'+IntToStr(Length(a)); end;
` + calls + `Print(n.Pick(nil,[],1)); Print(H.Pick(n,nil,[],'x'));`,
			Output: "I0S0",
		},
		{
			Name: "helper-args/conflicting-nil-array",
			Source: `type A = class end; type B = class end;
` + open + ` function Pick(t:A):String; overload; begin Result:='A'; end;
 function Pick(t:B):String; overload; begin Result:='B'; end;
 function Items(a:array of Integer):String; overload; begin Result:='I'; end;
 function Items(a:array of String):String; overload; begin Result:='S'; end;
` + calls + `Print(n.Pick(nil)); Print(H.Pick(n,B.Create));
Print(n.Items([])); Print(H.Items(n,['s']));`,
			Output: "ABIS",
		},
		{
			Name: "helper-args/lazy-var",
			Source: effects + open + ` function Pick(var x:Integer; lazy y:Integer):Integer; overload;
 begin x+=Self; Result:=x+y+y; end;
 function Pick(var x:Integer; lazy y:String):Integer; overload;
 begin x+=1; Result:=x; end;
 function Run(var x:Integer):Integer; begin Result:=Pick(x,Next()); end;
end;
var items:array of Integer:=[0];
Print(Receiver().Pick(items[Index()],Next()));
Print(H.Pick(Receiver(),items[Index()],Next()));
Print(Receiver().Run(items[Index()])); Print(items[0]); Print(count);`,
			Output: "RILL8RILL17RILL26156",
		},
		{
			Name: "helper-args/unused",
			Source: effects + open + ` class function Pick(lazy y:Integer):String; overload; static; begin Result:='I'; end;
 class function Pick(lazy y:String):String; overload; static; begin Result:='S'; end;
` + calls + `Print(Receiver().Pick(Next())); Print(n.Pick('a')); Print(count);`,
			Output: "IS0",
		},
	}
}
