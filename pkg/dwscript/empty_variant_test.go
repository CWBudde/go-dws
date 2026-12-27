package dwscript

import (
	"strings"
	"testing"
)

func TestEmptyVariantCasts(t *testing.T) {
	const explicit = `PrintLn(Integer(v), Float(v)+0.5, Boolean(v), '[', String(v), ']');`
	const as = `PrintLn(v as Integer, (v as Float)+0.5, v as Boolean, '[', v as String, ']');`
	const typed = `var i:Integer:=v; var f:Float:=v; var b:Boolean:=v; var s:String:=v;
PrintLn(i+0,f+0.5,b,'['+s+']');`
	const empty = "00.5False[]\n"
	const null = "00.5False[Null]\n"
	const prefix = `type TKind = (Red, Blue); type TBits = set of TKind; var v: Variant;`
	for _, tc := range []struct{ name, script, output, failure string }{
		{"fresh", explicit + as, empty + empty, ""},
		{"clear", `v:=7; VarClear(v);` + explicit + as, empty + empty, ""},
		{"unassigned", `v:=Unassigned;` + explicit + as, empty + empty, ""},
		{"null", `v:=Null;` + explicit + as, null + null, ""},
		{"typed", typed, empty, ""},
		{"typed null", `v:=Null;` + typed, null, ""},
		{"typed clear", `v:=5; VarClear(v);` + typed, empty, ""},
		{"typed assigned", `v:=2;` + typed, "22.5True[2]\n", ""},
		{"typed literal", `var i:Integer:=Unassigned; var s:String:=Null; PrintLn(i+1, '['+s+']');`, "1[Null]\n", ""},
		{"numeric string", `v:='001'; var b:Boolean:=v; PrintLn(b,Boolean(v),v as Boolean);`, "TrueTrueTrue\n", ""},
		{"non-integer string", `for var s in ['-3','0.5','inf',' true '] do begin v:=s; var b:Boolean:=v; Print(b,Boolean(v),v as Boolean); end;`,
			strings.Repeat("False", 12), ""},
		{"nested failure", `v:='x'; try Print(Integer(v as Integer)) except Print('caught') end;`, "caught", ""},
		{"exception", `function Fail:Variant; begin raise Exception.Create('stop') end;
try Print(Integer(Fail())) except Print('caught') end;`, "caught", ""},
		{"by ref", `procedure Clear(var x: Variant); begin VarClear(x); end;
v:=42; Clear(v); PrintLn(v as Integer); v:=3.5; PrintLn(Ord(v));`, "0\n4\n", ""},
		{"reassigned", `v:=4; VarClear(v); v:=3.5; PrintLn(v as Integer,Ord(v));`, "44\n", ""},
		{"alias", `type TAlias=Integer; PrintLn(TAlias(v));`, "0\n", ""},
		{"alias as", `type TAlias=Integer; PrintLn(v as TAlias);`, "0\n", ""},
		{"literal", `PrintLn(Unassigned as Integer, Null as Float, Unassigned as Boolean, Null as String);`, "00FalseNull\n", ""},
		{"default", `PrintLn(Integer(Default(Variant)));`, "0\n", ""},
		{"record", `type TRec=record Field:Variant; end; var r:TRec; PrintLn(Integer(r.Field),r.Field as Boolean);`, "0False\n", ""},
		{"class field", `type TObj=class Field:Variant; end; var x:=TObj.Create; PrintLn(Float(x.Field));`, "0\n", ""},
		{"static", `var a:array[1..2] of Variant; PrintLn(Integer(a[1]),a[2] as Boolean);`, "0False\n", ""},
		{"dynamic", `var a:array of Variant; SetLength(a,1); a.SetLength(2); PrintLn(Integer(a[0]),a[1] as Boolean);`, "0False\n", ""},
		{"result", `function F:Variant; begin end; PrintLn(Integer(F()));`, "0\n", ""},
		{"local", `procedure P; begin var a: Variant; PrintLn(a as Boolean, Integer(a)) end; P;`, "False0\n", ""},
		{"class as", `PrintLn((v as TObject)=nil);`, "True\n", ""},
		{"clear class as", `v:=3; VarClear(v); PrintLn((v as TObject)=nil);`, "True\n", ""},
		{"assigned scalar", `v:=2; PrintLn(Integer(v),v as Boolean,Float(v),String(v));`, "2True22\n", ""},
		{"unassigned class as", `v:=Unassigned; PrintLn((v as TObject)=nil);`, "True\n", ""},
		{"class", `Print(TObject(v));`, "", "cannot cast UNASSIGNED to TObject"},
		{"set", `Print(TBits(v));`, "", "cannot cast UNASSIGNED to set TBits"},
		{"enum", `PrintLn(TKind(v)=Red,Ord(TKind(v)));`, "True0\n", ""},
		{"enum null", `v:=Null; PrintLn(TKind(v)=Red,Ord(TKind(v)));`, "True0\n", ""},
		{"ord", `Print(Ord(v));`, "", "Ord() expects"},
		{"ord null", `v:=Null; Print(Ord(v));`, "", "Ord() expects"},
		{"bad string", `v:='x'; Print(Integer(v));`, "", "cannot convert string"},
	} {
		for _, checked := range []bool{true, false} {
			name := "checked"
			if !checked {
				name = "unchecked"
			}
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				engine, err := New(WithTypeCheck(checked), WithOutput(nil))
				if err != nil {
					t.Fatal(err)
				}
				program, err := engine.Compile(prefix + tc.script)
				if err != nil {
					t.Fatal(err)
				}
				for i := range 2 {
					result, err := engine.Run(program)
					if tc.failure == "" && err != nil || tc.failure != "" && (err == nil || !strings.Contains(err.Error(), tc.failure)) {
						t.Fatalf("run %d: error %v, want %q", i, err, tc.failure)
					}
					if result == nil || result.Success != (tc.failure == "") || result.Output != tc.output {
						t.Fatalf("run %d: got %+v, want output %q", i, result, tc.output)
					}
				}
			})
		}
	}
}
