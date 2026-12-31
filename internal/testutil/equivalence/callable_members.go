package equivalence

// CallableMembers contrasts stored callbacks with methods and routines
// sharing the same name. The getter and argument markers pin read order.
func CallableMembers() []Case {
	const funcs = `type F = function(x: Integer): Integer;
function Twice(x: Integer): Integer; begin Result:=x*2; end;
function Triple(x: Integer): Integer; begin Result:=x*3; end;
`
	const methods = ` function Run: Integer; var copy:F:=@cb;
 begin Result:=cb(3)*1000+Self.cb(4)*100+(cb)(3)*10+copy(3); end;
 function Shadow(cb:F): Integer; begin Result:=cb(3)*10+Self.cb(3); end;
end;
`
	const invoke = `var cb:F := @Triple;
Print(r.cb(3)); Print(cb(3));
var copy:F := (r.cb); Print(copy(4));
Print((r.cb)(5)); Print(r.Run()); Print(r.Shadow(@Triple));`
	const assign = "r.cb := @Twice;\n"
	const rec = "var r:T;\n"
	const obj = "var r:=new T;\n"
	const stored = " cb:F;\n"
	const property = " data:F; property cb:F read data write data;\n"
	const intf = `type I = interface
 function GetCB:F;
 property cb:F read GetCB;
 function Run: Integer;
 function Shadow(cb:F): Integer;
end;
type T = class(TObject,I)
 data:F;
 function GetCB:F; begin Result:=data; end;
 property cb:F read GetCB;
` + methods + "var obj:=new T; var r:I:=obj;\n"
	const nilCalls = `try r.cb(3); except on E:Exception do Print(E.Message); end;
try (r.cb)(3); except on E:Exception do Print(E.Message); end;`
	const nilOutput = "Function pointer is nil [line: 6, column: 9]Function pointer is nil [line: 7, column: 11]"
	const refs = `var f1:F := @r.cb;
var f2:F := (@r.cb);
var f3:F := @(r.cb);
r.cb:=@Triple;
Print(f1(3)); Print(f2(4)); Print(f3(5)); Print(r.cb(3));`
	return []Case{
		{Name: "callable-member/record", Source: funcs + "type T=record\n" + stored + methods + rec + assign + invoke, Output: "69810686696"},
		{Name: "callable-member/class", Source: funcs + "type T=class\n" + stored + methods + obj + assign + invoke, Output: "69810686696"},
		{Name: "callable-member/record-property", Source: funcs + "type T=record\n" + property + methods + rec + assign + invoke, Output: "69810686696"},
		{Name: "callable-member/class-property", Source: funcs + "type T=class\n" + property + methods + obj + assign + invoke, Output: "69810686696"},
		{Name: "callable-member/interface", Source: funcs + intf + "obj.data:=@Twice;\n" + invoke, Output: "69810686696"},
		{Name: "callable-member/record-address", Source: funcs + "type T=record cb:F; end;\n" + rec + assign + refs, Output: "68109"},
		{Name: "callable-member/class-address", Source: funcs + "type T=class cb:F; end;\n" + obj + assign + refs, Output: "68109"},
		{Name: "callable-member/interface-address", Source: funcs + intf + `obj.data:=@Twice;
var copy:F:=@r.cb; obj.data:=@Triple;
Print(copy(3)); Print(r.cb(3));`, Output: "69"},
		{Name: "callable-member/record-nil", Source: funcs + "type T=record cb:F; end;\n" + rec + nilCalls, Output: nilOutput},
		{Name: "callable-member/class-nil", Source: funcs + "type T=class cb:F; end;\n" + obj + nilCalls, Output: nilOutput},
		{
			Name:   "callable-member/interface-nil",
			Source: funcs + intf + `try r.cb(3); except on E:Exception do Print(E.Message); end;`,
			Output: "Function pointer is nil [line: 19, column: 9]",
		},
		{
			Name: "callable-member/no-arguments",
			Source: `type F=function:Integer; function One:Integer; begin Result:=1; end;
type R=record cb:F; end;
type T=class cb:F; end;
var rec:R; var obj:=new T; rec.cb:=@One; obj.cb:=@One;
Print(rec.cb()); Print(obj.cb()); Print((rec.cb)()); Print((obj.cb)());`,
			Output: "1111",
		},
		{
			Name: "callable-member/earlier-global",
			Source: funcs + `var cb:F := @Triple;
type T = class
 cb:F;
 function Run:Integer; var copy:F:=@cb;
 begin Result:=cb(3)*1000+Self.cb(3)*100+(cb)(3)*10+copy(3); end;
 function Local:Integer; var cb:F:=@Triple; begin Result:=cb(3)*10+Self.cb(3); end;
end;
var obj:=new T; obj.cb:=@Twice; Print(obj.Run()); Print(obj.Local()); Print(cb(3));`,
			Output: "6666969",
		},
		{
			Name: "callable-member/shared",
			Source: funcs + `type T = class class var cb:F; class function Check:Integer; begin Result:=cb(3); end; end;
type R = record class var cb:F; class function Check:Integer; begin Result:=cb(3); end; end;
T.cb:=@Twice; R.cb:=@Triple; Print(T.cb(3)); Print(T.Check()); Print(R.cb(3)); Print(R.Check());`,
			Output: "6699",
		},
		{
			Name: "callable-member/bare",
			Source: `type F=function(x:Integer=7):Integer;
type R=record cb:F;end;
function Emit(x:Integer=3):Integer; begin Print('H'); Result:=x; end;
procedure UseValue(x:Integer); begin Print(x); end;
procedure UsePointer(f1:F); begin Print(f1(4)); end;
var item:R; item.cb:=@Emit;
item.cb; (item.cb); Print(item.cb); Print((item.cb));
UseValue(item.cb); UsePointer(item.cb); UsePointer(@item.cb);`,
			Output: "HHH7H7H7H4H4",
		},
		{
			Name: "callable-member/bare-procedure",
			Source: `type F=procedure(x:Integer=7);
type R=record cb:F;end;
procedure Emit(x:Integer=3); begin Print(x); end;
var item:R; item.cb:=@Emit; item.cb; (item.cb); item.cb();`,
			Output: "777",
		},
		{
			Name: "callable-member/lazy",
			Source: `type F=function(lazy x:Integer):Integer;
type R=record cb:F;end;
function Twice(lazy x:Integer):Integer; begin Result:=x+x; end;
function Arg:Integer; begin Print('A'); Result:=3; end;
var item:R; item.cb:=@Twice;
Print(item.cb(Arg())); Print((item.cb)(Arg()));
var cb:F:=@Twice; Print(cb(Arg()));
item.cb:=function(lazy x:Integer):Integer begin Result:=x+x; end;
Print(item.cb(Arg()));`,
			Output: "AA6AA6AA6AA6",
		},
		{
			Name: "callable-member/lazy-storage",
			Source: `type F=function(lazy x:Integer; var y:Integer):Integer;
type R=record cb:F;end;
function Twice(lazy x:Integer; var y:Integer):Integer;
begin Result:=x; Inc(y); Result:=Result+x; end;
procedure Probe;
var item:R; var v:=3;
begin item.cb:=@Twice; Print(item.cb(v,v)); Print(v); end;
Probe;`,
			Output: "74",
		},
		{
			Name: "callable-member/const-record",
			Source: `type R=record n:Integer;end;
type F=function(const x:R):Integer;
type T=class cb:F;end;
function Twice(const x:R):Integer; begin Result:=x.n*2; end;
var obj:=new T; obj.cb:=@Twice;
var data:R; data.n:=4; Print(obj.cb((n:3))); Print(obj.cb(data));`,
			Output: "68",
		},
		{
			Name: "callable-member/record-result",
			Source: funcs + `type R=record cb:F;end;
function Receiver:R; begin Print('R'); Result.cb:=@Twice; end;
Print(Receiver.cb(3)); Print(Receiver().cb(4));`,
			Output: "R6R8",
		},
		{
			Name: "callable-member/read-before-args",
			Source: funcs + `type T=class
 data:F;
 function GetCB:F; begin Print('G'); Result:=data; end;
 property cb:F read GetCB;
end;
var r:=new T;
function Receiver:T; begin Print('R'); Result:=r; end;
function Replace:Integer; begin Print('A'); r.data:=@Triple; Result:=3; end;
r.data:=@Twice;
Print(Receiver().cb(Replace())); Print(r.cb(3)); Print(Receiver.cb(3));`,
			Output: "RGA6G9RG9",
		},
		{
			Name: "callable-member/ordinary-ord",
			Source: `type R = record
 function Ord(x: Float): Integer; begin Result:=1; end;
 function Check:Integer; begin Result:=Self.Ord(1.5)+Ord('A'); end;
end;
type I = interface function Ord(x: Float): Integer; function Check:Integer; end;
type T = class(TObject,I)
 function Ord(x: Float): Integer; begin Result:=2; end;
 function Check:Integer; begin Result:=Self.Ord(1.5)+Ord('A'); end;
end;
type S = record
 class function Ord(x:Float):Integer; begin Result:=3; end;
 class function Check:Integer; begin Result:=S.Ord(1.5)+Ord('A'); end;
end;
var rec:R; var obj:=new T; var view:I:=obj;
Print(rec.Ord(1.5)); Print(obj.Ord(1.5)); Print(view.Ord(1.5)); Print(Ord('A'));
Print(rec.Check()); Print(obj.Check()); Print(view.Check()); Print(S.Check());`,
			Output: "1226566676768",
		},
		{
			Name: "callable-member/declared-defaults",
			Source: `const D = 7;
type F = function(x:Integer=D):Integer;
type R = record cb:F; function Run:Integer; begin Result:=cb(); end; end;
type I = interface function GetCB:F; property cb:F read GetCB; end;
type T = class(TObject,I)
 data:F;
 function GetCB:F; begin Result:=data; end;
 property cb:F read GetCB;
end;
function Twice(x:Integer=3):Integer; begin Result:=x*2; end;
procedure Check; const D=99;
begin
 var r:R; var obj:=new T; var view:I:=obj;
 r.cb:=@Twice; obj.data:=@Twice;
 var saved:F:=@r.cb;
 Print(r.cb()); Print((r.cb)()); Print(r.Run()); Print(obj.cb());
 Print(view.cb()); Print(saved()); Print(r.cb(8)); Print(Twice());
 var n:Integer;
 n:=r.cb; Print(n); n:=saved; Print(n);
end;
Check();`,
			Output: "1414141414141661414",
		},
		{
			Name: "callable-member/composite-defaults",
			Source: `const D=7;
type V=array[1..2] of Integer;
type F=procedure(x:Integer; y:V=[D,2]; z:V=[]);
type R=record cb:F; end;
procedure Pick(x:Integer; y,z:V);
begin Print(x); Print(y[1]); Print(z[2]); y[1]:=42; end;
procedure Check; const D=9;
begin
 var r:R; r.cb:=@Pick;
 r.cb(1); r.cb(2); r.cb(3,[D,1],[2,4]);
end;
Check();`,
			Output: "170270394",
		},
		{
			Name: "callable-member/record-set-defaults",
			Source: `type E=(A,B,C); type S=set of E;
type R=record n:Integer; end;
const D=7;
type F=procedure(x:R=(n:D); s:S=[A..B]);
type T=class cb:F; end;
procedure Pick(x:R; s:S); begin Print(x.n); Print(A in s); Print(C in s); end;
procedure Call; const D=99; begin var r:=new T; r.cb:=@Pick; r.cb(); end; Call();`,
			Output: "7TrueFalse",
		},
		{
			Name: "callable-member/named-defaults",
			Source: `type E=(A,B,C); type S=set of E;
type V=array[1..2] of Integer;
type Item=record n:Integer; end;
const Values:V=[7,8];
const Flags:S=[A,B];
const Data:Item=(n:4);
type F=procedure(x:V=Values; s:S=Flags; y:Item=Data);
type R=record cb:F; end;
procedure Pick(x:V; s:S; y:Item); begin Print(x[1]); Print(A in s); Print(y.n); end;
procedure Check;
const Values:V=[9,1]; const Flags:S=[C]; const Data:Item=(n:6);
begin var r:R; r.cb:=@Pick; r.cb(); end; Check();`,
			Output: "7True4",
		},
		{
			Name: "callable-member/unit-default",
			Units: map[string]string{"U.pas": `unit U;
interface
const D=7;
type F=function(x:Integer=D):Integer;
implementation
end.`},
			Source: `uses U;
function Twice(x:Integer):Integer; begin Result:=x*2; end;
type R=record cb:F; end;
procedure Check; const D=99; begin var r:R; r.cb:=@Twice; Print(r.cb()); end;
Check();`,
			Output: "14",
		},
		{
			Name: "callable-member/inferred-defaults",
			Source: `function Twice(x:Integer=3):Integer; begin Result:=x*2; end;
var f:=@Twice;
var g:=lambda(x:Integer=4)=>x*2;
Print(f()); Print(g()); Print(f(5)); Print(g(6));`,
			Output: "681012",
		},
		{
			Name: "callable-member/method-reference",
			Source: funcs + `type I = interface function Apply(x:Integer):Integer; end;
type T = class(TObject,I)
 data:F;
 function Apply(x:Integer):Integer; begin Result:=data(x); end;
end;
var obj:=new T; obj.data:=@Twice; var view:I:=obj;
var a:F:=(@obj.Apply); var b:F:=(@view.Apply); var c:F:=view.Apply;
view:=nil;
Print(a(3)); Print(b(4)); Print(c(5));`,
			Output: "6810",
		},
	}
}
