package equivalence

// RecordIndexReads checks that each bracket group selects a getter and
// preserves the declared argument modes through the accessor call.
func RecordIndexReads() []Case {
	const member = `
 function Get(var x: Integer): Integer; begin Inc(x); Result := x; end;
 property P[var a: Integer]: Integer read Get; default;
end;
`
	const read = `var i := 3;
PrintLn(r.P[i]); PrintLn(i);
PrintLn(r[(i)]); PrintLn(i);`
	const want = "4\n4\n5\n5\n"
	const row = "type TR = record" + member + "var j := 3;\n"
	const items = `
 function Give(i: Integer): TR; begin Print('B'); Result := r; end;
 property Items[i: Integer]: TR read Give; default;
end;
`
	const chain = "Print(x[0].P[j]); Print(j); Print(x.Items[0][j]); Print(j);"
	return []Case{
		{Name: "record-index/field-result", Source: row + `type X = class F: TR; end;
var x1 := new X;
Print(x1.F.P[j]); Print(j); Print(x1.F[j]); Print(j);`, Output: "4455"},
		{Name: "record-index/class-index-result", Source: row + "var r: TR; type Box = class" + items + "var x := new Box; " + chain, Output: "B44B55"},
		{Name: "record-index/record-index-result", Source: row + "var r: TR; type Box = record" + items + "var x: Box; " + chain, Output: "B44B55"},
		{Name: "record-index/named", Source: "type TR = record" + member + "var r: TR;\n" + read, Output: want},
		{Name: "record-index/via-var", Source: "type TR = record" + member + `var i:=3;
procedure Check(var r: TR); begin Print(r.P[i]); Print(i); Print(r[i]); Print(i); end;
var row:TR; Check(row);`, Output: "4455"},
		{Name: "record-index/via-method", Source: "type TR = record" + member + `var i:=3;
var row: TR;
type Box=class function Give: TR; begin Print('B'); Result:=row; end; end;
var b:=new Box; Print(b.Give().P[i]); Print(i); Print(b.Give()[i]); Print(i);`, Output: "B44B55"},
		{Name: "record-index/inline", Source: "var r: record" + member + read, Output: want},
		{Name: "record-index/anonymous", Source: "var r := record" + member + read, Output: want},
		{Name: "record-index/alias", Source: `type TI = Integer;
type TR = record
 function Get(var x: TI): Integer;
 property P[var a: Integer]: Integer read Get; default;
end;
function TR.Get(var x: TI): Integer; begin Inc(x); Result := x; end;
type TA = TR;
var r: TA; var i: TI := 3;
Print(r.P[i]); Print(i); Print(r[i]); Print(i);`, Output: "4455"},
		{Name: "record-index/groups", Source: `type TR = record
 function Get(u,v: Integer; var x,y: Integer; const w,z: Integer): Integer;
 begin x += w; y += z; Result := u+v+x+y+w+z; end;
 property P[a,b: Integer; var c,d: Integer; const e,f: Integer]: Integer read Get; default;
end;
var r: TR; var i := 3; var j := 5;
PrintLn(r.P[10,20,i,j,4,2]); Print(i); PrintLn(j);
PrintLn(r[i,j,(i),(j),1,2]); Print(i); Print(j);`, Output: "50\n77\n34\n89"},
		{Name: "record-index/static", Source: `type TR = record
 class function Get(var x: Integer): Integer; begin Inc(x); Result := x; end;
 class property P[var a: Integer]: Integer read Get; default;
end;
var i := 3; Print(TR.P[i]); Print(i); Print(TR[i]); Print(i);`, Output: "4455"},
	}
}

const indexedStorage = `
 F: Integer;
 function Get(var x: Integer; const delta: Integer): Integer;
 begin Print('G'); Inc(x); Result := F + x + delta; end;
 procedure Put(var x: Integer; const delta: Integer; v: Integer);
 begin Print('S'); x += delta; F := v + x; end;
 property P[var slot: Integer; const n: Integer]: Integer read Get write Put; default;
end;
var a: array of Integer := [3]; var saved := a;
function Row: Integer; begin Print('R'); Result := 0; end;
function Col: Integer; begin Print('C'); Result := 0; end;
function I: Integer; begin Print('I'); Result := 0; end;
function J: Integer; begin Print('J'); Result := 2; end;
function RHS: Integer; begin Print('V'); a := [100]; Result := 7; end;
`

const recordRows = "type T = record" + indexedStorage + `var rows: array [0..0,0..0] of T;
rows[0,0].F := 1; var other := rows[0,0];
`

