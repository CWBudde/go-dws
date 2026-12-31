package frontend

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
)

func TestCompile_PropertyCallReads(t *testing.T) {
	const script = `type TBase = class
 function Get(i: Integer): Integer; begin Print('G'); Result := 10+i; end;
 property Prop[i: Integer]: Integer read Get reintroduce; default;
end;
type T = class(TBase)
 function Read: Integer;
end;
function T.Read: Integer;
begin Result := EXPR; end;
var Obj := new T;
Print(Obj.Read);`
	for _, tc := range []struct{ expr, want string }{
		{"Prop[3]", ""},
		{"Prop()[3]", `Hint: Property "Prop" reintroduced a method, you should remove empty brackets () [line: 9, column: 21]`},
		{"Self.Prop[3]", ""},
		{"inherited Prop[3]", ""},
		{"Prop[True]", `Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 9, column: 21]`},
		{"Prop[1,2]", `Syntax Error: Too many arguments [line: 9, column: 21]`},
		{"Prop[3]()", `Syntax Error: Not a method [line: 9, column: 24]`},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			checkPropertyDiagnostics(t, strings.Replace(script, "EXPR", tc.expr, 1), tc.want)
		})
	}
	const grid = `type TInts = array of Integer;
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
	for _, tc := range []struct{ expr, want string }{
		{"Obj[I(),J()]", ""},
		{"Obj()[I(),J()]", "Syntax Error: Not a method [line: 11, column: 10]"},
		{"Obj.Grid[I(),J()]", ""},
		{"Obj.Rows[I()][J()]", ""},
		{"Obj.Rows[I(),J()]", "Syntax Error: Too many arguments [line: 11, column: 15]"},
		{"Obj.Grid[I()][J()]", `Syntax Error: More arguments expected [line: 11, column: 15]
Syntax Error: Array expected [line: 11, column: 20]`},
		{"Obj.Grid()[I()][J()]", `Hint: Property "Grid" reintroduced a method, you should remove empty brackets () [line: 11, column: 15]
Syntax Error: More arguments expected [line: 11, column: 16]
Syntax Error: Array expected [line: 11, column: 22]`},
	} {
		t.Run(tc.expr, func(t *testing.T) {
			checkPropertyDiagnostics(t, grid+"Print("+tc.expr+");", tc.want)
		})
	}
}

func TestCompile_PropertyCallDirectives(t *testing.T) {
	const script = `type TBase = class
 function Get(a, tag: Integer): Integer; begin Print('G'); Print(a); Print(tag); Result := a+tag; end;
 procedure Put(a, tag, v: Integer); begin Print('S'); Print(a); Print(tag); Print(v); end;
 property P[i: Integer]: Integer index 7 read Get write Put reintroduce; default;
end;
type T = class(TBase)
 procedure Test;
end;
procedure T.Test;
begin
 STMT
