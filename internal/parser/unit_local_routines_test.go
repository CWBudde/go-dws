package parser

import (
	"os"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestParse_UnitImplementationLocalFunction(t *testing.T) {
	source, err := os.ReadFile("../../testdata/fixtures/BuildScripts/subproc.pas")
	if err != nil {
		t.Fatal(err)
	}
	p := New(lexer.New(string(source)))
	program := p.ParseProgram()
	checkParserErrors(t, p)
	unit := program.Statements[0].(*ast.UnitDeclaration)
	if len(unit.ImplementationSection.Statements) != 1 {
		t.Fatalf("expected one implementation, got %v", unit.ImplementationSection)
	}
	outer := unit.ImplementationSection.Statements[0].(*ast.FunctionDecl)
	if outer.Body == nil || len(outer.Body.Statements) != 2 {
		t.Fatalf("expected local function followed by an assignment, got %v", outer.Body)
	}
	inner, ok := outer.Body.Statements[0].(*ast.FunctionDecl)
	if !ok || inner.Name.Value != "HelloName" || inner.Body == nil || len(inner.Body.Statements) != 1 {
		t.Fatalf("local function: %+v", inner)
	}
}

func TestParse_UnitImplementationLocalRoutineOrder(t *testing.T) {
	p := New(lexer.New(`unit U; interface procedure P; procedure Q;
 implementation
 procedure P;
 const C=1;
 procedure Local;
 function Next: Integer; begin Result:=C; end;
 begin PrintLn(Next); end;
 var V:Integer;
 begin Local; end;
 procedure Q; begin end;
 end.`))
	program := p.ParseProgram()
	checkParserErrors(t, p)
	unit := program.Statements[0].(*ast.UnitDeclaration)
	for _, section := range []*ast.BlockStatement{unit.InterfaceSection, unit.ImplementationSection} {
		if len(section.Statements) != 2 {
			t.Fatalf("expected P and Q, got %v", section)
		}
	}
	outer := unit.ImplementationSection.Statements[0].(*ast.FunctionDecl)
	if outer.Body == nil || len(outer.Body.Statements) != 4 {
		t.Fatalf("local declarations and body: %v", outer.Body)
	}
	local := outer.Body.Statements[1].(*ast.FunctionDecl)
	if local.Name.Value != "Local" || local.Body == nil || len(local.Body.Statements) != 2 {
		t.Fatalf("local procedure: %+v", local)
	}
	if next := local.Body.Statements[0].(*ast.FunctionDecl); next.Name.Value != "Next" {
		t.Fatalf("local function: %+v", next)
	}
}

func TestParse_LocalRoutineBeginStops(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		line         int
	}{
		{"standalone", "procedure P;\nprocedure Q; begin end; begin end;", 2},
		{"implicit unit", "unit U; procedure P;\nprocedure Q; begin end; begin end; end.", 2},
		{"nested missing begin", "unit U; implementation procedure P;\nprocedure Q;\nend.", 3},
		{"outer missing begin", "unit U; implementation procedure P;\nprocedure Q; begin end;\nend.", 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := New(lexer.New(tc.source))
			p.ParseProgram()
			errs := p.Errors()
			if len(errs) != 1 || !errs[0].Stop || errs[0].Message != "BEGIN expected" || errs[0].Pos.Line != tc.line {
				t.Fatalf("expected BEGIN stop at line %d, got %v", tc.line, errs)
			}
		})
	}
}
