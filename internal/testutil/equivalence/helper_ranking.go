package equivalence

// HelperRanking distinguishes static overload selection from runtime values.
func HelperRanking() []Case {
	const (
		integer = " function Pick(x: Integer): String; overload; begin Result := 'I'; end;\n"
		float   = " function Pick(x: Float): String; overload; begin Result := 'F'; end;\n"
		variant = " function Pick(x: Variant): String; overload; begin Result := 'V'; end;\n"
		open    = "type H = helper for Integer\n"
		probe   = " function Probe(v: Variant): String; begin Result := Pick(v); end;\n"
		values  = "end;\nvar n:=1; var v:Variant:=1;\n"
		read    = "Print(n.Pick(1)); Print(n.Pick(1.5)); Print(n.Pick(v)); Print(H.Pick(n,v)); Print(n.Probe(v));"
		first   = " function Tie(x: Integer; y: Float): String; overload; begin Result:='A'; end;\n"
		second  = " function Tie(x: Float; y: Integer): String; overload; begin Result:='B'; end;\n"
		tie     = "end;\nvar n:=1; Print(n.Tie(1,1)); Print(H.Tie(n,1,1)); Print(n.Tie(1,2.0)); Print(n.Tie(2.0,1));"
	)
	return []Case{
		{Name: "helper-rank/variant", Source: open + integer + float + probe + values + read, Output: "IFFFF"},
		{Name: "helper-rank/reversed", Source: open + float + integer + probe + values + read, Output: "IFFFF"},
		{Name: "helper-rank/exact", Source: open + integer + float + variant + probe + values + read, Output: "IFVVV"},
		{Name: "helper-rank/tied", Source: open + first + second + tie, Output: "AAAB"},
		{Name: "helper-rank/tied-reversed", Source: open + second + first + tie, Output: "BBAB"},
		{
			Name: "helper-rank/boxing",
			Source: open + ` function Pick(x: Integer; y: Float): String; overload; begin Result:='I'; end;
 function Pick(x: Variant; y: Variant): String; overload; begin Result:='V'; end;
 function Pack(a: Variant; b,c,d,e: Integer): String; overload; begin Result:='B'; end;
 function Pack(a,b,c,d,e: Float): String; overload; begin Result:='F'; end;
` + values + `Print(n.Pick(v,1)); Print(n.Pick(1,1)); Print(n.Pack(1,2,3,4,5)); Print(n.Pack('x',2,3,4,5));`,
			Output: "VIFB",
		},
		{
			Name: "helper-rank/variant-compatibility",
			Source: "type F=function(i:Integer):Integer;\n" + open + ` function Pick(v:array of Integer):String; overload; begin Result:='A'; end;
 function Pick(v:Integer):String; overload; begin Result:='I'; end;
 function Call(v:F):String; overload; begin Result:='F'; end;
 function Call(v:Integer):String; overload; begin Result:='i'; end;
` + values + `Print(n.Pick(v)); Print(n.Call(v));`,
			Output: "Ii",
		},
		{
			Name: "helper-rank/ordinary-method",
			Source: integer + float + `type T=class
 function Choose(x:Integer):String; overload; begin Result:='i'; end;
 function Choose(x:Float):String; overload; begin Result:='f'; end;
end;
var v:Variant:=1; var o:=T.Create;
Print(Pick(1)); Print(Pick(1.5)); Print(Pick(v));
Print(o.Choose(1)); Print(o.Choose(1.5)); Print(o.Choose(v));`,
			Output: "IFFiff",
		},
		{
			Name: "helper-rank/implicit-owner",
			Source: `type A=class
 function Choose(x:Integer; y:Float):String; overload; begin Result:='a'; end;
end;
type B=class(A)
 function Choose(x:Float; y:Integer):String; overload; begin Result:='b'; end;
 function Probe:String; begin Result:=Choose(1,1)+Self.Choose(1,1)+Choose(1,1.5); end;
end;
var o:=B.Create; Print(o.Probe());`,
			Output: "bba",
		},
		{
			Name: "helper-rank/inherited",
			Source: `type A=class
 function Choose(x:Integer; y:Float):String; overload; begin Result:='a'; end;
end;
type B=class(A)
 function Choose(x:Float; y:Integer):String; overload; begin Result:='b'; end;
end;
type C=class(B) end;
type HA=helper for A
 function Pick(x:Integer):String; overload; begin Result:='A'; end;
end;
type HB=helper for B
 function Pick(x:Float):String; overload; begin Result:='B'; end;
end;
var o:=C.Create; var parent:A:=o;
Print(o.Choose(1,1)); Print(o.Choose(1,1.5)); Print(o.Choose(1.5,1));
Print(o.Pick(1)); Print(parent.Pick(1)); Print(HA.Pick(o,1));`,
			Output: "babBAA",
		},
	}
}
