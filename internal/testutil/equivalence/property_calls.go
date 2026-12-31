package equivalence

// PropertyCases covers indexed records and property calls in both
// language modes, including when semantic checking is disabled.
func PropertyCases() []Case {
	cases := append(RecordIndexReads(), RecordIndexWrites()...)
	cases = append(cases, RecordIndexAccessors()...)
	cases = append(cases, PropertyCallReads()...)
	cases = append(cases, PropertyCallVisibility()...)
	cases = append(cases, PropertyCallWrites()...)
	return append(cases, PropertyCallDirectives()...)
}

// PropertyCompounds requires the combined assignment extension.
func PropertyCompounds() []Case {
	return append(IndexCompounds(), PropertyCallCompounds()...)
}

const readObject = `type T = class
 function Get(i: Integer): Integer; begin Print('G'); Result := 10+i; end;
 property Prop[i: Integer]: Integer read Get reintroduce; default;
end;
var Obj := new T;
function F: T; begin Print('F'); Result := Obj; end;
function I: Integer; begin Print('I'); Result := 3; end;
`

const readGrid = `type TInts = array of Integer;
type T = class
 function Pair(i,j: Integer): Integer; begin Print('P'); Result := i*10+j; end;
 function Row(i: Integer): TInts; begin Print('R'); Result := [i+1, i+2]; end;
 property Grid[i,j: Integer]: Integer read Pair reintroduce; default;
 property Rows[i: Integer]: TInts read Row reintroduce;
end;
var Obj := new T;
function I: Integer; begin Print('I'); Result := 3; end;
function J: Integer; begin Print('J'); Result := 1; end;
`

const readCallback = `type TFunc = function(n: Integer): Integer;
function Double(n: Integer): Integer; begin Print('C'); Result := 2*n; end;
type T = class
 function Get(i: Integer): TFunc; begin Print('G'); Print(i); Result := @Double; end;
 property Prop[i: Integer]: TFunc read Get reintroduce; default;
end;
var Obj := new T;
`

// PropertyCallReads keeps each bracket group separate and checks implicit,
// explicit and inherited receivers with side effects on both sides of a dot.
func PropertyCallReads() []Case {
	return []Case{
		{Name: "property-call/method-reads", Source: `type TBase = class
 function Get(i: Integer): Integer; begin Print('G'); Result := 10+i; end;
 property Prop[i: Integer]: Integer read Get reintroduce; default;
 property Plain[i: Integer]: Integer read Get;
end;
type T = class(TBase)
 procedure Read;
end;
procedure T.Read;
begin
 Print(Prop[1]); Print(Prop()[2]); Print(Plain[3]);
 Print(Self.Prop[4]); Print(inherited Prop[5]); Print(inherited Prop()[6]);
end;
var Obj := new T;
Obj.Read;`, Output: "G11G12G13G14G15G16"},
		{Name: "property-call/object", Source: readObject + `Print(Obj[I()]); Print(Obj.Prop[I()]); Print(Obj.Prop()[I()]);`, Output: "IG13IG13IG13"},
		{Name: "property-call/returning", Source: readObject + `Print(F.Prop()[I()]); Print(F().Prop()[I()]); Print(F.Prop[I()]);`, Output: "FIG13FIG13FIG13"},
		{Name: "property-call/return-default", Source: readObject + `Print(F()[I()]); Print(F[I()]);`, Output: "FIG13FIG13"},
		{Name: "property-call/factory", Source: readObject + `type Factory = function: T;
var GetObj: Factory := @F;
Print(GetObj()[I()]); Print(GetObj[I()]); Print(GetObj.Prop()[I()]);`, Output: "FIG13FIG13FIG13"},
		{Name: "property-call/group", Source: readGrid + `Print(Obj.Grid[I(),J()]); Print(Obj.Grid()[I(),J()]); Print(Obj[I(),J()]);`, Output: "IJP31IJP31IJP31"},
		{Name: "property-call/chained", Source: readGrid + `Print(Obj.Rows[I()][J()]); Print(Obj.Rows()[I()][J()]);`, Output: "IRJ5IRJ5"},
		{Name: "property-call/chain-exception", Source: readGrid + `function Broken: T;
begin Print('B'); raise Exception.Create('receiver'); end;
function Fail: Integer; begin Print('X'); raise Exception.Create('index'); end;
try Print(Broken.Rows()[I()][J()]); except on E: Exception do Print(E.Message); end;
try Print(Obj.Rows[Fail()][J()]); except on E: Exception do Print(E.Message); end;
Print(Obj.Rows[I()][J()]);`, Output: "BreceiverXindexIRJ5"},
		{Name: "property-call/trailing-call", Source: readCallback + `Print(Obj.Prop[3](4)); Print(Obj.Prop()[5](6)); Print(Obj[7](8));`, Output: "G3C8G5C12G7C16"},
	}
}

const writeObject = `type T = class
 f: Integer;
 function Get: Integer; begin Print('G'); Result := f; end;
 procedure Put(v: Integer); begin Print('S'); Print(v); f := v; end;
 property Prop: Integer read Get write Put reintroduce;
 property Plain: Integer read Get write Put;
 property Field: Integer read f write f reintroduce;
 property ReadOnly: Integer read Get reintroduce;
 property WriteOnly: Integer write Put reintroduce;
end;
var Obj := new T;
function F: T; begin Print('F'); Result := Obj; end;
function V: Integer; begin Print('V'); Result := 3; end;
`

