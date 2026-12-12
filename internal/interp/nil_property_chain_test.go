package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestNilPropertyChain(t *testing.T) {
	t.Run("constant branches", func(t *testing.T) {
		path := filepath.Join(fixturesRoot, "SimpleScripts", "ifthenelse_optimize2.pas")
		if result, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); result != testResultPassed {
			t.Fatal(detail)
		}
	})
	const decl = `
type TNode = class
   function Get(k: Integer): TNode;
   begin PrintLn(Self = nil); PrintLn(k); Result := nil; end;
   property Items[k: Integer]: TNode read Get; default;
   procedure Put(v: Integer);
   begin PrintLn(Self = nil); PrintLn(v); end;
   property Value: Integer write Put;
end;
function Mark(i: Integer): Integer;
begin PrintLn(i); Result := i + 1; end;
var obj: TNode;
`
	t.Run("indexed getter", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, decl+`PrintLn(obj.Items[Mark(1)] = nil);`), "1\nTrue\n2\nTrue\n")
	})
	t.Run("scalar setter", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, decl+`obj.Value := Mark(3);`), "3\nTrue\n4\n")
	})
	for _, target := range []string{"obj.Items", "obj"} {
		t.Run(target, func(t *testing.T) {
			assertOutput(t, runQuickwinScript(t, decl+target+`[Mark(1)].Value := Mark(3);`), "1\nTrue\n2\n3\nTrue\n4\n")
		})
	}
	t.Run("field access fails inside nonvirtual body", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TNode = class
 N: Integer;
 function Get(i: Integer): TNode;
 begin PrintLn(i); PrintLn(N); Result := nil; end;
 procedure Put(v: Integer);
 begin PrintLn(v); N := v; end;
 property Items[i: Integer]: TNode read Get;
 property Value: Integer write Put;
end;
function Next: Integer;
begin PrintLn('unexpected'); Result := 2; end;
var obj: TNode;
try obj.Items[7].Value := Next(); except on E: Exception do PrintLn(Pos('Object not instantiated', E.Message)); end;
try obj.Value := 9; except on E: Exception do PrintLn(Pos('Object not instantiated', E.Message)); end;
`), "7\n1\n9\n1\n")
	})
	t.Run("virtual accessors still require an instance", func(t *testing.T) {
		assertOutput(t, runQuickwinScript(t, `
type TNode = class
 function Get(i: Integer): Integer; virtual;
 begin PrintLn('unexpected'); Result := i; end;
 procedure Put(v: Integer); virtual;
 begin PrintLn('unexpected'); end;
 property Items[i: Integer]: Integer read Get;
 property Value: Integer write Put;
end;
var obj: TNode;
try PrintLn(obj.Items[1]); except on E: Exception do PrintLn(Pos('Object not instantiated', E.Message)); end;
try obj.Value := 1; except on E: Exception do PrintLn(Pos('Object not instantiated', E.Message)); end;
`), "1\n1\n")
	})
}
