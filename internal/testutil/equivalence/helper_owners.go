package equivalence

// HelperOwners exercises the compiler's choice of helper and the receiver
// passed to the selected method. Each declaration has a distinct marker.
func HelperOwners() []Case {
	const classes = `type B = class end;
type C = class(B) end;
`
	const inherited = `type H = helper for B
 function Pick(v: Integer): String; overload; begin Result := 'I'; end;
 function Pick(v: String): String; overload; begin Result := 'S'; end;
 function Echo: String; begin Result := Pick('a'); end;
end;
`
	const calls = `var o := C.Create;
Print(o.Pick(1)); Print(o.Pick('a')); Print(H.Pick(o,'a')); Print(o.Echo());`
	const (
		start    = "type T = class end;\ntype H = helper for T\n"
		instance = " function Pick(v: Integer): String; overload; begin Result := 'I'+Self.ClassName; end;\n"
		class    = " class function Pick(v: String): String; overload; begin Result := 'C'+Self.ClassName; end;\n"
		static   = " class function Pick(v: Boolean): String; overload; static; begin Result := 'S'; end;\n"
		obj      = "end;\nvar o := T.Create;\n"
		explicit = "Print(H.Pick(o,1)); Print(H.Pick(T,'x')); Print(H.Pick(true));"
	)
	return []Case{
		{
			Name: "helper-owner/same-name",
			Units: map[string]string{"U.pas": `unit U; interface
type H = helper for Integer
 function Pick(v: Integer): String; overload;
 function Pick(v: String): String; overload;
 function Echo: String;
end;
implementation
function H.Pick(v: String): String; begin Result := 'S'; end;
function H.Pick(v: Integer): String; begin Result := 'I'; end;
function H.Echo: String; begin Result := Pick('x'); end;
end.`},
			Source: `uses U;
type H = helper for Integer
 function Pick(v: Integer): String; overload; begin Result := 'L'; end;
end;
var n := 1;
Print(n.Pick(1)); Print(n.Echo()); Print(H.Pick(n,1));`,
			Output: "LSL",
		},
		{
			Name: "helper-owner/class-first-argument",
			Source: classes + `type M = class of B;
type H = helper for B
 class function Pick(m: M; n: Integer): String; overload; static; begin Result := m.ClassName+IntToStr(n); end;
 class function Pick(s: String): String; overload; begin Result := Self.ClassName+s; end;
end;
var o: B := C.Create; Print(o.Pick(3)); Print(B.Pick(1)); Print(o.Pick('a')); Print(H.Pick(C,2));`,
			Output: "C3B1CaC2",
		},
		{
			Name:   "helper-owner/instance-class-static",
			Source: start + instance + class + static + obj + "Print(o.Pick('x')); Print(T.Pick('x')); " + explicit,
			Output: "CTCTITCTS",
		},
		{
			Name:   "helper-owner/static-class-instance",
			Source: start + static + class + instance + obj + "Print(o.Pick('x')); Print(T.Pick('x')); " + explicit,
			Output: "CTCTITCTS",
		},
		{
			Name: "helper-owner/body-instance",
			Source: start + instance + class + " procedure Apply; begin Print(Pick(1)); end;\n" + obj +
				"o.Apply(); Print(o.Pick('x')); Print(H.Pick(o,1));",
			Output: "ITCTIT",
		},
		{
			Name: "helper-owner/body-class",
			Source: start + class + instance + " class procedure Apply; begin Print(Pick('x')); end;\n" + obj +
				"T.Apply(); Print(o.Pick(1)); Print(H.Pick(T,'x'));",
			Output: "CTITCT",
		},
		{
			Name: "helper-owner/written-self",
			Source: start + instance + static + " procedure Apply; begin Print(Pick(Self,1)); end;\n" +
				obj + "o.Apply(); Print(o.Pick(true)); Print(o.Pick(o,1)); Print(H.Pick(o,1));",
			Output: "ITSITIT",
		},
		{
			Name: "helper-owner/implicit-first-argument",
			Source: `type H = helper for Integer
 class function Pick(n: Integer; s: String): String; overload; static; begin Result := IntToStr(n)+s; end;
 function Pick(v: Integer): Integer; overload; begin Result := Self+v; end;
 procedure Apply; begin Print(Pick('x')); end;
end;
var n := 7; Print(n.Pick(2)); Print(n.Pick('z')); n.Apply(); Print(H.Pick(3,'a'));`,
			Output: "97z7x3a",
		},
		{Name: "helper-owner/derived", Source: classes + inherited + calls, Output: "ISSS"},
		{
			Name: "helper-owner/nearest",
			Source: classes + inherited + `type D = class(C) end;
type G = helper for C
 function Pick(v: Integer): String; overload; begin Result := 'C'; end;
end;
var o := D.Create; var b1: B := o;
Print(o.Pick(1)); Print(b1.Pick('a')); Print(o.Echo()); Print(H.Pick(o,1));`,
			Output: "CSSI",
		},
		{
			Name: "helper-owner/unit",
			Units: map[string]string{"U.pas": "unit U; interface\n" + classes + `type H = helper for B
 function Pick(v: Integer): String; overload;
 function Pick(v: String): String; overload;
 function Echo: String;
end;
implementation
function H.Pick(v: String): String; begin Result := 'S'; end;
function H.Pick(v: Integer): String; begin Result := 'I'; end;
function H.Echo: String; begin Result := Pick('a'); end;
end.`},
			Source: "uses U;\n" + calls,
			Output: "ISSS",
		},
		{
			Name: "helper-owner/local",
			Units: map[string]string{"U.pas": `unit U; interface
type Exported = helper for Integer
 function Pick(v: Integer): String; overload;
 function Pick(v: String): String; overload;
 function Echo: String;
end;
implementation
function Exported.Pick(v: String): String; begin Result := 'S'; end;
function Exported.Pick(v: Integer): String; begin Result := 'I'; end;
function Exported.Echo: String; begin Result := Pick('x'); end;
end.`},
			Source: `uses U;
type LocalHelper = helper for Integer
 function Pick(v: Integer): String; overload; begin Result := 'L'; end;
end;
var n := 1;
Print(n.Pick(1)); Print(Exported.Pick(n,'x')); Print(n.Echo());`,
			Output: "LSS",
		},
		{
			Name: "helper-owner/alias",
			Source: `type Num = Integer;
type H = strict helper for Integer
 function Pick(v: Integer): String; overload; begin Result := 'I'; end;
end;
type A = strict helper for Num
 function Pick(v: Integer): String; overload; begin Result := 'A'; end;
end;
var n: Num := 2; var i := 1;
Print(n.Pick(1)); Print(i.Pick(1)); Print(Integer(n).Pick(1)); Print(Num(i).Pick(1));`,
			Output: "AIIA",
		},
		{
			Name: "helper-owner/alias-fallback",
			Source: `type Num = Integer;
type H = helper for Num
 function Pick(v: Integer): Integer; overload; begin Result := Self+v; end;
end;
var n := 1; Print(n.Pick(2));`,
			Output: "3",
		},
		{
			Name: "helper-owner/metaclass",
			Source: classes + `type M = class of B;
type H = helper for M
 class function Pick(v: Integer): String; overload; begin Result := 'M'; end;
 class function Pick(v: String): String; overload; begin Result := 'S'; end;
end;
var meta: M := C; Print(meta.Pick(1)); Print(C.Pick('x')); Print(H.Pick(1));`,
			Output: "MSM",
		},
		{
			Name: "helper-owner/class-self",
			Source: classes + `type H = helper for B
 class function Pick(v: Integer): String; overload; begin if Self=C then Result:=Self.ClassName else Result:='?'; end;
 class function Pick(v: String): String; overload; begin Result := Self.ClassName; end;
end;
var o: B := C.Create;
Print(o.Pick(1)); Print(B.Pick('x')); Print(C.Pick(1)); Print(H.Pick(C, 1));`,
			Output: "CBCC",
		},
		{
			Name: "helper-owner/shadow",
			Source: `type H = helper for Integer
 function Pick(v: Integer): String; overload; begin Result := 'I'; end;
 function Pick(v: String): String; overload; begin Result := 'S'; end;
 procedure Run(Pick: function(n:Integer):String); begin Print(Pick(1)); end;
end;
function Local(n:Integer):String; begin Result:='L'; end;
procedure UseHelper(H:Integer); begin H.Run(@Local); Print(H.Pick(2)); end;
UseHelper(1);`,
			Output: "LI",
		},
	}
}
