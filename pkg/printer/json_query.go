package printer

import (
	"cmp"

	"github.com/cwbudde/go-dws/pkg/ast"
)

// Preserve contextual keywords exactly, including their original case.
// The fallback spellings also let callers print synthesized query trees.
func (p *Printer) printJSONQuery(q *ast.JSONQueryExpression) {
	p.write(cmp.Or(q.Token.Literal, "from"))
	p.requiredSpace()
	p.printDWScript(q.Source)
	if q.Where != nil {
		p.write(" " + cmp.Or(q.WhereKeyword, "where") + " ")
		p.printDWScript(q.Where)
	}
	printQueryList(p, cmp.Or(q.GroupByKeyword, "group by"), q.GroupBy)
	printQueryList(p, cmp.Or(q.OrderByKeyword, "order by"), q.OrderBy)
	printQueryList(p, cmp.Or(q.SelectKeyword, "select"), q.Select)
	if q.Into != nil {
		p.write(" " + cmp.Or(q.IntoKeyword, "into") + " ")
		p.printDWScript(q.Into)
	}
}

func printQueryList[T ast.Node](p *Printer, keyword string, fields []T) {
	for i, field := range fields {
		if i == 0 {
			p.write(" " + keyword + " ")
		} else {
			p.write(",")
			p.space()
		}
		p.printDWScript(field)
	}
}
