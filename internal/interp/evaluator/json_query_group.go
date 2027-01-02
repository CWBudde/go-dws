package evaluator

import (
	"github.com/cwbudde/go-dws/internal/jsonvalue"
	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// Group membership is determined before projection, so a group key need
// not be selected. Iterating sorted rows fixes both the order of the first
// occurrence of each group and the order of the rows inside it.
func (e *Evaluator) collectJSONRows(q *ast.JSONQueryExpression, rows []*jsonvalue.Value) Value {
	var result *jsonvalue.Value
	if len(q.GroupBy) == 0 {
		result = jsonvalue.NewArray()
	} else {
		result = jsonvalue.NewObject()
	}
	keep := queryProjection(q.Select)
	for _, row := range rows {
		bucket, conflict := queryBucket(result, row, q.GroupBy)
		if conflict != nil {
			return e.newError(conflict, "JSON group field conflicts with GROUP_FAIL")
		}
		if keep != nil {
			row.ObjectRetain(keep)
		}
		bucket.ArrayAppend(row)
	}
	return boxJSON(result)
}

// queryBucket follows alternating field names and scalar keys down to a
// leaf array. Missing and non-scalar keys share GROUP_FAIL at that level.
// A JSON key named GROUP_FAIL is legal unless both shapes are needed.
func queryBucket(root, row *jsonvalue.Value, fields []*ast.Identifier) (*jsonvalue.Value, *ast.Identifier) {
	current := root
	for i, field := range fields {
		value := row.ObjectGet(field.Value)
		key, ok := queryGroupKey(value)
		if !ok {
			bucket := queryChild(current, "GROUP_FAIL", jsonvalue.KindArray)
			if bucket.Kind() != jsonvalue.KindArray {
				return nil, field
			}
			return bucket, nil
		}
		group := queryChild(current, field.Value, jsonvalue.KindObject)
		if group.Kind() != jsonvalue.KindObject {
			return nil, field
		}
		if i == len(fields)-1 {
			return queryChild(group, key, jsonvalue.KindArray), nil
		}
		current = queryChild(group, key, jsonvalue.KindObject)
	}
	return current, nil
}

func queryChild(parent *jsonvalue.Value, key string, kind jsonvalue.Kind) *jsonvalue.Value {
	child := parent.ObjectGet(key)
	if child == nil {
		if kind == jsonvalue.KindArray {
			child = jsonvalue.NewArray()
		} else {
			child = jsonvalue.NewObject()
		}
		parent.ObjectSet(key, child)
	}
	return child
}

// Group names use raw string contents and the JSON spelling of scalar
// values. For example, the number 1 and the string "1" share one bucket.
func queryGroupKey(value *jsonvalue.Value) (string, bool) {
	switch value.Kind() {
	case jsonvalue.KindString:
		return value.StringValue(), true
	case jsonvalue.KindBoolean, jsonvalue.KindNull, jsonvalue.KindInt64, jsonvalue.KindNumber:
		return jsonvalue.Stringify(value), true
	}
	return "", false
}

func queryProjection(fields []*ast.Identifier) func(string) bool {
	if len(fields) == 0 {
		return nil
	}
	names := make(map[string]bool, len(fields))
	for _, field := range fields {
		names[ident.Normalize(field.Value)] = true
	}
	return func(key string) bool { return names[ident.Normalize(key)] }
}
