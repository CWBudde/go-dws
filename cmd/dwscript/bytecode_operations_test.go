package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/testutil/equivalence"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func migrationOperations(t *testing.T) []equivalence.Case {
	t.Helper()
	cases := []equivalence.Case{
		{Name: "fresh state", Source: "var i:=1; i:=i+1; PrintLn(i);", Output: "2\n"},
		{Name: "implicit call", Source: "procedure Q; begin PrintLn(42); end; Q;", Output: "42\n"},
		{Name: "nested call", Source: "procedure Q; begin PrintLn(42); end; procedure P; begin Q(); end; P();", Output: "42\n"},
		{Name: "unit order", Units: map[string]string{
			"Base.pas":  "unit Base; interface implementation initialization PrintLn('init Base'); finalization PrintLn('final Base'); end.",
			"Probe.pas": "unit Probe; interface uses Base; procedure P(x: Integer); implementation procedure P(x: Integer); begin PrintLn(x); end; initialization PrintLn('init Probe'); finalization PrintLn('final Probe'); end.",
		}, Source: "uses Probe; P(42);", Output: "init Base\ninit Probe\n42\nfinal Probe\nfinal Base\n"},
		{Name: "position", Source: "PrintLn('before'); PrintLn(5 div 0);", Output: "before\n", Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Division by zero", Line: 1, Column: 30}},
	}
	for _, example := range []struct{ name, output string }{
		{"bytecode_vm_record_static", "Static Record Methods Test\n=====================================\nHello from TTest static method!\nNumber: 42\nSum: 42\nProduct: 42\n=====================================\nSUCCESS: Static Record Methods verified!\n"},
		{"test_array_bytecode", "0\n0\n3\n3\n1\n-1\n2\ndone\n"},
		{"test_field_initializers_bytecode", "Field1: 42\nField2: Hello\nField3: 100\nField initializers work!\n"},
	} {
		src, err := os.ReadFile("../../testdata/" + example.name + ".dws")
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, equivalence.Case{Name: example.name, Source: string(src), Output: example.output})
	}
	return cases
}

// TestBytecodeOperations checks every public route against the same fixed
// observations. A fresh directory per route prevents writes leaking into a
// different run. The API compiles once and the artifact runs without source.
func TestBytecodeOperations(t *testing.T) {
	checkBytecodeOperations(t, append(equivalence.Cases(), migrationOperations(t)...))
}

