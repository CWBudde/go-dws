package dwscript

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngine_UnitUnwind(t *testing.T) {
	dir := t.TempDir()
	for name, src := range map[string]string{
		"UExit": "unit UExit; interface uses ULife; implementation initialization PrintLn('ready'); Exit; PrintLn('never'); finalization PrintLn('exit'); Exit; PrintLn('never'); end.",
		"ULoad": `unit ULoad; interface implementation
 type TBox = class destructor Destroy;override;begin PrintLn('drop') end;end;
 var x:=new TBox; var z:=0; var bad:=1 div z;
 initialization PrintLn('never');
 end.`,
		"ULife": `unit ULife; interface
     procedure Fail;
     implementation
     type TBox=class(IInterface)
       destructor Destroy;override;begin PrintLn('drop') end;
     end;
     var x:IInterface;
     procedure Fail;
     begin var a:IInterface; a:=new TBox; x:=a; raise Exception.Create('failure') end;
     finalization PrintLn('finalizing'); PrintLn(Assigned(x));
     end.`,
		"ULast": `unit ULast; interface uses ULife;
     implementation
     type EBox=class(Exception)
       constructor Create;begin Message:='primary' end;
       destructor Destroy;override;begin PrintLn('release'); raise Exception.Create('secondary') end;
     end;
     finalization PrintLn('last'); raise EBox.Create;
     end.`,
		"UInit": `unit UInit;interface uses ULife;
     implementation
     type EBox=class(Exception)
       constructor Create;begin Message:='primary' end;
       destructor Destroy;override;begin PrintLn('release') end;
     end;
     procedure P;begin var problem:=EBox.Create;raise problem end;
     initialization PrintLn('init'); P;
     finalization PrintLn('never');
     end.`,
		"UPublic": `unit UPublic;interface
     var shared:IInterface;
     implementation
     finalization PrintLn(Assigned(shared));
     end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, want, problem string }{
		{"import", "uses ULoad; PrintLn('never');", "drop\n", "zero"},
		{"unit exit", "uses UExit; PrintLn('main'); PrintLn('again');", "ready\nmain\nagain\nexit\nfinalizing\nFalse\n", ""},
		{"initialization", "uses UInit; PrintLn('never');", "init\nfinalizing\nFalse\nrelease\n", "primary"},
		{"finalization", "uses ULast; PrintLn('main');", "main\nlast\nrelease\nfinalizing\nFalse\n", "primary"},
		{"private alias", "uses ULife; try Fail except PrintLn('caught') end;", "caught\nfinalizing\nTrue\ndrop\n", ""},
		{"public alias", "uses UPublic;" + interfaceFixture + "try var x:=Make; shared:=x; raise Exception.Create('failure') except PrintLn('caught') end;", "caught\nTrue\ndrop\n", ""},
	} {
		for _, checked := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/checked=%t", tc.name, checked), func(t *testing.T) {
				engine, err := New(WithUnitSearchPaths(dir), WithTypeCheck(checked), WithOutput(nil))
				if err != nil {
					t.Fatal(err)
				}
				program, err := engine.Compile(tc.source)
				if err != nil {
					t.Fatal(err)
				}
				for run := 1; run <= 2; run++ {
					result, err := engine.Run(program)
					if (err == nil) != (tc.problem == "") || err != nil && !strings.Contains(err.Error(), tc.problem) {
						t.Fatalf("run %d error %v, want %q (output %+v)", run, err, tc.problem, result)
					}
					if result == nil || result.Output != tc.want {
						t.Fatalf("run %d got %+v, want %q", run, result, tc.want)
					}
				}
			})
		}
	}
}

// Runtime errors report their message once, without the ErrorValue prefix.
func TestEngine_UnitErrorMessage(t *testing.T) {
	dir := t.TempDir()
	const failure = "var z:=0; PrintLn(1 div z);"
	for name, src := range map[string]string{
		"UImport": "unit UImport; interface implementation var z:=0; var bad:=1 div z; end.",
		"UInit":   "unit UInit; interface implementation initialization " + failure + " end.",
		"UFinal":  "unit UFinal; interface implementation finalization " + failure + " end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for unit, want := range map[string]string{
		"UImport": "error importing symbols from unit 'UImport': Division by zero",
		"UInit":   "error in initialization of unit 'UInit': Division by zero",
		"UFinal":  "error in finalization of unit 'UFinal': Division by zero",
	} {
		for _, mode := range []CompileMode{CompileModeAST, CompileModeBytecode} {
			t.Run(unit+"/"+mode.String(), func(t *testing.T) {
				engine, err := New(WithUnitSearchPaths(dir), WithOutput(nil), WithCompileMode(mode))
				if err != nil {
					t.Fatal(err)
				}
				_, err = engine.Eval("uses " + unit + "; PrintLn('main');")
				var fault *RuntimeError
				if !errors.As(err, &fault) || !strings.HasPrefix(fault.Message, want+" [line: 1, column: ") {
					t.Fatalf("got %v, want %q and its location", err, want)
				}
			})
		}
	}
}
