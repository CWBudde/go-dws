package frontend

import "testing"

func TestCompile_CallableMemberDiagnostics(t *testing.T) {
	const signature = "type F = function(x: Integer): Integer;\n"
	for _, tc := range []struct{ name, declaration string }{
		{"record", "type T = record cb:F; end;"},
		{"class", "type T = class cb:F; end;"},
		{"record property", "type T = record data:F; property cb:F read data; end;"},
		{"class property", "type T = class data:F; property cb:F read data; end;"},
		{"interface property", "type T = interface function GetCB:F; property cb:F read GetCB; end;"},
		{"inherited interface property", "type I = interface function GetCB:F; property cb:F read GetCB; end; type T = interface(I) end;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prefix := signature + tc.declaration + "\nvar r:T;\n"
			assertCallableDiagnostics(t, prefix+"Print(r.cb(3)); var copy:F := (r.cb); Print(copy(4));")
			assertCallableDiagnostics(t, prefix+`Print(r.cb());
Print(r.cb (1,2));
Print((r.cb)());
Print(r.cb(true));
Print(r.CB
  ());`,
				`Syntax Error: More arguments expected [line: 4, column: 11]`,
				`Syntax Error: Too many arguments [line: 5, column: 12]`,
				`Syntax Error: More arguments expected [line: 6, column: 13]`,
				`Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 7, column: 12]`,
				`Hint: "CB" does not match case of declaration ("cb") [line: 8, column: 9]`,
				`Syntax Error: More arguments expected [line: 9, column: 3]`)
		})
	}
}

func TestCompile_CallableMemberChildOrder(t *testing.T) {
	assertCallableDiagnostics(t, `type F = function(x:Integer):Integer;
type T = record cb:F; end;
function Bad(x:Integer):Integer; begin Result:=x; end;
var r:T;
Print(r.cb(Bad(true),Bad(false)));`,
		`Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 5, column: 16]`,
		`Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 5, column: 26]`,
		`Syntax Error: Too many arguments [line: 5, column: 11]`)
}

func TestCompile_CallableMemberImplicitSelf(t *testing.T) {
	for _, decl := range []string{"record cb:F;", "class cb:F;", "record data:F; property cb:F read data;", "class data:F; property cb:F read data;"} {
		t.Run(decl, func(t *testing.T) {
			prefix := "type F = function(x:Integer):Integer;\ntype T = " + decl + "\n"
			assertCallableDiagnostics(t, prefix+` procedure Check; begin
   cb();
   Self.cb();
 end;
end;`,
				`Syntax Error: More arguments expected [line: 4, column: 6]`,
				`Syntax Error: More arguments expected [line: 5, column: 11]`)
			assertCallableDiagnostics(t, prefix+` procedure Check(cb:procedure); begin
   cb();
   Self.cb(3);
 end;
end;`)
		})
	}
}

func TestCompile_CallableMemberOrd(t *testing.T) {
	assertCallableDiagnostics(t, `type R = record function Ord(x:Float):Integer; begin Result:=1; end; end;
type T = class function Ord(x:Float):Integer; begin Result:=2; end; end;
type I = interface function Ord(x:Float):Integer; end;
var rec:R; var obj:T; var view:I;
Print(rec.Ord(1.5)); Print(obj.Ord(1.5)); Print(view.Ord(1.5));
Print(rec.Ord()); Print(obj.Ord()); Print(view.Ord());`,
		`Syntax Error: More arguments expected [line: 6, column: 11]`,
		`Syntax Error: More arguments expected [line: 6, column: 29]`,
		`Syntax Error: More arguments expected [line: 6, column: 48]`)
}

func TestCompile_CallableMemberSpecialName(t *testing.T) {
	for _, owner := range []string{"record", "class"} {
		t.Run(owner, func(t *testing.T) {
			assertCallableDiagnostics(t, "type T = "+owner+`
 function Ord(x:Float):Integer; begin Result:=1; end;
 procedure Check; begin
   Print(Self.Ord(1.5));
   Print(Ord('A'));
   Print(Ord(1.5));
 end;
end;`, `Syntax Error: Invalid Operands [line: 6, column: 14]`)
		})
	}
}