func TestBytecodeUnitOwnership(t *testing.T) {
	const object = `type T=class
 n:Integer;
 constructor Create(i:Integer); begin n:=i end;
 destructor Destroy; override; begin PrintLn('drop'+IntToStr(n)) end;
end;
`
	const base = "unit Base; interface implementation " + object + "var a:=new T(1); "
	const final = "finalization PrintLn('final'); end."
	unit := map[string]string{"Base.pas": base + final}
	checkBytecodeOperations(t, []equivalence.Case{
		{Name: "no finalizer", Units: map[string]string{"Base.pas": base + "end."}, Source: "uses Base; PrintLn(42);", Output: "42\ndrop1\n"},
		{Name: "early", Units: unit, Source: "uses Base; PrintLn(42); Exit;", Output: "42\nfinal\ndrop1\n"},
		{Name: "exception", Units: unit, Source: "uses Base; PrintLn(42); PrintLn(1 div 0);", Output: "42\nfinal\ndrop1\n",
			Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Division by zero", Line: 1, Column: 35}},
		{Name: "alias", Units: map[string]string{"Base.pas": base + "var b:=a; " + final}, Source: "uses Base; PrintLn(42);", Output: "42\nfinal\ndrop1\n"},
		{Name: "release after last finalizer", Units: map[string]string{"Base.pas": "unit Base; interface implementation " + final},
			Source: "uses Base; " + object + "var x:=new T(5);", Output: "final\ndrop5\n"},
		{Name: "scope order", Units: map[string]string{
			"Base.pas": base + "initialization var c:=new T(3); " + final,
			"Leaf.pas": "unit Leaf; interface uses Base; implementation " + strings.ReplaceAll(object, " T=", " Child=") +
				"var b:=new Child(2); initialization var d:=new Child(4); finalization PrintLn('leaf'); end.",
		}, Source: "uses Leaf; " + object + "var x:=new T(5); PrintLn(42);", Output: "42\nleaf\nfinal\ndrop5\ndrop4\ndrop2\ndrop3\ndrop1\n"},
		{Name: "class variable", Source: object + "type Holder=class class var x:T; end; Holder.x:=new T(8); PrintLn(42);", Output: "42\ndrop8\n"},
	})
}

func TestBytecodeUnitDiagnostics(t *testing.T) {
	const header = "unit U; interface implementation "
	checkBytecodeOperations(t, []equivalence.Case{
		{Name: "unit stack", Units: map[string]string{"U.pas": header + "initialization PrintLn(GetStackTrace()); finalization PrintLn(GetStackTrace()); end."},
			Source: "uses U; PrintLn(42);", Output: "\n42\n\n"},
		{Name: "caught in unit", Units: map[string]string{"U.pas": header + "initialization try PrintLn(1 div 0) except on e:Exception do PrintLn(e.Message) end; end."},
			Source: "uses U; PrintLn(42);", Output: "Division by zero [line: 1, column: 63]\n42\n"},
	})
	// The CLI adds context to initialization errors. The embedding API
	// has a separate diagnostic contract in TestEngine_UnitErrorMessage.
	cli := testCLI(t)
	for _, tc := range []struct {
		name, body, output, message string
		column                      int
	}{
		{"declaration", "var bad:=1 div 0;", "", "error importing symbols from unit 'U': Division by zero", 45},
		{"init", "initialization PrintLn(1 div 0);", "", "failed to initialize units: error in initialization of unit 'U': Division by zero", 59},
		{"final", "finalization PrintLn(1 div 0);", "42\n", "error in finalization of unit 'U': Division by zero", 57},
		{"raise", "initialization raise Exception.Create('oops');", "", "failed to initialize units: exception in initialization of unit 'U': User defined exception: oops", 79},
		{"raise final", "finalization raise Exception.Create('oops');", "42\n", "exception in finalization of unit 'U': User defined exception: oops", 77},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := equivalence.Case{Source: "uses U; PrintLn(42);", Units: map[string]string{"U.pas": header + tc.body + " end."}, Output: tc.output,
				Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: tc.message, Line: 1, Column: tc.column}}
			prepareOperation(t, c)
			writeOperationFile(t, "main.dws", c.Source)
			checkOperationCLI(t, cli, c)
			checkVMOperation(t, c, false)
			checkVMOperation(t, c, true)
		})
	}
}

func checkBytecodeOperations(t *testing.T, cases []equivalence.Case) {
	t.Helper()
	cli := testCLI(t)
	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			for _, route := range []string{"evaluator", "API", "bytecode", "dwc"} {
				t.Run(route, func(t *testing.T) {
					prepareOperation(t, tc)
					writeOperationFile(t, "main.dws", tc.Source)
					switch route {
					case "evaluator":
						checkOperationCLI(t, cli, tc)
					case "API":
						checkOperationAPI(t, tc, dwscript.CompileModeBytecode)
					default:
						checkVMOperation(t, tc, route == "dwc")
					}
				})
			}
		})
	}
}

func checkVMOperation(t *testing.T, tc equivalence.Case, artifact bool) {
	t.Helper()
	rejected := tc.Failure != nil && tc.Failure.Phase != equivalence.Runtime
	args := []string{"run", "--diagnostics=plain", "--hints=off", "-I", "units", "--bytecode", "main.dws"}
	if artifact {
		checkFile := seedOperation(t, tc, "compile", false)
		if rejected {
			stderr := checkCompileCLI(t, 1, "", "compile", "-I", "units", "main.dws")
			want := tc.Failure
			if !strings.Contains(stderr, fmt.Sprintf("main.dws:%d:%d", want.Line, want.Column)) || !strings.Contains(stderr, want.Message) {
				t.Errorf("compile stderr = %q", stderr)
			}
			if _, err := os.Stat("main.dwc"); !os.IsNotExist(err) {
				t.Errorf("unexpected artifact: %v", err)
			}
			checkFile()
			return
		}
		if stderr := checkCompileCLI(t, 0, "Compiled main.dws -> main.dwc\n", "compile", "-I", "units", "main.dws"); stderr != "" {
			t.Fatal(stderr)
		}
		checkFile()
		if err := os.Remove("main.dws"); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll("units"); err != nil {
			t.Fatal(err)
		}
		args = []string{"run", "--diagnostics=plain", "main.dwc"}
	}
	code := 0
	var want string
	if tc.Failure != nil {
		code = 1
		kind := "Runtime Error: "
		if rejected {
			kind = "Syntax Error: "
		}
		want = kind + operationMessage(*tc.Failure) + "\n"
	}
	for i := 1; i <= 2; i++ {
		checkFile := seedOperation(t, tc, fmt.Sprintf("run %d", i), !rejected)
		got := checkCompileCLI(t, code, tc.Output, args...)
		checkFile()
		if got != want {
			t.Errorf("run %d stderr = %q, want %q", i, got, want)
		}
	}
}

