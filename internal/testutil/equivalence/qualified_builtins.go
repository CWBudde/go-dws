package equivalence

// QualifiedBuiltins exercises the same unit-local binding through direct
// calls, implicit calls, captured references and ordinary value receivers.
func QualifiedBuiltins() []Case {
	return []Case{
		{
			Name: "qualified-builtin/calls",
			Source: `Default.PrintLn(Internal.Abs(-3));
Print(iNtErNaL.ABS(-1.5));
Print(Internal.IntToStr(42));
Print(Internal.sIN(0));
Print(Internal.Pi > 3);`,
			Output: "3\n1.5420True",
		},
		{
			Name: "qualified-builtin/references",
			Source: `type TInt = function(x: Integer): Integer;
type TReal = function(x: Float): Float;
var f: TInt := Internal.Abs;
var g: TReal := @Internal.Abs;
var h := @Internal.UpperCase;
Print(f(-4)); Print(g(-0.25)); Print(h('ok'));`,
			Output: "40.25OK",
		},
		{
			Name: "qualified-builtin/inferred-square",
			Source: `var f := @Internal.Sqr;
var v: Variant := 4;
Print(f(3)); Print(f(1.5)); Print(f(v));
v := 2.5; Print(f(v));`,
			Output: "92.25166.25",
		},
		{
			Name: "qualified-builtin/reference-context",
			Source: `type TF = function: Float;
type TI = function(x: Integer): Integer;
var p: TF := Internal.Pi;
var f: TI := Abs;
var g: TI := @Abs;
var h := @Internal.Abs;
Print(p()>3); Print(f(-2)); Print(g(-3)); Print(h(-4));`,
			Output: "True234",
		},
		{
			Name: "qualified-builtin/argument",
			Source: `var count := 0;
function Next: Integer; begin Inc(count); Result := -6; end;
procedure Use(Abs: Integer); begin Print(Internal.Abs(Abs)); end;
Use(Next()); Print(count);`,
			Output: "61",
		},
		{
			Name: "qualified-builtin/method",
			Source: `var i := -5;
Print(i.Abs); Print((-3).Abs()); Print((-2.5).Abs); Print((-1.5).Abs()); Print(0.0.Sin()); Print((-2).Sqr);`,
			Output: "532.51.504",
		},
		{
			Name: "qualified-builtin/value-receiver",
			Source: `type T = class
 function Abs(x: Integer): Integer; begin Result := x+10; end;
end;
procedure Show(Internal: T); begin Print(Internal.Abs(-3)); end;
Show(new T); Print(Internal.Abs(-3));`,
			Output: "73",
		},
		{
			Name: "qualified-builtin/shadowed-unit",
			Source: `uses Internal;
type T = class
 Internal: Integer;
 procedure P; begin Print(Internal.Abs()); Print(Internal.Abs); end;
end;
var obj := new T; obj.Internal := -4; obj.P();`,
			Output: "44",
		},
		{
			Name: "qualified-builtin/source-unit",
			Units: map[string]string{
				"Internal.pas": "unit Internal; interface function Abs(S: String): String; implementation function Abs(S: String): String; begin Result := S+'!'; end; end.",
			},
			Source: "uses Internal; Print(Internal.Abs('unit'));", Output: "unit!",
		},
		{
			Name:   "qualified-builtin/by-reference",
			Source: "var q, r: Integer; Internal.DivMod(17, 5, q, r); Print(q); Print(r);",
			Output: "32",
		},
	}
}