func TestCompile_CallableMemberAccess(t *testing.T) {
	for _, owner := range []string{"class", "record"} {
		t.Run(owner, func(t *testing.T) {
			prefix := "type F = function(x:Integer):Integer;\ntype T = " + owner + " "
			assertCallableDiagnostics(t, prefix+"private cb:F; end;\nvar r:T;\nPrint(r.cb(3));",
				`Syntax Error: Member symbol "cb" is not visible from this scope [line: 4, column: 9]`)
			assertCallableDiagnostics(t, prefix+"data:F; property cb:F write data; end;\nvar r:T;\nPrint(r.cb(3));",
				`Syntax Error: Cannot read a write only property [line: 4, column: 9]`)
			const private = "private data:F; property cb:F read data; public function Run:Integer; begin Result:=cb(3); end; end;\nvar r:T;\n"
			assertCallableDiagnostics(t, prefix+private+`Print(r.cb(3));
Print((r.cb)(3));
var copy:F:=@r.cb;`,
				`Syntax Error: Member symbol "cb" is not visible from this scope [line: 4, column: 9]`,
				`Syntax Error: Member symbol "cb" is not visible from this scope [line: 5, column: 10]`,
				`Syntax Error: Member symbol "cb" is not visible from this scope [line: 6, column: 16]`)
			assertCallableDiagnostics(t, prefix+"private data:F; public property cb:F read data; end;\nvar r:T;\nPrint(r.cb(3));")
		})
	}
}

func TestCompile_CallableMemberInheritedProperty(t *testing.T) {
	assertCallableDiagnostics(t, `type F=function(x:Integer):Integer;
type A=class private data:F; protected property cb:F read data; end;
type B=class(A) function Run:Integer; begin Result:=cb(3)+Self.cb(4); end; end;
var r:B;
Print(r.cb(3));`,
		`Syntax Error: Member symbol "cb" is not visible from this scope [line: 5, column: 9]`)
}

func TestCompile_CallableMemberDefaults(t *testing.T) {
	assertCallableDiagnostics(t, `type Required = function(x:Integer):Integer;
type Optional = function(x:Integer=7):Integer;
type Pair = function(x:Integer; y:Integer=4):Integer;
type T = record a:Required; b:Optional; c:Pair; end;
function Twice(x:Integer=2):Integer; begin Result:=x*2; end;
var r:T;
r.a:=@Twice; r.b:=@Twice;
Print(r.b()); Print((r.b)()); Print(r.c(3));
Print(r.a()); Print(r.c()); Print(r.b(1,2));`,
		`Syntax Error: More arguments expected [line: 9, column: 10]`,
		`Syntax Error: More arguments expected [line: 9, column: 24]`,
		`Syntax Error: Too many arguments [line: 9, column: 38]`)
}

func TestCompile_CallableMemberBare(t *testing.T) {
	const prefix = `type F=function(i:Integer):Integer;
type T=record cb:F;end;
var r:T;
`
	assertCallableDiagnostics(t, prefix+`r.cb;
(r.cb);
Print(r.cb);
Print((r.cb));
Print(r.cb
  );
Print((r.cb)
  );`,
		`Syntax Error: More arguments expected [line: 4, column: 5]`,
		`Syntax Error: More arguments expected [line: 5, column: 7]`,
		`Syntax Error: More arguments expected [line: 6, column: 11]`,
		`Syntax Error: More arguments expected [line: 7, column: 13]`,
		`Syntax Error: More arguments expected [line: 9, column: 3]`,
		`Syntax Error: More arguments expected [line: 11, column: 3]`)
	assertCallableDiagnostics(t, prefix+`var f1:F:=(r.cb);
var f2:F:=@r.cb;
Print(Assigned(r.cb)); Print(Assigned((r.cb)));`)
}