func TestBytecodeUnicodeFields(t *testing.T) {
	checkBytecodeOperations(t, []equivalence.Case{
		{Name: "variant slice", Source: `var v:Variant:='A😌B'; PrintLn(LeftStr(v,2)); PrintLn(LeftStr(v,-1)); PrintLn(LeftStr(v,9));`, Output: "A😌\n\nA😌B\n"},
		{Name: "field widths", Source: `PrintLn(Format('%.1s', ['😀a'])); PrintLn(Format('|%4.2s|%-3s|',['A😌b', '😀']));`, Output: "😀\n|  A😌|😀  |\n"},
		{Name: "variant precision", Source: `var v:Variant:='A😌B'; PrintLn(Format('|%3.2s|',[v]));`, Output: "| A😌|\n"},
	})
}

func TestBytecodeStringWritePositions(t *testing.T) {
	checkBytecodeOperations(t, []equivalence.Case{
		{Name: "empty", Source: `var s:='abc'; var t:=''; s[2]  := t; PrintLn(s);`,
			Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "cannot assign empty string to string index", Line: 1, Column: 32}},
		{Name: "bounds before empty", Source: `var s:='abc'; var t:=''; s[4]  := t; PrintLn(s);`,
			Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Upper bound exceeded! Index 4", Line: 1, Column: 27}},
		{Name: "once", Source: `var s:='abc'; function Index:Integer; begin Print('i'); Result:=2 end; function Value:String; begin Print('v'); Result:='😌' end; s[Index()]:=Value(); PrintLn(s);`, Output: "via😌c\n"},
	})
}

