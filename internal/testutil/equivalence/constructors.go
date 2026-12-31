package equivalence

// ConstructorSelections checks inherited defaults, hiding and receiver
// evaluation. Each body prints its own marker or increments a shared count.
func ConstructorSelections() []Case {
	const base = `var hits:=0;
type A=class
 constructor Create(N:Integer=7); overload; begin Inc(hits); Print(N); end;
end;
`
	const empty = "type B=class(A) end;\ntype C=class(B) end;\n"
	const calls = `var m:class of C:=C;
C.Create; C.Create(); C.Create(8);
new C; new C(); new C(8);
m.Create; m.Create(); m.Create(8);
new m; new m(); new m(8); Print('/'); Print(hits);`
	return []Case{
		{Name: "constructors/inherited", Source: base + empty + calls, Output: "778778778778/12"},
		{
			Name: "constructors/nearest",
			Source: base + `type B=class(A)
 constructor Create(N:Integer; K:Integer=9); overload; begin Inc(hits); Print('b'); Print(N); Print(K); end;
 constructor Create(N:Float); overload; begin Inc(hits); Print('f'); end;
end;
type C=class(B) end;
C.Create; C.Create(8); new C(8); new C(8,3); C.Create(2.5);
var m:class of A:=C; m.Create(8); Print('/'); Print(hits);`,
			Output: "7b89b89b83f8/6",
		},
		{
			Name: "constructors/forward",
			Source: `type A=class constructor Create(N:Integer=7); overload; end;
` + empty + `constructor A.Create(N:Integer); begin Print(N); end;
C.Create; C.Create(); new C; new C(8);`,
			Output: "7778",
		},
		{
			Name: "constructors/overloaded-parent",
			Source: base + `type B=class(A)
 constructor Create(s:String); overload; begin Inc(hits); Print(s); end;
end;
type C=class(B) end;
C.Create; C.Create(); new C; new C('s'); C.Create(8); Print('/'); Print(hits);`,
			Output: "777s8/5",
		},
		{
			Name: "constructors/explicit-zero",
			Source: base + `type B=class(A)
 constructor Create; overload; begin Inc(hits); Print('z'); end;
end;
type C=class(B) end;
` + calls,
			Output: "zz8zz8zz8zz8/12",
		},
		{
			Name: "constructors/derived-default",
			Source: `var hits:=0;
type A=class constructor Create; overload; begin Inc(hits); Print('a'); end; end;
type B=class(A)
 constructor Create(N:Integer=7); overload; begin Inc(hits); Print(N); end;
end;
type C=class(B) end;
` + calls,
			Output: "778778778778/12",
		},
		{
			Name: "constructors/implicit-zero",
			Source: `var hits:=0;
type A=class constructor Create(N:Integer); overload; begin Inc(hits); Print(N); end; end;
` + empty + calls,
			Output: "8888/4",
		},
		{
			Name: "constructors/virtual-default",
			Source: `type A=class
 constructor Create(N:Integer=7); overload; virtual; begin Print('a'); Print(N); end;
end;
type B=class(A)
 constructor Create(N:Integer=9); override; begin Print('b'); Print(N); end;
end;
type C=class(B) end;
var m:class of A:=C;
m.Create; m.Create(); new m; new m(); C.Create; new C;`,
			Output: "b7b7b7b7b9b9",
		},
		{
			Name: "constructors/named-default",
			Source: `type A=class
 constructor Build(N:Integer=5); overload; default; begin Print(N); end;
 constructor Create; begin Print('a'); end;
end;
type B=class(A) end;
type C=class(B) constructor Create; begin Print('c'); end; end;
new B; B.Create(); B.Build(); new C; C.Create;`,
			Output: "5a5cc",
		},
		{
			Name: "constructors/receiver",
			Source: base + empty + `type M=class of A;
function GetClass:M; begin Print('m'); Result:=C; end;
function Arg:Integer; begin Print('n'); Result:=8; end;
new (GetClass()); new (GetClass())(Arg()); Print('/'); Print(hits);`,
			Output: "m7mn8/2",
		},
	}
}
