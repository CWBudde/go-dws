package ast

import (
	"strings"

	"github.com/cwbudde/go-dws/pkg/token"
)

// JSONQueryExpression is an opt-in, in-memory query. Children follow source
// order. Contextual keywords keep their spelling because they lex as names.
type JSONQueryExpression struct {
	Into           *AddressOfExpression `ast:"order:6"`
	Source         Expression           `ast:"order:1"`
	Where          Expression           `ast:"order:2"`
	WhereKeyword   string
	GroupByKeyword string
	OrderByKeyword string
	SelectKeyword  string
	IntoKeyword    string
	GroupBy        []*Identifier    `ast:"order:3"`
	OrderBy        []*JSONOrderNode `ast:"order:4"`
	Select         []*Identifier    `ast:"order:5"`
	BaseNode
}

func (*JSONQueryExpression) expressionNode() {}

func (q *JSONQueryExpression) String() string {
	if q.Source == nil {
		return "from"
	}
	s := "from " + q.Source.String()
	if q.Where != nil {
		s += " where " + q.Where.String()
	}
	if len(q.GroupBy) > 0 {
		s += " group by " + queryNames(q.GroupBy)
	}
	if len(q.OrderBy) > 0 {
		terms := make([]string, len(q.OrderBy))
		for i, key := range q.OrderBy {
			terms[i] = key.String()
		}
		s += " order by " + strings.Join(terms, ", ")
	}
	if len(q.Select) > 0 {
		s += " select " + queryNames(q.Select)
	}
	if q.Into != nil {
		s += " into " + q.Into.String()
	}
	return s
}

func queryNames(fields []*Identifier) string {
	names := make([]string, len(fields))
	for i, f := range fields {
		names[i] = f.Value
	}
	return strings.Join(names, ", ")
}

// JSONOrderNode holds a single field and its optional asc or desc token.
type JSONOrderNode struct {
	Field     *Identifier
	Direction token.Token
	BaseNode
}

func (o *JSONOrderNode) String() string {
	if o.Direction.Literal == "" {
		return o.Field.Value
	}
	return o.Field.Value + " " + o.Direction.Literal
}
