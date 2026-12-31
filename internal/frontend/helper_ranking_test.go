package frontend

import (
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_HelperRankingTie(t *testing.T) {
	const src = `type H = helper for Integer
 procedure Pick(x: Integer; y: Float); overload; begin end;
 procedure Pick(x: Float; y: Integer); overload; begin end;
 procedure Probe; begin Pick(1,1); end;
end;
var n := 1;
n.Pick(1,1);
H.Pick(n,1,1);
n.Pick(1,1.5);`
	assertCallableDiagnostics(t, src,
		`Hint: Ambiguous matching overloads of "Pick" [line: 4, column: 25]`,
		`Hint: Ambiguous matching overloads of "Pick" [line: 7, column: 3]`,
		`Hint: Ambiguous matching overloads of "Pick" [line: 8, column: 3]`)
	if got := Compile(src, "", semantic.HintsLevelDisabled).DiagnosticStrings(); len(got) > 0 {
		t.Fatal(got)
	}
}

func TestCompile_HelperRankingContext(t *testing.T) {
	assertCallableDiagnostics(t, `type H = helper for Integer
 procedure Pick(v:array of Integer); overload; begin end;
 procedure Pick(v:array of String); overload; begin end;
end;
var n := 1;
n.Pick([]);
H.Pick(n,[]);
n.Pick([2]);`,
		`Hint: Ambiguous matching overloads of "Pick" [line: 6, column: 3]`,
		`Hint: Ambiguous matching overloads of "Pick" [line: 7, column: 3]`)

	const callbacks = `type F=function(i:Integer):Integer;
type G=function(s:String):Integer;
type H = helper for Integer
 procedure Pick(v:F); overload; begin end;
 procedure Pick(v:G); overload; begin end;
end;
var n:=1;
`
	assertCallableDiagnostics(t, callbacks+"n.Pick(nil);",
		`Hint: Ambiguous matching overloads of "Pick" [line: 8, column: 3]`)
	assertCallableDiagnostics(t, callbacks+"n.Pick(lambda(i:Integer)=>i*2);")
	assertCallableDiagnostics(t, callbacks+"n.Pick(lambda(i)=>i*2);\nn.Pick(true);",
		`Syntax Error: Colon ":" expected [line: 8, column: 16]`)
}

func TestCompile_HelperRankingCommonArgumentErrors(t *testing.T) {
	assertCallableDiagnostics(t, `function Other(v: Integer): Integer; begin Result := v; end;
type H = helper for Integer
 function Inner(v: Integer): Integer; overload; begin Result:=v; end;
 procedure Take(v: Integer; w: String); overload; begin end;
 procedure Take(v: Integer; w: Integer); overload; begin end;
end;
var n:=1;
n.Take(n.Inner(true), Other(true));`,
		`Syntax Error: There is no overloaded version of "Inner" that can be called with these arguments [line: 8, column: 10]`,
		`Syntax Error: Argument 0 expects type "Integer" instead of "Boolean" [line: 8, column: 29]`,
		`Syntax Error: There is no overloaded version of "Take" that can be called with these arguments [line: 8, column: 3]`)
}

// With conflicting callback types, a bare routine has a call reading.
// The missing argument belongs to the child, just as in an explicit Fn().
func TestCompile_HelperRankingCallbackErrors(t *testing.T) {
	const types = `type F=function(i:Integer):Integer;
type G=function(s:String):Integer;
`
	const helper = `type H=helper for Integer
 procedure Pick(v:F); overload; begin end;
 procedure Pick(v:G); overload; begin end;
end;
var n:=1;
`
	const single = types + "function Fn(i:Integer):Integer; begin Result:=i; end;\n" + helper
	const overloaded = types + `function Fn(i:Integer):Integer; overload; begin Result:=i; end;
function Fn(s:String):Integer; overload; begin Result:=99; end;
` + helper
	assertCallableDiagnostics(t, single+"n.Pick(@Fn); n.Pick((@Fn));")
	for _, call := range []string{"n.Pick(Fn);", "n.Pick(Fn());"} {
		assertCallableDiagnostics(t, single+call,
			`Syntax Error: More arguments expected [line: 9, column: 8]`,
			`Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 9, column: 3]`)
		assertCallableDiagnostics(t, overloaded+call,
			`Syntax Error: There is no overloaded version of "Fn" that can be called with these arguments [line: 10, column: 8]`,
			`Syntax Error: There is no overloaded version of "Pick" that can be called with these arguments [line: 10, column: 3]`)
	}
}

func TestCompile_HelperRankingVariantCompatibility(t *testing.T) {
	assertCallableDiagnostics(t, `type F=function(i:Integer):Integer;
type H = helper for Integer
 procedure Take(v:array of Integer); overload; begin end;
 procedure Read(v:F); overload; begin end;
 procedure Box(v:Variant); overload; begin end;
end;
var n:=1; var v:Variant:=1;
n.Take(v);
n.Read(v);
n.Box([1,2]);
n.Box(1);`,
		`Syntax Error: There is no overloaded version of "Take" that can be called with these arguments [line: 8, column: 3]`,
		`Syntax Error: There is no overloaded version of "Read" that can be called with these arguments [line: 9, column: 3]`,
		`Syntax Error: There is no overloaded version of "Box" that can be called with these arguments [line: 10, column: 3]`)
}
