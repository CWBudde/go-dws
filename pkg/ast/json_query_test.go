package ast_test

import (
	"slices"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestJSONQueryWalk(t *testing.T) {
	const expr = "from rows where K > 0 group by K order by Rank desc, K select ID, K into @save"
	for _, enabled := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithJSONQueries(enabled))
		if err != nil {
			t.Fatal(err)
		}
		src := "var q := " + expr + ";"
		if !enabled {
			src = "var q:=from(rows);"
		}
		prog, err := e.Parse(src)
		if err != nil {
			t.Fatal(err)
		}
		var visited []string
		ast.Inspect(prog.Statements[0].(*ast.VarDeclStatement).Value, func(n ast.Node) bool {
			switch node := n.(type) {
			case *ast.JSONQueryExpression:
				if node.String() != "from rows where (K > 0) group by K order by Rank desc, K select ID, K into @save" {
					t.Errorf("query: %s", node)
				}
				visited = append(visited, "query")
			case *ast.JSONOrderNode:
				visited = append(visited, node.String())
				return false // pruning a key must leave the following siblings visible
			case *ast.Identifier:
				visited = append(visited, node.Value)
			}
			return true
		})
		want := []string{"from", "rows"}
		if enabled {
			want = []string{"query", "rows", "K", "K", "Rank desc", "K", "ID", "K", "save"}
		}
		if !slices.Equal(visited, want) {
			t.Errorf("queries=%t: got %q, want %q", enabled, visited, want)
		}
	}
}