const writeIndex = `type T = class
 function Get(i: Integer): Integer; begin Print('G'); Result := i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce; default;
 property Plain[i: Integer]: Integer read Get write Put;
 property ReadOnly[i: Integer]: Integer read Get reintroduce;
 property WriteOnly[i: Integer]: Integer write Put reintroduce;
end;
var Obj := new T;
function F: T; begin Print('F'); Result := Obj; end;
function I: Integer; begin Print('I'); Result := 2; end;
function V: Integer; begin Print('V'); Result := 3; end;
`

const propertyCallback = `type TFunc = function: Integer;
function Answer: Integer; begin Print('C'); Result := 42; end;
type T = class
 function Get: TFunc; begin Print('G'); Result := @Answer; end;
 function None: TFunc; begin Print('N'); Result := nil; end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
 property Nope: TFunc read None reintroduce;
end;
var Obj := new T;
`

const defaultMethods = `type T = class
 function Get(a: Integer; tag: Integer = 4): Integer;
 begin Print('G'); Print(a); Print(tag); Result := a+tag; end;
 procedure Put(a: Integer; tag: Integer = 4; v: Integer = 9);
 begin Print('S'); Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index 7 read Get write Put`

const defaultClass = defaultMethods + ` reintroduce; default;
end;
`
const propertyDefaults = defaultClass + "var Obj := new T;\n"

const defaultConstants = "const VAL = 4; const VDEF = 9;\n"
const constantMethods = ` function Get(a: Integer; tag: Integer = VAL): Integer;
 begin Print('G'); Print(a); Print(tag); Result := a+tag; end;
 procedure Put(a: Integer; tag: Integer = VAL; v: Integer = VDEF);
 begin Print('S'); Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index 7 read Get write Put reintroduce; default;
end;
`
const constantDefaults = defaultConstants + "type T = class\n" + constantMethods

// PropertyCallDirectives checks the method argument list after inserting an index constant.
func PropertyCallDirectives() []Case {
	const shadow = `var Obj := new T;
procedure Check(VAL, VDEF: Integer);
begin Print(Obj.P[]); Obj.P := VAL; Obj.P[] := VDEF; end;
Check(3,8);`
	const implicit = `; default;
 procedure Check; begin Print(P); P := 5; Print(Self.P); Self.P := 6; end;
end;
var Obj := new T;
Obj.Check;`
	return []Case{
		{Name: "property-call/default-scope", Source: constantDefaults + shadow, Output: "G7411S739S789"},
		{Name: "property-call/default-class-scope", Source: "type T = class\n" + defaultConstants + constantMethods + shadow, Output: "G7411S739S789"},
		{Name: "property-call/default-base-scope", Source: constantDefaults + `type S = class(T)
 procedure Check(VAL, VDEF: Integer); begin Print(inherited P()); inherited P[] := VAL; end;
end;
var Obj := new S;
Obj.Check(3,8);`, Output: "G7411S739"},
		{Name: "property-call/bare-defaults", Source: propertyDefaults + `Print(Obj.P); Obj.P := 5;`, Output: "G7411S759"},
		{Name: "property-call/implicit-defaults", Source: defaultMethods + " reintroduce" + implicit, Output: "G7411S759G7411S769"},
		{Name: "property-call/plain-implicit-defaults", Source: defaultMethods + implicit, Output: "G7411S759G7411S769"},
		{Name: "property-call/inherited-defaults", Source: defaultClass + `type S = class(T)
 procedure Check; begin Print(inherited P); inherited P := 5; end;
end;
var Obj := new S;
Obj.Check;`, Output: "G7411S759"},
		{Name: "property-call/directive-implicit", Source: `type TBase = class
 function Get(a, tag: Integer): Integer; begin Print('G'); Print(a); Print(tag); Result := a+tag; end;
 procedure Put(a, tag, v: Integer); begin Print('S'); Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index 7 read Get write Put reintroduce; default;
end;
type T = class(TBase)
 procedure Test;
end;
procedure T.Test;
begin
 P[1] := 2; Self[3] := 4; inherited P[5] := 6;
 Print(inherited P()[3]); Print(Self.P[2]); Print(P[1]);
end;
var Obj := new T;
Obj.Test;`, Output: "S172S374S576G3710G279G178"},
		{Name: "property-call/directive-order", Source: `const Code = 5;
type T = class
 function Get(a,b: Integer; const tag: Integer): Integer;
 begin Print('G'); Print(a); Print(b); Print(tag); Result := a+b+tag; end;
 procedure Put(a,b: Integer; const tag: Integer; v: Integer);
 begin Print('S'); Print(a); Print(b); Print(tag); Print(v); end;
 property P[i,j: Integer]: Integer index Code+2 read Get write Put reintroduce; default;
end;
var Obj := new T;
function F: T; begin Print('F'); Result := Obj; end;
function I: Integer; begin Print('I'); Result := 3; end;
function J: Integer; begin Print('J'); Result := 4; end;
function V: Integer; begin Print('V'); Result := 9; end;
Print(F().P()[I(),J()]); F().P[I(),J()] := V();
Print(Obj[I(),J()]); Obj[I(),J()] := V();`, Output: "FIJG34714FIJVS3479IJG34714IJVS3479"},
		{Name: "property-call/directive-modes", Source: `type T = class
 function Get(var a: Integer; const b: Integer; tag: Integer): Integer;
 begin Inc(a); Print('G'); Print(a); Print(b); Print(tag); Result := a+tag; end;
 procedure Put(var a: Integer; const b: Integer; tag: Integer; var v: Integer);
 begin Inc(a); Inc(v); Print('S'); Print(a); Print(b); Print(tag); Print(v); end;
 property P[var i: Integer; const j: Integer]: Integer index -2 read Get write Put reintroduce; default;
end;
var Obj := new T;
var x := 3;
var y := 8;
Print(Obj.P()[x,1]); Print(x); Obj.P[x,2] := y; Print(x); Print(y);`, Output: "G41-224S52-2959"},
		{Name: "property-call/directive-defaults", Source: propertyDefaults + `Print(Obj.P()[3]); Obj.P[3] := 5;
Print(Obj.P[]); Obj.P[] := 6;`, Output: "G3710S375G7411S769"},
		{Name: "property-call/directive-range", Source: `type T = class
 function Get(a: Integer; tag: Integer): Integer; begin Print(a); Result := tag; end;
 procedure Put(a,tag,v: Integer); begin Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index 4294967296 read Get write Put;
 property Q[i: Integer]: Integer index -2147483649 read Get write Put;
end;
var Obj := new T;
Print(Obj.P[1]); Obj.P[2] := 3; Print(Obj.Q[4]); Obj.Q[5] := 6;`, Output: "142949672962429496729634-21474836495-21474836496"},
		{Name: "property-call/directive-typed", Source: `type T = class
 function Get(a: Integer; tag: String): String; begin Print(a); Result := tag; end;
 procedure Put(a: Integer; tag: String; v: String); begin Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: String index 'ab' read Get write Put;
end;
var Obj := new T;
Print(Obj.P[1]); Obj.P[2] := 'xyz';`, Output: "1ab2abxyz"},
		{Name: "property-call/directive-limits", Source: `type T = class
 function Get(a: Integer; tag: Integer): Integer; begin Print(a); Result := tag; end;
 procedure Put(a,tag,v: Integer); begin Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index High(Integer) read Get write Put;
 property Q[i: Integer]: Integer index Low(Integer) read Get write Put;
end;
var Obj := new T;
Print(Obj.P[1]); Obj.P[2] := 3; Print(Obj.Q[4]); Obj.Q[5] := 6;`, Output: "192233720368547758072922337203685477580734-92233720368547758085-92233720368547758086"},
		{Name: "property-call/directive-primitives", Source: `type T = class
 function ReadBool(i: Integer; tag: Boolean): Integer; begin if tag then Result := i else Result := -i; end;
 function ReadFloat(i: Integer; tag: Float): Float; begin Result := i+tag; end;
 property P[i: Integer]: Integer index False read ReadBool;
 property Q[i: Integer]: Float index 1.5 read ReadFloat;
end;
var Obj := new T;
Print(Obj.P[3]); Print(Obj.Q[4]);`, Output: "-35.5"},
		{Name: "property-call/directive-shadow", Source: `const Tag = 7;
type TBase = class
 function Get(a: Integer; code: Integer = 4): Integer; begin Print(a); Result := code; end;
 procedure Put(a: Integer; code: Integer = 4; v: Integer = 9); begin Print(a); Print(code); Print(v); end;
 property P[i: Integer]: Integer index Tag read Get write Put reintroduce;
end;
type T = class(TBase)
 procedure Test(Tag: Integer);
end;
procedure T.Test(Tag: Integer);
begin
 Print(inherited P()[3]); inherited P[4] := Tag;
 Print(inherited P[]); inherited P[] := 5;
end;
var Obj := new T;
Obj.Test(8);`, Output: "3747874759"},
		{Name: "property-call/directive-scalar-typed", Source: `type T = class
 function Get(tag: String): String; begin Result := tag; end;
 procedure Put(tag: String; v: String); begin Print(tag); Print(v); end;
 property P: String index 'ab' read Get write Put;
end;
var Obj := new T;
Print(Obj.P); Obj.P := 'xyz';`, Output: "ababxyz"},
	}
}

