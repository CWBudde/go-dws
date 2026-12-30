package equivalence

// WritableArguments exercises write-back through each bytecode migration path.
func WritableArguments() []Case {
	const write = "procedure P(var n: Integer); begin n := 42; end; "
	const owner = `type T=class n:Integer;
 destructor Destroy; override; begin PrintLn(n) end;
end;
`
	const params = "(var n: Integer; var o:T)"
	const body = "begin o:=nil; n:=42; PrintLn('assigned'); end;"
	const proc = "procedure P" + params + "; " + body + "\n"
	const call = "var obj:=new T; P(obj.n,obj); PrintLn('done');"
	const assigned = "assigned\n42\ndone\n"
	return []Case{
		{Name: "local", Source: write + "var x := 1; P(x); PrintLn(x);", Output: "42\n"},
		{Name: "lambda", Source: "var P := lambda(var n: Integer) begin n := 42; end; var x := 1; P(x); PrintLn(x);", Output: "42\n"},
		{Name: "aliases", Source: "procedure P(var x, y: Integer); begin x := 20; y := x + 22; end; var n := 1; P(n,n); PrintLn(n);", Output: "42\n"},
		{Name: "index", Source: write + "var a: array of Integer := [1,2]; P(a[1]); PrintLn(a[1]);", Output: "42\n"},
		{Name: "grouped", Source: write + "var x:=1; P((x)); var a:=[3]; P(((a[0]))); PrintLn(x); PrintLn(a[0]);", Output: "42\n42\n"},
		{Name: "field", Source: owner + proc + call, Output: assigned},
		{Name: "grouped field", Source: owner + proc + "var obj:=new T; P(((obj.n)),obj); PrintLn('done');", Output: assigned},
		{Name: "callback field", Source: owner + proc + "var cb:procedure" + params + ":=@P; var obj:=new T; cb(obj.n,obj); PrintLn('done');", Output: assigned},
		{Name: "interface field", Source: owner + "type I=interface procedure Apply" + params + "; end; type Worker=class(TObject,I) procedure Apply" + params + "; " + body +
			" end; var w:I:=new Worker; var obj:=new T; w.Apply(obj.n,obj); PrintLn('done');", Output: assigned},
		{Name: "nested record", Source: `type R=record n:Integer; end;
type T=class data:R; destructor Destroy; override; begin PrintLn(data.n) end; end;
` + proc + "var obj:=new T; P(obj.data.n,obj); PrintLn('done');", Output: "0\nassigned\ndone\n"},
		{Name: "nested array", Source: `type R=record n:Integer; end;
type T=class data:array[1..3] of R; destructor Destroy; override; begin PrintLn(data[1].n) end; end;
` + proc + "var obj:=new T; P(obj.data[1].n,obj); PrintLn('done');", Output: "0\nassigned\ndone\n"},
		{Name: "map insertion", Source: `type R=record n:Integer; end; var m:array[String] of R;
` + write + "P(m['missing'].n); PrintLn(m.Length); PrintLn(m['missing'].n);", Output: "1\n42\n"},
		{Name: "field unwind", Source: owner + "procedure P" + params + "; begin o:=nil; n:=42; raise Exception.Create('stop'); end; " +
			"var obj:=new T; try P(obj.n,obj) except PrintLn('caught') end;", Output: "42\ncaught\n"},
		{Name: "later argument", Source: owner + `var obj:=new T;
function Clear:Integer; begin obj:=nil; Result:=42; end;
procedure SetN(var n: Integer; x:Integer); begin n:=x; PrintLn('assigned') end;
SetN(obj.n,Clear()); PrintLn('done');`, Output: assigned},
		{Name: "later argument unwind", Source: owner + `var obj:=new T;
function Fail:Integer; begin obj:=nil; PrintLn('fail'); raise Exception.Create('stop') end;
procedure SetN(var n: Integer; x:Integer); begin n:=x; PrintLn('assigned') end;
try SetN(obj.n,Fail()) except PrintLn('caught') end;`, Output: "fail\n0\ncaught\n"},
		{Name: "import", Units: map[string]string{"U.pas": "unit U; interface procedure P(var n: Integer); implementation " + write + "end."}, Source: "uses U; var x := 1; P(x); PrintLn(x);", Output: "42\n"},
	}
}
