package parser

import (
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/pkg/ast"
)

func TestJSONQueryVisitAndSpans(t *testing.T) {
	const expr = "FrOm dés\n where FoO > 1 group by Kind order by ID DESC, Name asc select ID, Name into @process"
	const src = "var x := " + expr + ";"
	if plain := New(lexer.New(src)); plain.ParseProgram() != nil && len(plain.Errors()) == 0 {
		t.Fatal("default parser accepted query")
	}
	p := NewParserBuilder(lexer.New(src)).WithJSONQueries(true).Build()
	prog := p.ParseProgram()
	checkParserErrors(t, p)
	if len(prog.Statements) != 1 {
		t.Fatalf("got %d statements, want 1", len(prog.Statements))
	}
	q := prog.Statements[0].(*ast.VarDeclStatement).Value
	if q.Pos().Column != 10 || q.End().Line != 2 || src[q.Pos().Offset:q.End().Offset] != expr {
		t.Fatalf("wrong query range %v..%v", q.Pos(), q.End())
	}
	var seen []string
	ast.Inspect(q, func(n ast.Node) bool {
		if id, ok := n.(*ast.Identifier); ok {
			if got := src[id.Pos().Offset:id.End().Offset]; got != id.Value {
				t.Errorf("%s spans %q", id.Value, got)
			}
			seen = append(seen, id.Value)
		}
		return true
	})
	want := []string{"dés", "FoO", "Kind", "ID", "Name", "ID", "Name", "process"}
	if !slices.Equal(seen, want) {
		t.Fatalf("visited %q, want %q", seen, want)
	}
}

func TestJSONQueryWordsRemainNames(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		const src = "var from:=1; var x:=from; from:=from+1; from(2);"
		p := NewParserBuilder(lexer.New(src)).WithJSONQueries(enabled).Build()
		prog := p.ParseProgram()
		checkParserErrors(t, p)
		count := 0
		ast.Inspect(prog, func(n ast.Node) bool {
			if id, ok := n.(*ast.Identifier); ok && id.Value == "from" {
				count++
			}
			return true
		})
		if count != 5 {
			t.Errorf("enabled=%t: found %d uses of from, want 5", enabled, count)
		}
	}
}

func TestJSONQueryClauseStops(t *testing.T) {
	for _, marked := range []string{
		"from |where ID > 1", "from |order by ID", "from |into @f",
		"from rows where|", "from rows where ID = |group by Kind",
		"from rows group |ID", "from rows group by |order by ID",
		"from rows order |ID", "from rows order by ID,|",
		"from rows select ID,|", "from rows into |f", "from rows order by A |where X > 0",
	} {
		before, after, _ := strings.Cut("var q := "+marked+";", "|")
		p := NewParserBuilder(lexer.New(before + after)).WithJSONQueries(true).Build()
		p.ParseProgram()
		if got := p.Errors(); len(got) != 1 || !got[0].Stop || got[0].Pos.Offset != len(before) {
			t.Errorf("%s: expected one stop at offset %d, got %v", marked, len(before), got)
		}
	}
}
