package semantic

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/types"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
	"github.com/cwbudde/go-dws/pkg/token"
)

func analyzeStorageProgram(t *testing.T, name, source string) (*ast.Program, *ast.SemanticInfo, error) {
	t.Helper()
	unit := parseImplicitUnitTest(t, "unit "+name+`;
interface
var Value := 20;
const Limit = 42;
type TTable = array [0..1] of Integer;
const Table: TTable = [1, 2];
type TFlag = (flOne, flTwo);
type TFlags = set of TFlag;
const Flags: TFlags = [flOne];
function ReadValue: Integer;
implementation
var Hidden := 5;
function ReadValue: Integer; begin Result := Value; end;
end.`)
	dependency := NewAnalyzer()
	if err := dependency.AnalyzeUnit(unit); err != nil {
		t.Fatal(err)
	}
	a := NewAnalyzer()
	if err := a.ProvideUnitSymbols(name, dependency.GetUnitSymbols(name)); err != nil {
		t.Fatal(err)
	}
	program := parseProgram(t, "uses "+name+";\n"+source)
	err := a.Analyze(program)
	return program, a.GetSemanticInfo(), err
}

func TestQualifiedUnitStorage(t *testing.T) {
	for _, unit := range []string{"Counter", "App.Counter"} {
		t.Run(unit, func(t *testing.T) {
			spelling := ident.Normalize(unit)
			source := strings.ReplaceAll(`
procedure Bump(var x: Integer); begin Inc(x); end;
var Value := 'local';
var n: Integer;
n := U.Value;
U.vALuE := n;
U.Value += U.Limit;
Inc(U.Value);
Bump(U.Value);`, "U.", spelling+".")
			program, info, err := analyzeStorageProgram(t, unit, source)
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			ast.Inspect(program, func(node ast.Node) bool {
				m, ok := node.(*ast.MemberAccessExpression)
				if !ok {
					return true
				}
				count++
				if receiver, owner := info.UnitReceiver(m.Object), info.UnitStorage(m.Member); receiver != spelling || owner != unit {
					t.Errorf("%s: receiver %q, storage %q, want %q and %q", m, receiver, owner, spelling, unit)
				}
				return false // A dotted receiver is part of the unit name.
			})
			if count != 6 {
				t.Fatalf("checked %d unit members, want 6", count)
			}
		})
	}
}

func TestQualifiedUnitStorage_Diagnostics(t *testing.T) {
	const readOnly = "Cannot assign a value to the left-side argument"
	for _, tc := range []struct{ name, source, want string }{
		{"constant", "Counter.Limit := 7;", readOnly},
		{"compound constant", "Counter.Limit += 1;", readOnly},
		{"routine", "Counter.ReadValue := 1;", readOnly},
		{"constant element", "Counter.Table[0] := 7;", readOnly},
		{"compound constant element", "Counter.Table[0] += 7;", readOnly},
		{"constant set", "Include(Counter.Flags, flTwo);", "Variable expected"},
		{"constant set method", "Counter.Flags.Include(flTwo);", "Variable expected"},
		{"constant Swap", "var n: Integer; Swap(n, Counter.Limit);", "Variable expected"},
		{"private", "Counter.Hidden := 5;", `Unknown name "Counter.Hidden"`},
		{"shadowed RHS", "var Value := 'local'; Counter.Value := Value;", "Incompatible types"},
		{"type mismatch", "Counter.Value := 'oops';", "Incompatible types"},
		{"operator mismatch", "Counter.Value += 'oops';", "Incompatible operands"},
		{"constant Inc", "Inc(Counter.Limit);", "cannot be passed as Var-parameter"},
		{"var widening", "procedure P(var v: Float); begin end; P(Counter.Value);", "cannot be passed as Var-parameter"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := analyzeStorageProgram(t, "Counter", tc.source)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestQualifiedUnitStorage_LexicalReceiver(t *testing.T) {
	for _, kind := range []string{"record", "class"} {
		t.Run(kind, func(t *testing.T) {
			program, info, err := analyzeStorageProgram(t, "Counter", "type TBox = "+kind+` Value: String; end;
procedure P(Counter: TBox);
begin
  Counter.Value := 'abc';
  Counter.Value += 'def';
  PrintLn(Counter.Value);
end;`)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(program, func(node ast.Node) bool {
				if m, ok := node.(*ast.MemberAccessExpression); ok && (info.UnitReceiver(m.Object) != "" || info.UnitStorage(m.Member) != "") {
					t.Errorf("%s incorrectly bound to unit storage", m)
				}
				return true
			})
		})
	}
}

func TestQualifiedUnitStorage_ProvidedSymbols(t *testing.T) {
	// A caller-provided interface can lack the AST that publishes storageUnit.
	symbols := NewSymbolTable()
	symbols.Define("Value", types.INTEGER, token.Position{})
	a := NewAnalyzer()
	if err := a.ImportUnitSymbols("Counter", symbols); err != nil {
		t.Fatal(err)
	}
	if err := a.Analyze(parseProgram(t, "Inc(Counter.Value); Counter.Value := 1;")); err != nil {
		t.Fatal(err)
	}
}