// PropertyCallWrites compares the old empty call syntax with ordinary assignments and callbacks.
func PropertyCallWrites() []Case {
	return []Case{
		{Name: "property-call/callback-member-invocation", Source: `type TFunc = function(n: Integer): Integer;
function Double(n: Integer): Integer; begin Print('C'); Result := n*2; end;
type T = class
 function Get: TFunc; begin Print('G'); Result := @Double; end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
end;
function I: Integer; begin Print('I'); Result := 3; end;
type Child = class(T)
 procedure Check;
 begin
  Print(Prop()(I())); Print(Self.Prop()(I())); Print(inherited Prop()(I()));
  Print(Plain(I())); Print(Self.Plain(I())); Print(inherited Plain(I()));
 end;
end;
var Obj := new Child;
Obj.Check;`, Output: "GIC6GIC6GIC6GIC6GIC6GIC6"},
		{Name: "property-call/write-scalar", Source: writeObject + `Obj.Prop := V(); Print(Obj.Prop); Obj.Prop() := V(); Print(Obj.Prop());
F().Prop := V(); F.Prop() := V(); F().WriteOnly() := V();`, Output: "VS3G3VS3G3FVS3FVS3FVS3"},
		{Name: "property-call/write-field", Source: writeObject + `Obj.Field := 2; Print(Obj.Field()); Obj.Field() := 3; Print(Obj.Field);`, Output: "23"},
		{Name: "property-call/write-named", Source: writeIndex + `Obj.Prop[I()] := V(); Obj.Prop()[I()] := V(); Obj[I()] := V();
F.Prop()[I()] := V(); F().Prop()[I()] := V(); Obj.WriteOnly()[I()] := V();`, Output: "IVS23IVS23IVS23FIVS23FIVS23IVS23"},
		{Name: "property-call/write-stops", Source: writeIndex + `function Broken: T; begin Print('B'); raise Exception.Create('obj'); end;
function Fail: Integer; begin Print('X'); raise Exception.Create('arg'); end;
try Broken.Prop()[I()] := V(); except on E: Exception do Print(E.Message); end;
try F.Prop()[Fail()] := V(); except on E: Exception do Print(E.Message); end;
try F.Prop()[I()] := Fail(); except on E: Exception do Print(E.Message); end;
F.Prop()[I()] := V();`, Output: "BobjFXargFIXargFIVS23"},
		{Name: "property-call/write-lexical", Source: `type TBase = class
 f: Integer;
 function Get: Integer; begin Print('G'); Result := f; end;
 procedure Put(v: Integer); begin Print('S'); Print(v); f := v; end;
 property Prop: Integer read Get write Put reintroduce;
end;
type T = class(TBase)
 procedure Test;
end;
procedure T.Test;
begin
 Prop() := 2; Self.Prop() := 4; inherited Prop() := 6; Print(inherited Prop());
end;
var Obj := new T;
Obj.Test;`, Output: "S2S4S6G6"},
		{Name: "property-call/write-inherited", Source: `type TBase = class
 function Get(a, tag: Integer): Integer; begin Print('G'); Print(a); Print(tag); Result := a+tag; end;
 procedure Put(a, tag, v: Integer); begin Print('S'); Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index 7 read Get write Put reintroduce; default;
end;
type T = class(TBase)
 procedure Test;
end;
procedure T.Test;
begin
 P()[1] := 2; Self.P()[3] := 4; inherited P()[5] := 6;
end;
var Obj := new T;
Obj.Test;`, Output: "S172S374S576"},
		{Name: "property-call/write-callback", Source: propertyCallback + `var p: TFunc := Obj.Prop; Print(Assigned(p)); Print(p());
p := Obj.Prop(); Print(Assigned(p)); Print(p());
Print(Obj.Plain()); Print(Obj.Prop()); Print(Obj.Prop()());`, Output: "GTrueC42GTrueC42GC42GC42GC42"},
		{Name: "property-call/write-callback-args", Source: `type TFunc = function(n: Integer): Integer;
function Double(n: Integer): Integer; begin Print('C'); Result := n*2; end;
type T = class
 function Get: TFunc; begin Print('G'); Result := @Double; end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
end;
var Obj := new T;
function I: Integer; begin Print('I'); Result := 3; end;
var p: TFunc := Obj.Prop(); Print(p(4));
Print(Obj.Plain(I())); Print(Obj.Prop()(I()));`, Output: "GC8GIC6GIC6"},
		{Name: "property-call/write-callback-nil", Source: propertyCallback + `var p: TFunc := Obj.Nope(); Print(Assigned(p));
try Print(Obj.Nope()()); except on E: Exception do Print(E.Message); end;
Print(Obj.Prop()());`, Output: "NFalseNFunction pointer is nil [line: 12, column: 21]GC42"},
		{Name: "property-call/write-callback-store", Source: `type TFunc = function: Integer;
function Answer: Integer; begin Print('C'); Result := 42; end;
type T = class
 f: TFunc;
 function Get: TFunc; begin Print('G'); Result := f; end;
 procedure Put(v: TFunc); begin Print('S'); f := v; end;
 property Prop: TFunc read Get write Put reintroduce;
end;
var Obj := new T;
Obj.Prop() := @Answer; Print(Obj.Prop()()); Obj.Prop() := nil;
Print(Assigned(Obj.Prop()));`, Output: "SGC42SGFalse"},
		{Name: "property-call/write-callback-scope", Source: `type TFunc = function: Integer;
function Answer: Integer; begin Print('C'); Result := 42; end;
type T = class
 function Get: TFunc; begin Print('G'); Result := @Answer; end;
 function None: TFunc; begin Print('N'); Result := nil; end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
 property Nope: TFunc read None reintroduce;
end;
type U = class(T)
 procedure Test;
end;
procedure U.Test;
begin
 var fn: TFunc := Prop(); Print(fn()); Print(Self.Prop()()); Print(inherited Prop()());
end;
var Obj:=new U;
Obj.Test;
`, Output: "GC42GC42GC42"},
		{Name: "property-call/write-callback-exception", Source: `type TFunc = function(n: Integer): Integer;
function Double(n: Integer): Integer; begin Print('C'); Result := n*2; end;
type T = class
 function Get: TFunc; begin Print('G'); raise Exception.Create('getter'); end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
end;
var Obj := new T;
function I: Integer; begin Print('I'); Result := 3; end;
try Print(Obj.Prop()(I())); except on E: Exception do Print(E.Message); end;`, Output: "Ggetter"},
		{Name: "property-call/write-callback-stmt", Source: propertyCallback + `Obj.Prop(); Obj.Prop()(); Obj.Plain();`, Output: "GCGCGC"},
		{Name: "property-call/write-callback-assign", Source: propertyCallback + `var x: Integer := Obj.Prop(); Print(x);`, Output: "GC42"},
		{Name: "property-call/write-callback-proc", Source: `type TProc = procedure(var n: Integer);
procedure IncByOne(var n: Integer); begin Print('C'); Inc(n); end;
type T = class
 function Get: TProc; begin Print('G'); Result := @IncByOne; end;
 property Prop: TProc read Get reintroduce;
end;
var Obj := new T;
var n:=1;
var fn:TProc:=Obj.Prop(); fn(n); Obj.Prop()(n); Print(n);`, Output: "GCGC3"},
		{Name: "property-call/write-class", Source: `type T = class
 class var f: Integer;
 class function Get: Integer; begin Print('G'); Result := f; end;
 class procedure Put(v: Integer); begin Print('S'); f := v; end;
 class property Prop: Integer read Get write Put reintroduce;
end;
T.Prop() := 2; Print(T.Prop());`, Output: "SG2"},
		{Name: "property-call/write-expressions", Source: `type T=class
 f: Integer;
 property Prop: Integer read (f+1) write (f) reintroduce;
end;
var Obj := new T;
Obj.Prop() := 3; Print(Obj.Prop());`, Output: "4"},
		{Name: "property-call/write-omitted", Source: propertyDefaults + `Print(Obj.P()[3]); Obj.P[3] := 5;
Print(Obj.P()); Obj.P() := 6;`, Output: "G3710S375G7411S769"},
	}
}

