package parser

import (
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestParseAttributeOwners(t *testing.T) {
	const source = `type [Tags.Mark] T = class
 published
   [Column(1)][Audit] X, Y: Integer;
   [Value] property Item: Integer read X;
 public
   [Init] constructor Create;
   [Done] destructor Destroy;
   [Action] procedure Run;
   [Shared] class var Total: Integer;
   [Global] class property Count: Integer read Total;
   [Reset] class procedure Clear; static;
   Plain: String;
end;`
	p := New(lexer.New(source))
	program := p.ParseProgram()
	checkParserErrors(t, p)
	c := program.Statements[0].(*ast.ClassDecl)
	if len(c.Fields) != 4 || len(c.Properties) != 2 || len(c.Methods) != 4 {
		t.Fatalf("got %d fields, %d properties, %d methods", len(c.Fields), len(c.Properties), len(c.Methods))
	}
	if !c.Methods[0].IsConstructor || !c.Methods[1].IsDestructor || !c.Methods[3].IsClassMethod {
		t.Fatal("member kind lost")
	}
	if len(c.VisibilitySections) != 2 || c.VisibilitySections[0].Specifier != "published" || c.VisibilitySections[1].Pos.Offset != strings.Index(source, "public\n") {
		t.Fatalf("sections: %+v", c.VisibilitySections)
	}
	checkAttributeNames(t, c.Name, "Tags.Mark")
	checkAttributeNames(t, c.Fields[0].Name, "Column", "Audit")
	checkAttributeNames(t, c.Fields[1].Name, "Column", "Audit")
	checkAttributeNames(t, c.Fields[2].Name, "Shared")
	checkAttributeNames(t, c.Fields[3].Name)
	checkAttributeNames(t, c.Properties[0].Name, "Value")
	checkAttributeNames(t, c.Properties[1].Name, "Global")
	for i, name := range []string{"Init", "Done", "Action", "Reset"} {
		checkAttributeNames(t, c.Methods[i].Name, name)
	}
}

func checkAttributeNames(t *testing.T, name *ast.Identifier, want ...string) {
	t.Helper()
	var got []string
	for _, attr := range name.Attributes {
		expr, ok := attr.(*ast.NewExpression)
		if !ok || expr.Token.Type != lexer.LBRACK {
			t.Fatalf("%s attribute: %#v", name, attr)
		}
		got = append(got, expr.ClassName.Value)
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s attributes %v, want %v", name, got, want)
	}
}

func TestParseAttributeBoundaries(t *testing.T) {
	for _, tail := range []string{"published", "N = 1;", "class const N = 1;"} {
		const prefix = "type T=class "
		p := New(lexer.New(prefix + "[A][B] " + tail + " Next: Integer; end;"))
		program := p.ParseProgram()
		if len(p.Errors()) != 2 {
			t.Fatalf("%s errors: %v", tail, p.Errors())
		}
		for i, err := range p.Errors() {
			if err.Message != "Dangling attribute declaration" || err.Pos.Offset != len(prefix)+3*i {
				t.Errorf("%s diagnostic %d: %v", tail, i, err)
			}
		}
		checkAttributeNames(t, program.Statements[0].(*ast.ClassDecl).Fields[0].Name)
	}
	for _, src := range []string{"type [] T=class end;", "type T=class [Tag Field:Integer; end;", "type [Mark(1) T=class end;"} {
		p := New(lexer.New(src))
		p.ParseProgram()
		if len(p.Errors()) != 1 || !p.Errors()[0].Stop {
			t.Errorf("%s: %v", src, p.Errors())
		}
	}
}