func TestBytecodeGlobalArguments(t *testing.T) {
	checkBytecodeOperations(t, []equivalence.Case{
		{Name: "scalar results", Source: `var v:Variant:=1;
WriteGlobalVar('name',v+1); PrintLn(ReadGlobalVar('name')); PrintLn(VarType(ReadGlobalVar('name')));
WriteGlobalVar('name',v+0.5); PrintLn(ReadGlobalVar('name')); PrintLn(VarType(ReadGlobalVar('name')));
WriteGlobalVar('name',v=1); PrintLn(ReadGlobalVar('name')); PrintLn(VarType(ReadGlobalVar('name')));`,
			Output: "2\n20\n1.5\n5\nTrue\n11\n"},
		{Name: "nil and empty", Source: `var v:Variant;
WriteGlobalVar('n',v); PrintLn(VarIsEmpty(ReadGlobalVar('n')));
v:=nil; WriteGlobalVar('n',v); PrintLn(VarIsNull(ReadGlobalVar('n')));
WriteGlobalVar('n', Unassigned); PrintLn(VarIsEmpty(ReadGlobalVar('n')));`, Output: "True\nTrue\nTrue\n"},
		{Name: "compare exchange", Source: `PrintLn(VarIsEmpty(CompareExchangeGlobalVar('name',42,Unassigned)));
PrintLn(ReadGlobalVar('name')); var v:Variant:=1;
PrintLn(CompareExchangeGlobalVar('name',v+1,v+41)); PrintLn(ReadGlobalVar('name'));`, Output: "True\n42\n42\n2\n"},
		{Name: "JSON", Source: `var j:=JSON.Parse('{"b":true,"a":"😌&","n":null,"f":123,"c":[1,false]}');
WriteGlobalVar('x',j); PrintLn(ReadGlobalVar('x'));
WriteGlobalVar('x',j.b); PrintLn(ReadGlobalVar('x'));
WriteGlobalVar('x',j.a); PrintLn(ReadGlobalVar('x'));
WriteGlobalVar('x',j.n); PrintLn(ReadGlobalVar('x'));
WriteGlobalVar('x',j.f); PrintLn(ReadGlobalVar('x')); PrintLn(VarType(ReadGlobalVar('x')));`,
			Output: `{"a":"😌\u0026","b":true,"c":[1,false],"f":123,"n":null}` + "\ntrue\n😌&\nnull\n123\n256\n"},
		{Name: "object rejected", Source: `type T=class end; var o:=new T; var v:Variant:=o; WriteGlobalVar('n', v);`,
			Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Cannot store global of type TClassSymbol", Line: 1, Column: 51}},
	})
}

func TestBytecodeDestroyedReceiver(t *testing.T) {
	destroyed := func(column int) *equivalence.Diagnostic {
		return &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Object already destroyed", Line: 1, Column: column}
	}
	checkBytecodeOperations(t, []equivalence.Case{
		{Name: "direct", Source: `type C=class procedure P; begin PrintLn('side effect') end; end; var obj:=new C; obj.Free; obj.P();`, Failure: destroyed(96)},
		{Name: "alias", Source: `type C=class procedure P; begin PrintLn('side effect') end; end; var obj:=new C; var other:=obj; obj.Free; other.P();`, Failure: destroyed(114)},
		{Name: "nil", Source: `type C=class procedure P; begin PrintLn('side effect') end; end; var obj:C; obj.P();`, Output: "side effect\n"},
		{Name: "implicit", Source: `type C=class procedure P; begin PrintLn('side effect') end; end; var obj:=new C; obj.Free; obj.P;`, Failure: destroyed(96)},
		{Name: "arg", Source: `type C=class procedure P(x:Integer); begin PrintLn(x) end; end; var obj:=new C; function F:Integer; begin PrintLn('arg'); Result:=7 end; obj.Free; obj.P(F());`, Output: "arg\n", Failure: destroyed(152)},
		{Name: "virtual", Source: `type C=class procedure P; virtual; begin PrintLn('bad') end; end; var obj:=new C; obj.Free; obj.P();`, Failure: destroyed(97)},
		{Name: "prop", Source: `type C=class function Get:Integer; begin PrintLn('bad'); Result:=1 end; property X:Integer read Get; end; var obj:=new C; obj.Free; PrintLn(obj.X);`, Failure: destroyed(145)},
		{Name: "inherited", Source: `type Base=class destructor Destroy; override; begin PrintLn('base') end; end; type C=class(Base) destructor Destroy; override; begin PrintLn('derived'); inherited Destroy; end; end; var obj:=new C; obj.Free;`, Output: "derived\nbase\n"},
		{Name: "regular", Source: `type C=class end; procedure Pass(obj:C); begin PrintLn('passed') end; var obj:=new C; obj.Free; Pass(obj);`, Output: "passed\n"},
		{Name: "nil property", Source: `type C=class function Get:Integer; begin PrintLn('body'); Result:=1 end; property X:Integer read Get; end; var obj:C; PrintLn(obj.X);`,
			Failure: &equivalence.Diagnostic{Phase: equivalence.Runtime, Message: "Object not instantiated", Line: 1, Column: 131}},
		{Name: "indexed getter", Source: `type C=class function Get(i:Integer):Integer; begin Result:=i end; property X[i:Integer]:Integer read Get; end; var obj:C; PrintLn(obj.X[1]); obj:=new C; obj.Free; PrintLn(obj.X[2]);`, Output: "1\n2\n"},
		{Name: "setter", Source: `type C=class procedure Set(i:Integer); begin PrintLn(i) end; property X:Integer write Set; end; var obj:=new C; obj.Free; obj.X:=1;`, Output: "1\n"},
		{Name: "caught", Source: `type C=class procedure P; begin PrintLn('BAD') end; end; var obj:=new C; obj.Free; try obj.P() except PrintLn('caught') end; PrintLn(3);`, Output: "caught\n3\n"},
	})
}