// PropertyCallCompounds uses the default extension. Compatibility diagnoses the operator.
func PropertyCallCompounds() []Case {
	const methods = `type C = class
 function Get(i: Integer): Integer; virtual; begin Print('G'); Result := i; end;
 procedure Put(i,v: Integer); virtual; begin Print('S'); end;
 property Value[i: Integer]: Integer read `
	const tail = " reintroduce;\nend;\n"
	const virtual = methods + "Get write Put" + tail
	const reader = methods + "Get write (Print(Value))" + tail
	const writer = methods + "(i+2) write Put" + tail
	const call = `
function Mark: Integer; begin Print('I'); Result := 7; end;
try obj.Value()[Mark()] += Mark(); except on E: Exception do Print(E.Message); end;`
	return []Case{
		{Name: "property-call/compound-nil", Source: virtual + "var obj: C;" + call, Output: "Object not instantiated [line: 8, column: 9]"},
		{Name: "property-call/compound-live", Source: virtual + "var obj := new C;" + call, Output: "IGIS"},
		{Name: "property-call/compound-scope", Source: constantDefaults + `var Obj := new T;
procedure Check(VAL,VDEF:Integer); begin Obj.P() += VAL; end; Check(3,8);`, Output: "G74S7149"},
		{Name: "property-call/compound-reader-nil", Source: reader + "var obj: C;" + call, Output: "Object not instantiated [line: 8, column: 9]"},
		{Name: "property-call/compound-reader", Source: reader + "var obj := new C;" + call, Output: "IGI14"},
		{Name: "property-call/compound-writer-nil", Source: writer + "var obj: C;" + call, Output: "Object not instantiated [line: 8, column: 9]"},
		{Name: "property-call/compound-writer", Source: writer + "var obj := new C;" + call, Output: "IIS"},
		{Name: "property-call/compound-var-result", Source: `type T = class
 function Get(a: Integer; tag: Integer = 4): Integer;
 begin Print('G'); Print(a); Print(tag); Result := a+tag; end;
 procedure Put(a: Integer; tag: Integer; var v: Integer);
 begin Print('S'); Print(a); Print(tag); Print(v); Inc(v); end;
 property P[i: Integer]: Integer index 7 read Get write Put reintroduce; default;
end;
var Obj := new T;
var y:=5; Obj.P()[3] += y; Print(y);`, Output: "G37S37155"},
		{Name: "property-call/compound-reference", Source: `type T = class
 function Get(var i: Integer; tag: Integer): Integer;
 begin Print('G'); Inc(i); Print(i); Print(tag); Result := i+tag; end;
 procedure Put(var i: Integer; tag, v: Integer);
 begin Print('S'); Print(i); Print(tag); Print(v); Inc(i); end;
 property P[var slot: Integer]: Integer index 7 read Get write Put reintroduce;
end;
var Obj := new T; var a: array of Integer := [1]; var saved := a;
function F: T; begin Print('F'); Result := Obj; end;
function I: Integer; begin Print('I'); Result := 0; end;
function V: Integer; begin Print('V'); a := [8]; Result := 5; end;
F.P()[a[I()]] += V(); Print(saved[0]); Print(a[0]);`, Output: "FIG27VS271438"},
		{Name: "property-call/compound-defaults", Source: propertyDefaults + `Obj.P[] += 5;
Obj.P() += 5;
Obj.P += 5;
Obj[] += 5;
Obj.P()[3] += 5;`, Output: "G74S7169G74S7169G74S7169G74S7169G37S3715"},
		{Name: "property-call/compound-scalar", Source: writeObject + `Obj.Prop() += V(); Print(Obj.Prop); Obj.Field() += V(); Print(Obj.Field);`, Output: "GVS3G3V6"},
		{Name: "property-call/compound-index", Source: writeIndex + `F.Prop()[I()] += V();`, Output: "FIGVS25"},
	}
}