const classRow = "type T = class" + indexedStorage + `var obj := new T; obj.F := 1;
function Receiver: T; begin Print('R'); Result := obj; end;
`

// RecordIndexWrites traces receiver capture, index slots and values, then the
// RHS and setter. Replacing a in the RHS must leave the captured slot live.
func RecordIndexWrites() []Case {
	expression := func(mode string) string {
		return `type R = record n: Integer; end;
type T = record property P[` + mode + `x: R]: Integer write (x.n := Value); end;
var a: R; var b: T; b.P[a] := 5; Print(a.n);`
	}
	method := func(mode string) string {
		return `type R = record n: Integer; end;
type T = record
 procedure Put(` + mode + `v: R; n: Integer); begin Print(v.n); end;
 property P[` + mode + `x: R]: Integer write Put;
end;
var a: R; var b: T;
function RHS: Integer; begin a.n := 9; Result := 0; end;
b.P[a] := RHS(); Print(a.n);`
	}
	const result = `
PrintLn(rows[0,0].F); PrintLn(other.F); PrintLn(saved[0]); PrintLn(a[0]);`
	const write = `[a[I()],J()] := RHS();`
	const want = "RCIJVS12\n1\n5\n100\n"
	return []Case{
		{Name: "record-index/setter-variable", Source: `type T=record
 procedure SetX(i:Integer; var v:Integer); begin Inc(v); Print(v); end;
 property P[i:Integer]:Integer write SetX;
end; var r:T; var x:=1; r.P[2]:=x; Print(x);`, Output: "22"},
		{Name: "record-index/setter-forwarded-slot", Source: `type T = record
 procedure SetX(i: Integer; var v: Integer); begin Print('S'); v += i; end;
 property P[j: Integer]: Integer write SetX;
 property Q[k: Integer]: Integer write P; default;
end;
var r: T; var a: array of Integer := [1];
function I: Integer; begin Print('I'); Result := 2; end;
function V: Integer; begin Print('V'); Result := 0; end;
r[I()] := a[V()]; Print(a[0]);
try r.Q[I()] := a[I()]; except on E: Exception do Print('!'); end;`, Output: "IVS3II!"},
		{Name: "record-index/class-setter-variable", Source: `type T=class
 procedure SetX(i:Integer; var v:Integer); begin Inc(v); Print(v); end;
 property P[i:Integer]:Integer write SetX;
end; var r:=new T; var x:=1; r.P[2]:=x; Print(x);`, Output: "22"},
		{Name: "record-index/static-setter-variable", Source: `type T=record
 class procedure SetX(i:Integer; var v:Integer); begin Inc(v); Print(v); end;
 class property P[i:Integer]:Integer write SetX;
end; var x:=1; T.P[2]:=x; Print(x);`, Output: "22"},
		{Name: "record-index/expression-copy", Source: expression(""), Output: "0"},
		{Name: "record-index/expression-const", Source: expression("const "), Output: "0"},
		{Name: "record-index/expression-alias", Source: expression("var "), Output: "5"},
		{Name: "record-index/method-copy", Source: method(""), Output: "09"},
		{Name: "record-index/method-const", Source: method("const "), Output: "09"},
		{Name: "record-index/method-alias", Source: method("var "), Output: "99"},
		{Name: "record-index/named-write", Source: recordRows + "rows[Row(),Col()].P" + write + result, Output: want},
		{Name: "record-index/default-write", Source: recordRows + "rows[Row(),Col()]" + write + result, Output: want},
		{Name: "record-index/class-write", Source: classRow + "Receiver().P" + write +
			"PrintLn(obj.F); PrintLn(saved[0]); PrintLn(a[0]);", Output: "RIJVS12\n5\n100\n"},
		{Name: "record-index/raised-index", Source: recordRows + `function Fail: Integer; begin Print('!'); raise Exception.Create('index'); end;
try rows[Row(),Col()].P[a[I()],Fail()] := RHS();
except on E: Exception do PrintLn(E.Message); end;` + result, Output: "RCI!index\n1\n1\n3\n3\n"},
		{Name: "record-index/bounds", Source: recordRows + `function Bad: Integer; begin Print('B'); Result := 1; end;
try rows[Row(),Col()][a[Bad()],J()] := RHS();
except on E: Exception do Print('caught'); end;` + result, Output: "RCBcaught1\n1\n3\n3\n"},
		{Name: "record-index/rebind-receiver", Source: "type T = record" + indexedStorage + `type Alias = T;
var rows: array of Alias; rows.SetLength(1);
var original := rows;
function Replace: Integer;
begin Print('V'); rows := []; Result := 8; end;
rows[Row()].P[a[I()],J()] := Replace();
PrintLn(original[0].F); PrintLn(rows.Length); PrintLn(a[0]);`, Output: "RIJVS13\n0\n5\n"},
		{Name: "record-index/raised-value", Source: recordRows + `function Fail: Integer; begin Print('!'); raise Exception.Create('value'); end;
try rows[Row(),Col()].P[a[I()],J()] := Fail();
except on E: Exception do PrintLn(E.Message); end;` + result, Output: "RCIJ!value\n1\n1\n3\n3\n"},
		{Name: "record-index/write-only", Source: `type TR = record
 F: Integer;
 procedure Store(var n: Integer; v: Integer); begin Inc(n); F := v+n; end;
 property P[var slot: Integer]: Integer write Store; default;
end;
var r: TR; var i := 3;
r.P[i] := 6; Print(r.F); Print(i); r[i] := 10; Print(r.F); Print(i);`, Output: "104155"},
	}
}

