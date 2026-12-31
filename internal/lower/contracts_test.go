package lower_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lower"
)

func TestLower_ClassInvariantExtension(t *testing.T) {
	const src = "type T = class\n  invariants False;\nend;\nvar o := T.Create; Print(Assigned(o));"
	m, err := lower.Lower(checked(t, src))
	var unsupported *lower.UnsupportedError
	if m != nil || !errors.As(err, &unsupported) || unsupported.Construct != "class declaration" ||
		unsupported.Pos.Line != 1 || unsupported.Pos.Column != 10 {
		t.Fatalf("want a class error at 1:10 without a module, got %v, %v", m, err)
	}
	verified(t, checked(t, strings.Replace(src, "invariants False;", "Invariants: Boolean;", 1)))
}

func TestLower_Contracts(t *testing.T) {
	for _, tc := range []struct{ name, src, want string }{
		{"require", `procedure Check(x:Integer);
require x > 0;
begin PrintLn(x) end;
try Check(-1) except on e: Exception do PrintLn(e.Message) end;`,
			"Pre-condition failed in Check [line: 2, column: 9], x > 0\n"},
		{"old", `procedure Advance(var n:Integer);
begin n+=2;
ensure n = old n + 1;
end;
var x:=3;
try Advance(x) except on e: Exception do PrintLn(e.Message) end;
PrintLn(x);`, "Post-condition failed in Advance [line: 3, column: 8], n = old n + 1\n5\n"},
		{"early exit", `function F(x:Integer):Integer;
begin if x>0 then Exit(x); Result:=0
ensure Result = 0 : 'was '+IntToStr(Result);
end;
try PrintLn(F(2)) except on e: Exception do PrintLn(e.Message) end;
PrintLn(F(0));`, "Post-condition failed in F [line: 3, column: 8], was 2\n0\n"},
		{"finally and except", `function F:Integer;
begin
 try Exit(2) except PrintLn('caught') end
ensure Result=0 : 'invalid';
end;
function G:Integer;
begin
 try Exit(1) finally Inc(Result) end
ensure Result=2;
end;
try PrintLn(F) except on e:Exception do PrintLn(e.Message) end;
PrintLn(G);`,
			"Post-condition failed in F [line: 4, column: 8], invalid\n2\n"},
		{"lazy message", `function Explain:String; begin PrintLn('message'); Result:='failed' end;
procedure Check(x:Integer);
require x>0 : Explain();
begin PrintLn(x) end;
Check(1);
try Check(0) except on e:Exception do PrintLn(e.Message) end;`,
			"1\nmessage\nPre-condition failed in Check [line: 3, column: 9], failed\n"},
		{"reference snapshot", `type Obj=class
 n:Integer;
 destructor Destroy; override; begin PrintLn('drop') end;
end;
procedure Clear(var o:Obj);
begin o:=nil; PrintLn('cleared')
ensure (old o).n=4;
end;
var x:=new Obj; x.n:=4; Clear(x); PrintLn('done');`,
			"cleared\ndrop\ndone\n"},
		{"computed message", `procedure Check(x:Integer);
require x>0 : (if x=0 then 'zero' else 'negative');
begin PrintLn(x) end;
try Check(0) except on e:Exception do PrintLn(e.Message) end;`,
			"Pre-condition failed in Check [line: 2, column: 9], zero\n"},
		{"inherited with omitted parameters", `type Base=class procedure Check(n:Integer); virtual; end;
type Child=class(Base) procedure Check(k:Integer); override; end;
procedure Base.Check(n:Integer);
require n>=0 : 'positive';
begin PrintLn('base') end;
procedure Child.Check;
begin PrintLn(k) end;
var b:Base:=Child.Create;
try b.Check(-1) except on e:Exception do PrintLn(e.Message) end;
b.Check(7);`, "Pre-condition failed in Base.Check [line: 4, column: 9], positive\n7\n"},
		{"inherited", `type Base=class procedure Check(n:Integer); virtual; end;
type Child=class(Base) procedure Check(k:Integer); override; end;
procedure Base.Check(n:Integer);
require n>=0 : 'positive';
begin PrintLn('base')
ensure n<5 : 'smaller';
end;
procedure Child.Check(k:Integer);
begin PrintLn(k)
ensure k<>6 : 'six';
end;
var b:Base:=Child.Create;
try b.Check(-1) except on e:Exception do PrintLn(e.Message) end;
try b.Check(6) except on e:Exception do PrintLn(e.Message) end;
try b.Check(5) except on e:Exception do PrintLn(e.Message) end;`,
			"Pre-condition failed in Base.Check [line: 4, column: 9], positive\n6\nPost-condition failed in Child.Check [line: 10, column: 8], six\n5\nPost-condition failed in Base.Check [line: 6, column: 8], smaller\n"},
	} {
		t.Run(tc.name, func(t *testing.T) { runUnitJS(t, checked(t, tc.src), tc.want, "") })
	}
}

func TestLower_ContractsFixtures(t *testing.T) {
	for _, name := range []string{"method_contracts", "method_condition", "contracts_code", "contracts_old", "procedure_contracts"} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join("..", "..", "testdata", "fixtures", "SimpleScripts", name)
			src, err := os.ReadFile(file + ".pas")
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(file + ".txt")
			if err != nil {
				t.Fatal(err)
			}
			expected := strings.TrimRight(strings.ReplaceAll(string(want), "\r\n", "\n"), "\n") + "\n"
			runUnitJS(t, checked(t, string(src)), expected, "")
		})
	}
}