// PropertyCallVisibility exercises static declaration lookup, distinct from virtual dispatch.
func PropertyCallVisibility() []Case {
	const base = `type TBase = class
 function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
`
	const withScalar = `type TBase = class
 function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
 function Value: Integer; begin Print('V'); Result := 10; end;
 property One: Integer read Value reintroduce;
 function BaseRead: Integer; begin Result := Prop()[1]+One(); end;
end;
`
	const generic = `type TBase<T> = class
 function Get(i: T): T; begin Print('G'); Result := i; end;
 procedure Put(i,v: T); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: T]: T read Get write Put reintroduce;
end;
`
	return []Case{
		{Name: "property-call/hidden-field-result", Source: `type TB=class property P[i:Integer]:Integer read (1) reintroduce; end;
type TC=class(TB) private property P[i:Integer]:Integer read (2) reintroduce; end;
type X=class F:TB; end;
var x1:=new X; x1.F:=new TC;
Print(x1.F.P[0]); Print(x1.F.P()[0]);`, Output: "11"},
		{Name: "property-call/hidden-index-result", Source: `type TB=class
 function Get(i:Integer):Integer; begin Result:=1; end;
 property P[i:Integer]:Integer read Get reintroduce;
end;
type TC=class(TB)
 function Get(i:Integer):Integer; begin Result:=2; end;
 property P[i:Integer]:Integer read Get reintroduce;
end;
var b:TB:=new TC;
type Box=class
 function Give(i:Integer):TB; begin Print('B'); Result:=b; end;
 property Items[i:Integer]:TB read Give; default;
end;
var x:=new Box;
Print(x[0].P[0]); Print(x.Items[0].P()[0]);`, Output: "B1B1"},
		{Name: "property-call/hiding", Source: withScalar + `type TChild = class(TBase)
 function Get(i: Integer): Integer; begin Print('D'); Result := 20+i; end;
 procedure Put(i,v: Integer); begin Print('T'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
 function Value: Integer; begin Print('W'); Result := 20; end;
 property One: Integer read Value reintroduce;
 procedure Test;
end;
procedure TChild.Test;
begin
 Print(Prop[1]); Print(Self.Prop()[2]); Print(inherited Prop()[3]); inherited Prop()[4] := 5;
 Print(One()); Print(inherited One());
end;
var Obj:=new TChild;
var Base:TBase:=Obj;
Obj.Test; Print(Obj.BaseRead);
Print(Base.Prop[6]); Base.Prop[7] := 8;
Print(Base.Prop()[6]); Base.Prop()[7] := 8;
Print(Base.One); Print(Base.One());`, Output: "D21D22B13S45W20V10BV21B16S78B16S78V10V10"},
		{Name: "property-call/private", Source: withScalar + `type TChild = class(TBase)
 function Get(i: Integer): Integer; begin Print('D'); Result := 20+i; end;
 procedure Put(i,v: Integer); begin Print('T'); Print(i); Print(v); end;
 private
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
 function Value: Integer; begin Print('W'); Result := 20; end;
 property One: Integer read Value reintroduce;
public
 procedure Test;
end;
procedure TChild.Test;
begin
 Print(Prop[1]); Print(Self.Prop()[2]); Print(inherited Prop()[3]); inherited Prop()[4] := 5;
 Print(One()); Print(inherited One());
end;
var Obj:=new TChild;
Print(Obj.Prop[3]); Print(Obj.Prop()[3]); Obj.Prop()[4] := 5; Print(Obj.One()); Print(Obj.One); Obj.Test;`, Output: "B13B13S45V10V10D21D22B13S45W20V10"},
		{Name: "property-call/storage", Source: `type TBase = class
 Field: Integer;
 property One: Integer read Field write Field reintroduce;
 function Current: Integer; begin Result := One; end;
end;
type TChild = class(TBase)
 Field: Integer;
 property One: Integer read Field write Field reintroduce;
 procedure Change; begin inherited One() := 2; One := 5; Print(inherited One()); Print(One()); end;
end;
var Obj:=new TChild;
var Base:TBase:=Obj;
Obj.Change;
Print(Base.Current); Print(Base.One); Print(Base.One()); Print(Obj.One);
Base.One := 6; Print(Base.One()); Print(Obj.One());
Base.One() := 7; Print(Base.One); Print(Obj.One());`, Output: "2522256575"},
		{Name: "property-call/promotion", Source: `type TBase = class
protected
 function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
type TChild = class(TBase)
 public
 property Prop;
 function Read: Integer; begin Result := Prop[1]+inherited Prop()[2]; end;
end;
var Obj:=new TChild;
Print(Obj.Read); Print(Obj.Prop[3]); Obj.Prop[4] := 5;`, Output: "BB23B13S45"},
		{Name: "property-call/generic", Source: generic + `type TChild = class(TBase<Integer>)
 function Get(i: Integer): Integer; begin Print('D'); Result := 20+i; end;
 property Prop[i: Integer]: Integer read Get reintroduce;
 function Read: Integer; begin Result := Prop()[1]+inherited Prop[2]; end;
end;
var Obj := new TChild;
var Base: TBase<Integer> := Obj;
Print(Obj.Read); Print(Obj.Prop[3]); Print(Base.Prop[4]); Base.Prop[5] := 6;`, Output: "DG23D23G4S56"},
		{Name: "property-call/helper-method", Source: base + `type TInts = array of Integer;
type TH = helper for TBase
 function Prop: TInts; begin Print('H'); Result := [30,31,32]; end;
end;
var Obj:=new TBase;
Print(Obj.Prop()[1]); Print(Obj.Prop[1]);`, Output: "H31H31"},
		{Name: "property-call/helper-value", Source: base + `type TInts = array of Integer;
type TH = helper for TBase
 function Values: TInts; begin Print('H'); Result := [30,31,32]; end;
 property Prop: TInts read Values reintroduce;
end;
var Obj:=new TBase;
Print(Obj.Prop[1]); Print(Obj.Prop()[2]);`, Output: "H31H32"},
		{Name: "property-call/helper-index", Source: base + `type TH = helper for TBase
 function Get(i: Integer): Integer; begin Print('H'); Result := 30+i; end;
 procedure Put(i,v: Integer); begin Print('J'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
var Obj:=new TBase;
Print(Obj.Prop[1]); Print(Obj.Prop()[2]); Obj.Prop[3] := 4; Obj.Prop()[5] := 6;`, Output: "H31H32J34J56"},
		{Name: "property-call/receiver", Source: base + `function Fail: TBase; begin Print('R'); raise Exception.Create('stop'); end;
function I: Integer; begin Print('I'); Result := 1; end;
try Print(Fail.Prop()[I()]); except on E: Exception do Print(E.Message); end;
try Fail().Prop[I()] := I(); except on E: Exception do Print(E.Message); end;`, Output: "RstopRstop"},
		{Name: "property-call/ordinary", Source: base + `type TChild = class(TBase)
 property Prop[i: Integer]: Integer read (i+10);
 function Read: Integer; begin Result := inherited Prop()[3]; end;
end;
var Obj:=new TChild;
Print(Obj.Prop[1]); Print(Obj.Read);`, Output: "11B13"},
		{Name: "property-call/combined", Source: generic + `type TPromoted = class(TBase<Integer>)
 property Prop;
end;
type TChild = class(TPromoted)
 function Get(i: Integer): Integer; begin Print('D'); Result := 20+i; end;
 property Prop[i: Integer]: Integer read Get reintroduce;
 function Read: Integer; begin Result := Prop()[1]+inherited Prop[2]; end;
end;
type TH = helper for TChild
 function Get(i: Integer): Integer; begin Print('H'); Result := 30+i; end;
 procedure Put(i,v: Integer); begin Print('J'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
var Obj:=new TChild;
var Base: TPromoted := Obj;
Print(Obj.Read); Print(Obj.Prop[3]); Print(Obj.Prop()[4]); Print(Base.Prop[5]); Base.Prop[6] := 7;`, Output: "DG23H33H34G5S67"},
		{Name: "property-call/lookup-virtual", Source: `type TBase = class
 function Get(i: Integer): Integer; virtual; begin Print('B'); Result := 10+i; end;
 procedure Put(i,v: Integer); virtual; begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
type TChild = class(TBase)
 function Get(i: Integer): Integer; override; begin Print('D'); Result := 20+i; end;
 procedure Put(i,v: Integer); override; begin Print('T'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read (i+30) reintroduce;
 function Value: Integer; begin Result := inherited Prop()[3]; end;
end;
var Obj:=new TChild;
var Base:TBase:=Obj;
Print(Obj.Prop()[1]); Print(Base.Prop()[2]); Print(Obj.Value); Base.Prop[4] := 5;`, Output: "31D22D23T45"},
		{Name: "property-call/lookup-method", Source: base + `type TChild = class(TBase)
 function Prop: Integer; begin Print('M'); Result:=4; end;
 function Read: Integer; begin Result:=inherited Prop[3]; end;
end;
var Obj:=new TChild;
var Base:TBase:=Obj;
Print(Obj.Prop()); Print(Obj.Read); Print(Base.Prop()[2]);`, Output: "M4B13B12"},
		{Name: "property-call/lookup-helper-expression", Source: base + `type TH = helper for TBase
 property Prop[i: Integer]: Integer read (30+i) write (Print(i+Value)) reintroduce;
end;
var Obj := new TBase;
Print(Obj.Prop()[1]); Obj.Prop()[2] := 3;`, Output: "315"},
		{Name: "property-call/lookup-helper-storage", Source: base + `type TH = helper for TBase
 function Get(var i: Integer): Integer; begin Print('H'); Inc(i); Result := 30+i; end;
 procedure Put(var i: Integer; v: Integer); begin Print('J'); Inc(i); Print(i); Print(v); end;
 property Prop[var i: Integer]: Integer read Get write Put reintroduce;
end;
var Obj:=new TBase;
var i:=1; Print(Obj.Prop()[i]); Obj.Prop[i]:=5; Print(i);`, Output: "H32J353"},
		{Name: "property-call/lookup-scalar-helper", Source: withScalar + `type TH = helper for TBase
 function OneGet: Integer; begin Print('H'); Result := 31; end;
 procedure OnePut(v: Integer); begin Print('J'); Print(v); end;
 property One: Integer read OneGet write OnePut reintroduce;
end;
var Obj:=new TBase;
Print(Obj.One); Print(Obj.One()); Obj.One:=1; Obj.One():=2;`, Output: "H31H31J1J2"},
		{Name: "property-call/lookup-metaclass", Source: `type TBase = class
 class function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 class procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 class property Prop[i: Integer]: Integer read Get write Put reintroduce;
 class function Value: Integer; begin Print('V'); Result := 10; end;
 class procedure SetOne(v: Integer); begin Print('S'); Print(v); end;
 class property One: Integer read Value write SetOne reintroduce;
 function BaseRead: Integer; begin Result := Prop()[1]+One(); end;
end;
type TChild=class(TBase)
 class function Get(i: Integer): Integer; begin Print('D'); Result:=20+i; end;
 class function Value: Integer; begin Print('W'); Result:=20; end;
 class property Prop[i: Integer]: Integer read Get reintroduce;
 class procedure SetOne(v: Integer); begin Print('T'); Print(v); end;
 class property One: Integer read Value write SetOne reintroduce;
end;
var Obj:=new TChild;
var C: class of TBase := TChild;
var B: TBase:=Obj;
Print(B.One); Print(B.One()); Print(C.One); Print(C.One()); Print(B.Prop[1]); Print(C.Prop()[2]); Print(Obj.One);
B.One:=3; B.One():=4; C.One:=5; C.One():=6; Obj.One:=7;`, Output: "V10V10V10V10B11B12W20S3S4S5S6T7"},
		{Name: "property-call/lookup-class-override", Source: `type TBase = class
 class function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 class procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 class property Prop[i: Integer]: Integer read Get write Put reintroduce;
 class function Value: Integer; virtual; begin Print('V'); Result := 10; end;
 class property One: Integer read Value reintroduce;
 function BaseRead: Integer; begin Result := Prop()[1]+One(); end;
end;
type TChild=class(TBase)
 class function Value: Integer; override; begin Print('W'); Result:=20; end;
end;
var Obj:=new TChild;
var C: class of TBase := TChild;
var B: TBase:=Obj;
Print(B.One); Print(B.One()); Print(C.One); Print(C.One());`, Output: "W20W20W20W20"},
		{Name: "property-call/helper-nested", Source: `type T=class class var n:Integer; end;
 type H=class helper for T class property P:Integer read (n*2) write (n:=Value div 2); end;
 type U=class class var obj:T; end;
 type V=class helper for U class property P:Integer read (obj.P) write (obj.P); end;
 U.P:=10; PrintLn(T.n); PrintLn(U.P);`, Output: "5\n10\n"},
		{Name: "property-call/nil-class", Source: `type TBase = class
 class function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 class procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
var Obj:TBase;
function I: Integer; begin Print('I'); Result:=2; end;
try Print(Obj.Prop()[I()]); except on E:Exception do Print(E.Message); end;
try Obj.Prop[I()] := I(); except on E:Exception do Print(E.Message); end;`, Output: "Object not instantiated [line: 8, column: 15]Object not instantiated [line: 9, column: 9]"},
		{Name: "property-call/destroyed", Source: `type TBase = class
 function Get(i: Integer): Integer; begin Print('B'); Result := 10+i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce;
end;
var Obj:=new TBase;
Obj.Free;
function I: Integer; begin Print('I'); Result:=2; end;
try Print(Obj.Prop()[I()]); except on E:Exception do Print(E.Message); end;
try Obj.Prop[I()] := I(); except on E:Exception do Print(E.Message); end;`, Output: "Object already destroyed [line: 9, column: 15]Object already destroyed [line: 10, column: 9]"},
		{Name: "property-call/receiver-storage", Source: `type C=class
 n: Integer;
 function Get: Integer; begin Print('G'); Result:=1; end;
 procedure Put(v: Integer); begin Print('S'); Print(v); end;
 property Value: Integer read Get write Put;
 property Field: Integer read n write n;
end;
var obj:C;
function Mark:Integer; begin Print('I'); Result:=7; end;
Print(obj.Value); obj.Value:=Mark();
try Print(obj.Field); except on E:Exception do Print(E.Message); end;
try obj.Field:=Mark(); except on E:Exception do Print(E.Message); end;
obj:=new C; obj.Free;
try obj.Value:=Mark(); except on E:Exception do Print(E.Message); end;`, Output: "G1IS7Object not instantiated [line: 11, column: 15]IObject not instantiated [line: 12, column: 9]Object already destroyed [line: 14, column: 9]"},
		{Name: "property-call/receiver-default", Source: `type C=class
 function Get(i: Integer): Integer; begin Print('G'); Result:=i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Items[i: Integer]: Integer read Get write Put; default;
end;
var obj:C;
function Mark:Integer; begin Print('I'); Result:=7; end;
Print(obj[Mark()]); obj[Mark()]:=Mark();
obj:=new C; obj.Free;
try Print(obj[Mark()]); except on E:Exception do Print(E.Message); end;
try obj[Mark()]:=Mark(); except on E:Exception do Print(E.Message); end;`, Output: "IG7IIS77Object already destroyed [line: 10, column: 11]Object already destroyed [line: 11, column: 5]"},
		{Name: "property-call/receiver-default-virtual", Source: `type C=class
 function Get(i: Integer): Integer; virtual; begin Print('G'); Result:=i; end;
 procedure Put(i,v: Integer); virtual; begin Print('S'); end;
 property Value[i:Integer]: Integer read Get write Put; default;
end;
var obj:C;
function Mark:Integer; begin Print('I'); Result:=7; end;
try Print(obj[Mark()]); except on E:Exception do Print(E.Message); end;
try obj[Mark()]:=Mark(); except on E:Exception do Print(E.Message); end;`, Output: "Object not instantiated [line: 8, column: 11]Object not instantiated [line: 9, column: 5]"},
		{Name: "property-call/receiver-method", Source: `type T=class
 function Get(i:Integer):Integer; begin Print('G'); Result:=i; end;
 procedure Put(i,v:Integer); begin Print('S'); Print(i); Print(v); end;
 property P[i:Integer]:Integer read Get write Put reintroduce; default;
end;
var obj:=new T;
function V:Integer; begin Print('V'); Result:=9; end;
type Box=class function Give:T; begin Print('B'); Result:=obj; end; end;
var b:=new Box;
Print(b.Give().P()[V()]); b.Give().P()[V()]:=V();
Print(b.Give.P()[V()]);`, Output: "BVG9BVVS99BVG9"},
		{Name: "property-call/receiver-virtual", Source: `type C=class
 function Get(i: Integer): Integer; virtual; begin Print('G'); Result:=i; end;
 procedure Put(i,v: Integer); virtual; begin Print('S'); end;
 property Value[i:Integer]: Integer read Get write Put reintroduce;
end;
var obj:C;
function Mark:Integer; begin Print('I'); Result:=7; end;
try Print(obj.Value()[Mark()]); except on E:Exception do Print(E.Message); end;
try obj.Value[Mark()]:=Mark(); except on E:Exception do Print(E.Message); end;`, Output: "Object not instantiated [line: 8, column: 15]Object not instantiated [line: 9, column: 9]"},
	}
}