end;
var Obj := new T;
Obj.Test;`
	const typeError = `Syntax Error: Argument 0 expects type "Integer" instead of "Boolean"`
	const valueError = `Syntax Error: Argument 2 expects type "Integer" instead of "Boolean"`
	const varError = `Syntax Error: Argument 1 (tag) cannot be passed as Var-parameter`
	const hint = `Hint: Property "P" reintroduced a method, you should remove empty brackets ()`
	for _, tc := range []struct{ stmt, want string }{
		{"Print(Self.P[3]); P[3] := 4; inherited P[3] := 4;", ""},
		{"Print(Self.P[True]);", typeError + " [line: 11, column: 14]"},
		{"Print(inherited P()[True]);", hint + " [line: 11, column: 19]\n" + typeError + " [line: 11, column: 20]"},
		{"Self.P[True] := 4;", typeError + " [line: 11, column: 8]"},
		{"Self.P[3] := True;", valueError + " [line: 11, column: 8]"},
		{"P[3] := True;", valueError + " [line: 11, column: 3]"},
		{"inherited P[True] := True;", typeError + " [line: 11, column: 13]\n" + valueError + " [line: 11, column: 13]"},
		{"Self.P[3,7] := 4;", "Syntax Error: Too many arguments [line: 11, column: 8]"},
		{"Self.P[] := 4;", "Syntax Error: More arguments expected [line: 11, column: 8]"},
		{"Print(Self.P[]);", "Syntax Error: More arguments expected [line: 11, column: 14]"},
	} {
		t.Run(tc.stmt, func(t *testing.T) { checkPropertyDiagnostics(t, strings.Replace(script, "STMT", tc.stmt, 1), tc.want) })
	}
	t.Run("directive is a value", func(t *testing.T) {
		source := strings.NewReplacer("a, tag: Integer", "a: Integer; var tag: Integer", "a, tag, v: Integer", "a: Integer; var tag: Integer; v: Integer", "STMT", "Print(Self.P[3]);\n inherited P[3] := 4;").Replace(script)
		checkPropertyDiagnostics(t, source, varError+" [line: 11, column: 14]\n"+varError+" [line: 12, column: 13]")
	})
	t.Run("explicit index default mismatch", func(t *testing.T) {
		const msg = "Syntax Error: Parameter 0 (i) - default value at implementation does not match declaration or forward"
		source := strings.NewReplacer("a, tag: Integer", "a, tag: Integer = 0", "a, tag, v: Integer", "a, tag, v: Integer = 0", "STMT", "").Replace(script)
		checkPropertyDiagnostics(t, source, msg+" [line: 4, column: 47]\n"+`Syntax Error: Method "Get" has incompatible parameters [line: 4, column: 47]`+"\n"+msg+" [line: 4, column: 57]\n"+`Syntax Error: Method "Put" has incompatible parameters [line: 4, column: 57]`)
	})
	t.Run("nonconstant directive", func(t *testing.T) {
		source := "var v := 1;\n" + strings.NewReplacer("index 7", "index v", "STMT", "").Replace(script)
		checkPropertyDiagnostics(t, source, "Syntax Error: Constant expression expected [line: 5, column: 42]")
	})
}

func TestCompile_PropertyCallDirectiveEmptyGroup(t *testing.T) {
	const prefix = `type T = class
 function Get(a: Integer; tag: Integer = 4): Integer; begin Result := a+tag; end;
 property P[i: Integer]: Integer index 7 read Get;
end;
var Obj := new T;
`
	opts := Options{SkipTypeCheck: true}
	source := prefix + "Print(Obj.P[]);"
	const provisional = "Syntax Error: Expression expected [line: 6, column: 13]"
	if got := strings.Join(ParseWithOptions(source, opts).DiagnosticStrings(), "\n"); got != provisional {
		t.Fatalf("parser diagnostics = %q", got)
	}
	for _, tc := range []struct{ source, want string }{
		{source, ""},
		{source + " UnknownName;", ""},
		{source + " {$ERROR 'after'}", "Compile Error: after [line: 6, column: 19]"},
		{prefix + "var a: array of Integer; Print(a[]);", "Syntax Error: Expression expected [line: 6, column: 34]"},
		{prefix + "Print(Obj.P[1;);", `Syntax Error: "]" expected [line: 6, column: 14]
Syntax Error: ")" expected [line: 6, column: 14]`},
	} {
		r := CompileWithOptions(tc.source, opts)
		if got := strings.Join(r.DiagnosticStrings(), "\n"); got != tc.want {
			t.Errorf("%s\ngot %q, want %q", tc.source, got, tc.want)
		}
		if r.Analyzer != nil || r.SemanticAttempted || r.SemanticSuccessful || r.SemanticInfo != nil {
			t.Errorf("unchecked compilation exposed a checked program")
		}
	}
}

func TestCompile_PropertyCallWrites(t *testing.T) {
	const scalar = `type T = class
 f: Integer;
 function Get: Integer; begin Print('G'); Result := f; end;
 procedure Put(v: Integer); begin Print('S'); Print(v); f := v; end;
 property Prop: Integer read Get write Put reintroduce;
 property Plain: Integer read Get write Put;
 property Field: Integer read f write f reintroduce;
 property ReadOnly: Integer read Get reintroduce;
 property WriteOnly: Integer write Put reintroduce;
end;
var Obj := new T;
function F: T; begin Print('F'); Result := Obj; end;
function V: Integer; begin Print('V'); Result := 3; end;
`
	const indexed = `type T = class
 function Get(i: Integer): Integer; begin Print('G'); Result := i; end;
 procedure Put(i,v: Integer); begin Print('S'); Print(i); Print(v); end;
 property Prop[i: Integer]: Integer read Get write Put reintroduce; default;
 property Plain[i: Integer]: Integer read Get write Put;
 property ReadOnly[i: Integer]: Integer read Get reintroduce;
 property WriteOnly[i: Integer]: Integer write Put reintroduce;
end;
var Obj := new T;
function F: T; begin Print('F'); Result := Obj; end;
function I: Integer; begin Print('I'); Result := 2; end;
function V: Integer; begin Print('V'); Result := 3; end;
`
	const callback = `type TFunc = function: Integer;