// IndexCompounds runs only in the default language. Compatibility mode
// rejects combined assignments at the operator.
func IndexCompounds() []Case {
	const compound = `[a[I()],J()] += RHS();`
	const result = `
PrintLn(rows[0,0].F); PrintLn(other.F); PrintLn(saved[0]); PrintLn(a[0]);`
	const want = "RCIJGVS20\n1\n6\n100\n"
	return []Case{
		{Name: "record-index/compound", Source: recordRows + "rows[Row(),Col()].P" + compound + result, Output: want},
		{Name: "record-index/default-compound", Source: recordRows + "rows[Row(),Col()]" + compound + result, Output: want},
		{Name: "record-index/class-compound", Source: classRow + "Receiver().P" + compound +
			"PrintLn(obj.F); PrintLn(saved[0]); PrintLn(a[0]);", Output: "RIJGVS20\n6\n100\n"},
		{Name: "record-index/class-default-compound", Source: classRow + "Receiver()" + compound +
			"PrintLn(obj.F); PrintLn(saved[0]); PrintLn(a[0]);", Output: "RIJGVS20\n6\n100\n"},
	}
}

// RecordIndexAccessors exercises bodies in their declaring scope. Forwarding
// changes the public parameter names without changing storage or evaluation.
func RecordIndexAccessors() []Case {
	const staticMethods = `type T = record
 class function Get(var i: Integer): Integer; begin Inc(i); Result := i; end;
 class procedure Put(var i: Integer; v: Integer); begin Inc(i); Print(v); end;
`
	const staticUse = ` property P[var j: Integer]: Integer read Get write Put;
 class procedure Test; begin var j := 3; Print(P[j]); Print(j); P[j] := 8; Print(j); end;
end; T.Test;`
	const implicit = `type T = record
 function Get(var i: Integer): Integer; begin Inc(i); Result := i; end;
 procedure Put(var i: Integer; v: Integer); begin Inc(i); Print(v); end;
 property P[var j: Integer]: Integer read Get write Put;
`
	const call = ` end;
end; var r: T; r.Test;`
	const bare = ` procedure Test; begin var j := 3; Print(P[j]); Print(j); P[j] := 8; Print(j);`
	const shadow = ` var j := 0; Print(P[j]); Print(j); P[j] := 8; Print(P[0]);`
	const members = `
 property P[a: Integer]: Integer read (a+1) write (F := Value+a);
 property Q[b: Integer]: Integer read P write P;
 property Last[c: Integer]: Integer read Q write Q; default;
end;
`
	const use = `var a := 100;
Print(r.P[3]); Print(r.Last[5]); r[7] := 2; Print(r.F); Print(a);`
	return []Case{
		{Name: "record-index/bare-index-result", Source: `type TR=record
 function Get(var n:Integer):Integer; begin Inc(n); Result:=n; end;
 property P[var i:Integer]:Integer read Get; default;
end;
var r:TR; var j:=3;
type Box=record
 function Give(i:Integer):TR; begin Print('B'); Result:=r; end;
 property Items[i:Integer]:TR read Give; default;
 procedure Test; begin Print(Items[0].P[j]); Print(j); Print(Items[0][j]); Print(j); end;
end;
var x:Box; x.Test;`, Output: "B44B55"},
		{Name: "record-index/bare-class-method", Source: staticMethods + staticUse, Output: "4485"},
		{Name: "record-index/bare-static", Source: staticMethods + " class" + staticUse, Output: "4485"},
		{Name: "record-index/bare", Source: implicit + bare + call, Output: "4485"},
		{Name: "record-index/self", Source: implicit + ` procedure Test; begin var j := 3; Print(Self.P[j]); Print(j); Self.P[j] := 8; Print(j);` + call, Output: "4485"},
		{Name: "record-index/bare-global", Source: "var P: array of Integer := [0,0,0,3];\n" + implicit + bare + call + " Print(P[3]);", Output: "44853"},
		{Name: "record-index/bare-local", Source: implicit + ` procedure Test; begin var P: array of Integer := [4];` + shadow + call, Output: "408"},
		{Name: "record-index/bare-parameter", Source: implicit + ` procedure Test(P: array of Integer); begin` + shadow + " end; end; var r: T; r.Test([4]);", Output: "408"},
		{Name: "record-index/bare-expression", Source: implicit + ` property Q[var k: Integer]: Integer read (P[k]) write (P[k] := Value);
 procedure Test; begin var j := 3; Print(Q[j]); Print(j); Q[j] := 8; Print(j);` + call, Output: "4485"},
		{Name: "record-index/expression", Source: "type T = record F: Integer;" + members + "var r: T; " + use, Output: "469100"},
		{Name: "record-index/expression-inline", Source: "var r: record F: Integer;" + members + use, Output: "469100"},
		{Name: "record-index/expression-anonymous", Source: "var r := record F := 0;" + members + use, Output: "469100"},
		{Name: "record-index/forward-expression", Source: `var bias := 2;
function Bump(var n: Integer): Integer;
begin Print('G'); Inc(n); Result := n; end;
type T = record
 private
  F: Integer;
  property P[var slot: Integer; const delta: Integer]: Integer
    read (Bump(slot)+delta+bias+Self.F) write (slot := Value+delta+bias);
  property Q[var x: Integer; const y: Integer]: Integer read P write P;
 public
  property Last[var i: Integer; const j: Integer]: Integer read Q write Q; default;
end;
procedure Use;
begin
 var r: T; var a := 3; var bias := 100;
 PrintLn(r.Last[a,1]); PrintLn(a);
 r[a,5] := 8; PrintLn(a); PrintLn(bias);
end;
Use();`, Output: "G7\n4\n15\n100\n"},
		{Name: "record-index/forward-method", Source: `type T = record
 F: Integer;
 function Get(var n: Integer): Integer;
 begin Print('G'); Inc(n); Result := n+F; end;
 procedure Put(var m: Integer; v: Integer);
 begin Print('S'); m += v; F := m; end;
 property P[var a: Integer]: Integer read Get write Put;
 property Q[var b: Integer]: Integer read P write P;
 property Last[var c: Integer]: Integer read Q write Q; default;
end;
var r: T; var i := 3;
Print(r[i]); Print(i); r.Last[i] := 2; Print(i); Print(r.F);`, Output: "G44S66"},
		{Name: "record-index/forward-static", Source: `type T = record
 class property P[var a: Integer]: Integer read (a+1) write (a := Value+1);
 class property Q[var b: Integer]: Integer read P write P; default;
end;
var i := 3; Print(T.Q[i]); T[i] := 5; Print(i);`, Output: "46"},
		{Name: "record-index/forward-split", Source: `var F := 10;
type T = record
 F: Integer;
 property Reader[var left: Integer]: Integer read (F+left);
 property Writer[var right: Integer]: Integer write (right := Value+F);
 property Both[var slot: Integer]: Integer read Reader write Writer;
end;
var r: T; r.F := 2; var i := 3;
Print(r.Both[i]); r.Both[i] := 7; Print(i); Print(F);`, Output: "5910"},
		{Name: "record-index/writer-reads", Source: `type T = record
 F: Integer;
 property P[a: Integer]: Integer read (F+a) write (F := Self.P[a]+Value);
end;
var r: T; r.F := 3; r.P[2] := 4; Print(r.F); Print(r.P[1]);`, Output: "910"},
		{Name: "record-index/forward-exception", Source: `function Check(var i: Integer): Integer;
begin Inc(i); if i<3 then raise Exception.Create('fail'); Result := i; end;
type T = record
 F: Integer;
 property P[var a: Integer]: Integer read (Check(a)) write (F := Check(a)+Value);
 property Q[var b: Integer]: Integer read P write P; default;
end;
var r: T; var i := 0;
try Print(r[i]); except on E: Exception do Print(E.Message); end;
Print(i);
try r.Q[i] := 9; except on E: Exception do Print(E.Message); end;
Print(i); Print(r.F); r[i] := 5; Print(r.F); Print(r.Q[i]); Print(i);`, Output: "fail1fail20844"},
	}
}
