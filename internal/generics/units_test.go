package generics

import (
	"errors"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestMonomorphize_UnitBudget(t *testing.T) {
	const source = `unit Boxes; interface type TBox<T> = class end;
implementation var b: TBox<Integer>; end.`
	for _, arg := range []string{"Integer", "String"} {
		unit := parseProgram(t, source).Statements[0].(*ast.UnitDeclaration)
		main := parseProgram(t, "uses Boxes, Boxes;\nvar x: TBox<"+arg+">;")
		err := monomorphizeWithLimits(main, specializationLimits{depth: 1, count: 1, nameBytes: 100}, unit)
		if arg == "Integer" {
			if err != nil {
				t.Fatal(err)
			}
			continue
		}
		var limit *LimitError
		if !errors.As(err, &limit) || limit.Unit != nil || limit.Message != "Generic specialization count exceeds 1" || limit.Pos.Line != 2 || limit.Pos.Column != 8 {
			t.Fatalf("want shared budget error in program, got %v", err)
		}
	}
}

func TestMonomorphize_UnitLifecycle(t *testing.T) {
	prog := parseProgram(t, `unit Life; interface
type TBox<T> = record V: T; end;
implementation
type TOuter<T> = record Box: TBox<T>; end;
initialization var x: TOuter<Integer>;
finalization var y: TOuter<Integer>;
end.`)
	monomorphize(t, prog)
	u := prog.Statements[0].(*ast.UnitDeclaration)
	for _, section := range []*ast.BlockStatement{u.InterfaceSection, u.ImplementationSection} {
		if len(section.Statements) != 1 || isTemplateDecl(section.Statements[0]) || declName(section.Statements[0]) == "" {
			t.Fatalf("expected one concrete type in %v", section)
		}
	}
	for _, block := range []*ast.BlockStatement{u.InitSection, u.FinalSection} {
		if len(block.Statements) != 1 || declName(block.Statements[0]) != "" {
			t.Fatalf("lifecycle contains generated type declaration: %v", block)
		}
	}
}