function Answer: Integer; begin Print('C'); Result := 42; end;
type T = class
 function Get: TFunc; begin Print('G'); Result := @Answer; end;
 function None: TFunc; begin Print('N'); Result := nil; end;
 property Prop: TFunc read Get reintroduce;
 property Plain: TFunc read Get;
 property Nope: TFunc read None reintroduce;
end;
var Obj := new T;
`
	const hint = `Hint: Property "Prop" reintroduced a method, you should remove empty brackets ()`
	const bad = `Syntax Error: Invalid Instruction - function or assignment expected`
	const ro = `Syntax Error: Cannot set a value for a read-only property`
	for _, tc := range []struct{ prefix, stmt, want string }{
		{scalar, "Obj.Prop := 2;", ""},
		{scalar, "Obj.Prop() := 2;", hint + " [line: 14, column: 9]"},
		{scalar, "Obj.Prop() := True;", hint + ` [line: 14, column: 9]
Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 14, column: 10]`},
		{scalar, "Obj.ReadOnly() := V();", `Hint: Property "ReadOnly" reintroduced a method, you should remove empty brackets () [line: 14, column: 13]
` + ro + " [line: 14, column: 14]"},
		{scalar, "Obj.Plain() := V();", bad + " [line: 14, column: 5]\nSyntax Error: Not a method [line: 14, column: 10]"},
		{scalar, "F() := Obj;", "Syntax Error: invalid assignment target [line: 14, column: 5]"},
		{scalar, "Obj.Get() := 1;", "Syntax Error: invalid assignment target [line: 14, column: 11]"},
		{indexed, "Obj.Prop() := 2;", hint + " [line: 13, column: 9]\nSyntax Error: More arguments expected [line: 13, column: 10]"},
		{indexed, "Print(Obj.Prop());", hint + " [line: 13, column: 15]\nSyntax Error: More arguments expected [line: 13, column: 16]"},
		{indexed, "Obj.Prop[I()] := 2;", ""},
		{indexed, "Obj.Prop()[I()] := 2;", hint + " [line: 13, column: 9]"},
		{indexed, "Obj.Prop()[True] := False;", hint + ` [line: 13, column: 9]
Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 13, column: 10]
Syntax Error: Argument 1 expects type "Integer" instead of "Boolean" [line: 13, column: 10]`},
		{indexed, "Obj.ReadOnly()[I()] := V();", `Hint: Property "ReadOnly" reintroduced a method, you should remove empty brackets () [line: 13, column: 13]
` + ro + " [line: 13, column: 14]"},
		{indexed, "Obj.Plain()[Missing] := Unknown;", bad + " [line: 13, column: 5]\nSyntax Error: Not a method [line: 13, column: 10]"},
		{callback, "var p: TFunc := Obj.Prop;", ""},
		{callback, "var p: TFunc := Obj.Prop();", hint + " [line: 11, column: 25]"},
		{callback, "Print(Obj.Prop()());", hint + " [line: 11, column: 15]"},
		{callback, "Print(Obj.Plain());", ""},
		{callback, "Print(Obj.Plain()());", "Syntax Error: Not a method [line: 11, column: 18]"},
	} {
		t.Run(tc.stmt, func(t *testing.T) { checkPropertyDiagnostics(t, tc.prefix+tc.stmt, tc.want) })
	}
}

func TestCompile_PropertyCallCompounds(t *testing.T) {
	want := map[string]string{
		"property-call/compound-scalar": `Hint: Property "Prop" reintroduced a method, you should remove empty brackets () [line: 14, column: 9]
Syntax Error: Cannot use combined assignment on property [line: 14, column: 12]
Hint: Property "Field" reintroduced a method, you should remove empty brackets () [line: 14, column: 46]
Syntax Error: Cannot use combined assignment on property [line: 14, column: 49]`,
		"property-call/compound-index": `Hint: Property "Prop" reintroduced a method, you should remove empty brackets () [line: 13, column: 7]
Syntax Error: Cannot use combined assignment on property [line: 13, column: 15]`,
	}
	for _, tc := range equivalence.PropertyCallCompounds() {
		t.Run(tc.Name, func(t *testing.T) {
			opts := Options{DWScriptCompatibility: true, HintsLevel: semantic.HintsLevelNormal, DisableSymbolDictionaryDiagnostics: true}
			result := CompileWithOptions(tc.Source, opts)
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want[tc.Name] || got == "" {
				t.Fatalf("got %q, want %q", got, want[tc.Name])
			}
		})
	}
}
