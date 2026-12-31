package equivalence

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
