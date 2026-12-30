package equivalence

// StoredVariant checks that an array of Variant boxes arithmetic results.
// See docs/decisions/compiler-backends.md#variant-expressions-across-compiler-targets.
func StoredVariant() Case {
	return Case{
		Name: "array storage",
		Source: `var a: Variant := 7; var b: Variant := 2;
var values: array of Variant;
values.Add(a+b); PrintLn(not values[0]);
values[0] := a+b; PrintLn(not values[0]);
values.Insert(0,a+b); PrintLn(not values[0]);
values.Add([a+b, a]); PrintLn(not values[2]); PrintLn(not values[3]);
values += a+b; PrintLn(not values[4]);
PrintLn(values.IndexOf(a+b)); PrintLn(values.IndexOf('9')); PrintLn(values.Length);`,
		Output: "False\nFalse\nFalse\nFalse\nFalse\nFalse\n0\n0\n5\n",
	}
}

// NativeVariants checks how the evaluator and compiled DWScript distinguish
// stored values from operation results and fresh slots from explicit values.
func NativeVariants() []Case {
	return []Case{
		{
			Name: "boolean and nil results",
			Source: `var a: Variant := 7; var x:=a+a;
x := False; PrintLn(not x); x := 7; PrintLn(not x);
try PrintLn(not VarAsType(1,0)) except PrintLn('caught') end;
var y: Variant := VarAsType(1,0);
PrintLn(not y); PrintLn(VarToStr(VarAsType(1,0)));`,
			Output: "True\n-8\ncaught\nTrue\n\n",
		},
		{
			Name: "array equality",
			Source: `var n: Variant := VarAsType(1,0); var empty: Variant;
var a: array of Variant;
a.Add(n); PrintLn(a.IndexOf(empty)); PrintLn(a.IndexOf(Unassigned));
PrintLn(a.Contains(Null)); PrintLn(a.Contains(0)); PrintLn(a.Remove(Unassigned));
a.Add(empty); PrintLn(a.IndexOf(0)); PrintLn(a.IndexOf(False));
a.Clear; a.Add(7); PrintLn(a.IndexOf(7.0));
PrintLn(a.IndexOf(7, 1)); PrintLn(a.IndexOf(7, 0));`,
			Output: "0\n0\nTrue\nFalse\n0\n0\n0\n0\n-1\n0\n",
		},
		{
			Name: "distinct map keys",
			Source: `var x: Variant := VarAsType(1,0); var y: Variant; var m: array[Variant] of String;
m[x] := 'nil'; PrintLn(m[y]); PrintLn(m[Unassigned]); PrintLn(m[Null]); PrintLn(m[x]);`,
			Output: "\n\n\nnil\n",
		},
		{
			// A JSON key matches by its text, so a JSON number shares an
			// entry with equal text but not with an Integer or Float.
			Name: "JSON map keys",
			Source: `var o := JSON.Parse('{"s":"a","t":"a","i":1,"j":1,"b":true,"n":null,"u":"null","l":[1],"k":[1]}');
var m: array[Variant] of Integer;
m[o.s] := 1; m[o.t] := 2; m['a'] := 3; PrintLn(m.Length); PrintLn(m[o.s]);
m.Clear; m[o.i] := 1; m[o.j] := 2; m['1'] := 3; PrintLn(m.Length); m[1] := 4; PrintLn(m.Length);
m.Clear; m[o.b] := 1; m['True'] := 2; PrintLn(m.Length); m[True] := 3; PrintLn(m.Length);
m.Clear; m[o.n] := 1; m[Null] := 2; m[o.u] := 3; PrintLn(m.Length);
m.Clear; m[o.l] := 1; m[o.k] := 2; m['[1]'] := 3; PrintLn(m.Length); m.Delete(o.k); PrintLn(m.Length);`,
			Output: "1\n3\n1\n2\n1\n2\n3\n1\n0\n",
		},
		{
			Name: "JSON array search",
			Source: `var o := JSON.Parse('{"s":"a","t":"a","i":1,"b":true,"n":null,"z":0,"l":[1],"k":[1]}');
var a: array of Variant; a.Add(o.s); a.Add(o.i); a.Add(o.b); a.Add(o.n); a.Add(o.l);
PrintLn(a.IndexOf(o.t)); PrintLn(a.IndexOf('a')); PrintLn(a.IndexOf(1.0)); PrintLn(a.IndexOf(True));
PrintLn(a.IndexOf(Null)); PrintLn(a.IndexOf(o.k)); PrintLn(a.IndexOf(o.z)); PrintLn(o.t in a); PrintLn('b' in a);`,
			Output: "0\n0\n1\n2\n3\n4\n-1\nTrue\nFalse\n",
		},
		{
			Name: "JSON numeric conversions",
			Source: `var a: Variant := JSON.Parse('2');
try PrintLn(VarToInt(a)); except PrintLn('int') end;
try PrintLn(VarToFloat(a)); except PrintLn('float') end;
try PrintLn(VarToIntDef(a,7)); except PrintLn('intdef') end;
try PrintLn(Integer(a)); except PrintLn('integer') end;
try PrintLn(Float(a)); except PrintLn('floatcast') end;
try PrintLn(VarAsType(a,20)); except PrintLn('astype') end;
PrintLn(VarType(a)); PrintLn(VarIsNumeric(a));`,
			Output: "int\nfloat\n7\n2\n2\nastype\n5\nTrue\n",
		},
		{
			Name: "JSON boolean conversions",
			Source: `var a: Variant := JSON.Parse('true'); var b: Variant := JSON.Parse('false');
PrintLn(VarType(a)); PrintLn(VarIsNumeric(b)); PrintLn(VarToStr(a)); PrintLn(VarToStr(b));
try PrintLn(VarAsType(a,11)) except PrintLn('asbool') end;
try PrintLn(VarToInt(b)) except PrintLn('int') end;
PrintLn(Integer(a)); PrintLn(Integer(b)); PrintLn(VarToFloatDef(b,7.0));`,
			Output: "11\nFalse\nTrue\nFalse\nasbool\nint\n1\n0\n7\n",
		},
		{
			Name: "JSON null conversions",
			Source: `var x: Variant := JSON.Parse('null');
try PrintLn(VarToInt(x)) except PrintLn('int') end;
try PrintLn(VarToFloat(x)) except PrintLn('float') end;
try PrintLn(VarAsType(x,11)) except PrintLn('asbool') end;
PrintLn(VarToIntDef(x,7)); PrintLn(VarToFloatDef(x,7.0));
PrintLn(VarToStr(x)); PrintLn(VarAsType(x,8));
try PrintLn(Integer(x)) except PrintLn('integer') end;
try PrintLn(Float(x)) except PrintLn('real') end;`,
			Output: "int\nfloat\nasbool\n7\n7\nnull\nnull\ninteger\nreal\n",
		},
		{
			Name: "reassignment",
			Source: `var a: Variant := 7; var b: Variant := 2;
var v: Variant := a+b;
PrintLn(not v); v += b; PrintLn(not v); v:=a+b; PrintLn(not v);
var x := a+b; PrintLn(not x); x:=a+b; PrintLn(not x);
v:=1; PrintLn(not v); v:=a; PrintLn(not v);
x:=11; PrintLn(not x); x:=b; PrintLn(not x);`,
			Output: "False\n-12\n-10\n-10\n-10\n-2\n-8\n-12\n-3\n",
		},
		{
			Name: "array search and format",
			Source: `var a: Variant := 7; var b: Variant := 2;
var values: array of Variant;
values.Add(a+b); PrintLn(values[0]); PrintLn(values.IndexOf(9)); PrintLn(values.IndexOf(a+b));
PrintLn(Format('%d',values)); PrintLn(values.Contains(9));
values[0]:=a+b; PrintLn(values.IndexOf(9));`,
			Output: "9\n0\n0\n9\nTrue\n0\n",
		},
		{
			Name: "array removal",
			Source: `var a: Variant := 7; var b: Variant := 2;
var values: array of Variant;
values.Add(Unassigned); var e: Variant;
PrintLn(values.IndexOf(e)); PrintLn(values.IndexOf(Unassigned));
values.Clear; values.Add(a+b); PrintLn(values.Contains(9)); PrintLn(values.Remove(9)); PrintLn(values.Length);`,
			Output: "0\n0\nTrue\n0\n0\n",
		},
		{
			Name: "JSON numeric arguments",
			Source: `var a: Variant := JSON.Parse('2');
try PrintLn(Round(a)); except PrintLn('round') end;
try PrintLn(Abs(a)); except PrintLn('abs') end;
try PrintLn(Max(a,3)); except PrintLn('max') end;
try PrintLn(Ord(a)); except PrintLn('ord') end;
PrintLn(VarToFloatDef(a,7.0));
try PrintLn(Format('%d',[a])); except PrintLn('format') end;`,
			Output: "round\nabs\nmax\nord\n7\nformat\n",
		},
		{
			Name: "JSON null concatenation",
			Source: `var x: Variant := JSON.Parse('null');
PrintLn(x + 'x'); PrintLn('x' + x);
try PrintLn(x + 1) except PrintLn('invalid') end;
var y: Variant := Null; try PrintLn(y + 's') except PrintLn('invalid') end;`,
			Output: "nullx\nxnull\ninvalid\ninvalid\n",
		},
		{
			Name: "map key",
			Source: `var a: Variant := 7; var b: Variant := 2;
var m: array[Variant] of String; m[a+b] := 'foo'; PrintLn(m[9]); PrintLn(m[a+b]);`,
			Output: "foo\nfoo\n",
		},
		{
			Name: "nil cast",
			Source: `var x: Variant := nil; var y: Variant := VarAsType(1,0);
PrintLn(String(x)); PrintLn(VarToStr(x)); PrintLn(String(y)); PrintLn(VarToStr(y));`,
			Output: "nil\n\nnil\n\n",
		},
		{
			Name: "numeric consumers",
			Source: `var vf: Variant := 5.5;
var i: Variant := 7;
PrintLn(Round(vf*3)); PrintLn(Abs(-i));
PrintLn(Min(i+1, 9)); PrintLn(Max(3, vf*2));
PrintLn(VarType(i+i)); PrintLn(VarToInt(i+i));
PrintLn(VarToStr(vf*3)); PrintLn(FloatToStr(vf*2));
PrintLn(VarIsNumeric(i+i)); PrintLn(VarToFloatDef(i+i, 0.0));
PrintLn(Ord(i+i)); PrintLn(Ord('x'+i));`,
			Output: "16\n7\n8\n11\n20\n14\n16.5\n11\nTrue\n14\n14\n120\n",
		},
		{
			Name: "builtin results",
			Source: `var i:Variant:=7; PrintLn(not VarAsType(i + i, 20)); PrintLn(not Variant(i+i));
PrintLn(not Max(i+i,1)); PrintLn(not Abs(-i)); PrintLn(not Max(i, 1));`,
			Output: "-15\nFalse\n-15\n-8\n-8\n",
		},
		{
			Name: "nil number text",
			Source: `var x: Variant := nil;
try PrintLn(IntToStr(x)) except PrintLn('int') end;
try PrintLn(FloatToStr(x)) except PrintLn('float') end;`,
			Output: "int\nfloat\n",
		},
		{
			Name: "nil receiver",
			Source: `var i: IInterface; var k: Variant := i; var n: Variant := nil; var e: Variant;
PrintLn(k===n); PrintLn(k=n); PrintLn(k=Null); PrintLn(k=nil); PrintLn(k=Unassigned); PrintLn(k=e);`,
			Output: "False\nTrue\nTrue\nTrue\nTrue\nTrue\n",
		},
		{
			Name: "nil operands",
			Source: `var x: Variant := nil;
try PrintLn(x + 'x') except PrintLn('nil_string') end;
try PrintLn(x + 3) except PrintLn('nil_integer') end;
try PrintLn(x < 3) except PrintLn('nil_order') end;
try PrintLn(Round(x)) except PrintLn('nil_round') end; PrintLn(not x);`,
			Output: "nil_string\nnil_integer\nnil_order\nnil_round\nTrue\n",
		},
		{
			Name: "result binding",
			Source: `var a: Variant := 7; var b: Variant := 2;
var inferred := a + b; var v: Variant := a + b;
PrintLn(not inferred); PrintLn(not v);
PrintLn(not (if True then a + b else a));
PrintLn(not (if False then a + b else a));
PrintLn(not (a + b ?? a));
PrintLn(not (a ?? a + b));
PrintLn(not Variant(a + b));
function GetValue: Variant; begin Result := a + b end;
PrintLn(not GetValue());
procedure UseValue(v: Variant); begin PrintLn(not v) end;
UseValue(a + b);
v := a + b; PrintLn(not v); v += b; PrintLn(not v);`,
			Output: "-10\nFalse\n-10\nFalse\n-10\nFalse\nFalse\nFalse\nFalse\nFalse\n-12\n",
		},
		{
			Name: "nil value",
			Source: `var x: Variant := nil; var y: Variant := 0;
PrintLn(x = y); PrintLn(nil = y); PrintLn(y <> (nil));
PrintLn(nil = x); PrintLn(x = nil);
PrintLn(x); PrintLn(VarIsEmpty(x)); PrintLn(VarIsNull(x)); PrintLn(Defined(x));
PrintLn(VarType(x)); PrintLn(VarToStr(x));`,
			Output: "False\nFalse\nTrue\nTrue\nTrue\nnil\nFalse\nFalse\nTrue\n0\n\n",
		},
		{
			Name: "nil conversion",
			Source: `var x: Variant := VarAsType(1, 0); var y: Variant := nil;
var e: Variant; var q: Variant := Unassigned;
PrintLn(VarIsEmpty(x)); PrintLn(VarIsNull(x)); PrintLn(VarIsClear(x));
PrintLn(VarType(x)); PrintLn(x); PrintLn(x === y);
PrintLn(x === e); PrintLn(x === q); PrintLn(x = 0);
PrintLn(x = e); PrintLn(e = x); PrintLn(VarToStr(x));`,
			Output: "False\nFalse\nFalse\n0\nnil\nTrue\nFalse\nFalse\nFalse\nTrue\nTrue\n\n",
		},
		{
			Name: "not errors",
			Source: `var a: Variant := 1; var b: Variant := 2;
try PrintLn(not (a / b)) except PrintLn('float') end;
try PrintLn(not (a + 'x')) except PrintLn('string') end;
PrintLn(not not a); PrintLn(not (if True then a else b));`,
			Output: "float\nstring\nTrue\nFalse\n",
		},
		{
			Name: "nil conversions",
			Source: `var x: Variant := nil; var u: Variant := Unassigned;
try PrintLn(Integer(x)) except PrintLn('integer') end;
try PrintLn(Float(x)) except PrintLn('float') end;
PrintLn(VarToInt(x)); PrintLn(VarToFloat(x));
PrintLn(VarToIntDef(x, 4)); PrintLn(VarToFloatDef(x, 2.0));
PrintLn(VarToInt(u)); PrintLn(VarToFloat(u));
PrintLn(VarToIntDef(u, 4)); PrintLn(VarToFloatDef(u, 2.0));`,
			Output: "integer\nfloat\n0\n0\n4\n0\n0\n0\n4\n2\n",
		},
		{
			Name: "numeric kinds",
			Source: `var i: Variant := 1;
var f: Variant := 1.0;
var s: Variant := '1';
PrintLn(i = f); PrintLn(i === f);
PrintLn(f === i); PrintLn(i === i);
PrintLn(i = s); PrintLn(i === s);
PrintLn(JSON.Parse('1') === i); PrintLn(JSON.Parse('1.0') === i);
PrintLn(JSON.Parse('1') === f); PrintLn(JSON.Parse('1.0') === f);
var highValue: Variant := 9007199254740993;
var lowValue: Variant := 9007199254740992;
PrintLn(highValue === lowValue); PrintLn(highValue = lowValue);
PrintLn(highValue = '9007199254740993');`,
			Output: "True\nFalse\nFalse\nTrue\nTrue\nFalse\nTrue\nFalse\nFalse\nTrue\nFalse\nFalse\nTrue\n",
		},
		{
			Name: "empty values",
			Source: `var empty: Variant;
var zero: Variant := 0;
var missing := JSON.Parse('{}');
PrintLn(empty = 0); PrintLn(0.0 = empty); PrintLn(empty = '');
PrintLn(empty <> False); PrintLn(empty = 1); PrintLn('abc' = empty);
PrintLn(zero = empty); PrintLn(empty = zero); PrintLn(zero <> empty);
PrintLn(missing.x = 0); PrintLn(0 = missing.x);
PrintLn(zero = missing.x); PrintLn(missing.x <> zero);
PrintLn(missing.x = JSON.Parse('false')); PrintLn(missing.x = JSON.Parse('[]'));
PrintLn(missing.x === zero); PrintLn(missing.x === empty);`,
			Output: "True\nTrue\nTrue\nFalse\nFalse\nFalse\nTrue\nTrue\nFalse\nTrue\nTrue\nTrue\nFalse\nTrue\nFalse\nFalse\nTrue\n",
		},
		{
			Name: "explicit unassigned",
			Source: `var empty: Variant;
var cleared: Variant := Unassigned;
var n: Variant := Null;
var zero: Variant := 0;
PrintLn(cleared = zero); PrintLn(zero = Unassigned);
PrintLn(0 = cleared); PrintLn(cleared <> 0);
PrintLn(zero = nil); PrintLn(zero = n);
PrintLn(cleared = n); PrintLn(cleared = empty);
PrintLn(cleared === empty); PrintLn(cleared === n);
PrintLn(empty = nil); PrintLn(empty === Unassigned);
PrintLn(VarType(cleared)); PrintLn(VarIsEmpty(cleared)); PrintLn(VarIsNull(cleared));
PrintLn(VarIsClear(cleared)); PrintLn(Defined(cleared));`,
			Output: "False\nFalse\nFalse\nTrue\nFalse\nFalse\nTrue\nTrue\nTrue\nFalse\nTrue\nTrue\n0\nTrue\nFalse\nTrue\nFalse\n",
		},
		{
			Name: "not",
			Source: `var a: Variant := 7; var b: Variant := 2;
PrintLn(not a); PrintLn(not (a));
PrintLn(not (a or b)); PrintLn(not (a and b)); PrintLn(not (a xor b));
PrintLn(not (a + b)); PrintLn(not (-a)); PrintLn(not not (a or b));
var stored: Variant := a or b;
PrintLn(not stored);
a := True; b := False;
PrintLn(not (a or b)); PrintLn(not (a and b));
PrintLn(not (a xor b)); PrintLn(not b);`,
			Output: "False\nFalse\n-8\n-3\n-6\n-10\n6\n7\nFalse\nFalse\nTrue\nFalse\nTrue\n",
		},
	}
}
