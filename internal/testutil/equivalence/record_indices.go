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
	return []Case{
		{Name: "record-index/named", Source: "type TR = record" + member + "var r: TR;\n" + read, Output: want},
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
