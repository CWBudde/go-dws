package tabular

import (
	"errors"
	"fmt"
	"strings"
)

type operation uint8

const (
	readColumn operation = iota
	square
	subtract
)

type instruction struct {
	column []float64
	op     operation
}

// Each call binds the column slices once and reuses a single stack across
// rows. The table retains no expression or stack after the call.
type expression struct {
	code  []instruction
	stack []float64
}

var errUnbalanced = errors.New("Unbalanced opcodes") //nolint:staticcheck // DWScript message.

// Validate the whole postfix expression, including for a table with no rows.
//
//nolint:staticcheck // ST1005: preserve the DWScript diagnostics.
func (t *table) compile(codes []string) (*expression, error) {
	code := make([]instruction, len(codes))
	var depth, peak int
	for i, token := range codes {
		switch token {
		case "sqr":
			if depth < 1 {
				return nil, errUnbalanced
			}
			code[i].op = square
		case "-":
			if depth < 2 {
				return nil, errUnbalanced
			}
			depth--
			code[i].op = subtract
		default:
			name, quoted := strings.CutPrefix(token, `"`)
			name, closed := strings.CutSuffix(name, `"`)
			if !quoted || !closed || name == "" || strings.ContainsRune(name, '"') {
				return nil, fmt.Errorf(`Syntax error for "%s"`, token)
			}
			col, ok := t.columns[name]
			if !ok {
				return nil, fmt.Errorf(`Unknown column "%s"`, name)
			}
			code[i] = instruction{op: readColumn, column: col}
			depth++
			peak = max(peak, depth)
		}
	}
	if depth != 1 {
		return nil, errUnbalanced
	}
	return &expression{code: code, stack: make([]float64, peak)}, nil
}

func (e *expression) eval(row int) float64 {
	stack := e.stack
	n := 0
	for _, inst := range e.code {
		switch inst.op {
		case readColumn:
			stack[n] = inst.column[row]
			n++
		case square:
			stack[n-1] *= stack[n-1]
		case subtract:
			n--
			stack[n-1] -= stack[n]
		}
	}
	return stack[0]
}
