// Package tabular provides in-memory Float columns and postfix expressions
// for the standalone subset of DWScript System.Data.Tabular.
package tabular

import (
	_ "embed"
	"errors"
	"fmt"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

//go:embed tabular.pas
var source string

// Register installs System.Data.Tabular as an implicit unit. Under an
// explicit access policy, grant System.Data.Tabular in the executing
// engine's HostUnits. No database or filesystem is required.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "System.Data.Tabular", Source: source, Implicit: true,
		Bindings: map[string]any{
			"InitTable": func(tab tabularData) error {
				return tab.Attach(&table{columns: make(map[string][]float64)}, nil)
			},
			"AddTableColumn":     tabularData.add,
			"DropTableColumn":    tabularData.drop,
			"ComputeTableColumn": tabularData.compute,
			"AggregateTable":     tabularData.aggregate,
		},
	})
}

type tabularData struct{ dwscript.Object }

// Column names are data. Upstream IndexOfColumn compares them exactly.
type table struct {
	columns map[string][]float64
	rows    int
}

func (tab tabularData) data() (*table, error) {
	v, err := tab.State()
	if err != nil {
		return nil, err
	}
	t, ok := v.(*table)
	if !ok {
		return nil, errors.New("invalid TabularData")
	}
	return t, nil
}

//nolint:staticcheck // ST1005: preserve the DWScript diagnostics.
func (t *table) checkColumn(name string, rows int) error {
	if name == "" {
		return errors.New("Name should not be empty")
	}
	if _, ok := t.columns[name]; ok {
		return fmt.Errorf(`Column with name "%s" already exists`, name)
	}
	if len(t.columns) != 0 && rows != t.rows {
		return fmt.Errorf("Mismatching number of elements (got %d, expected %d)", rows, t.rows)
	}
	return nil
}

func (tab tabularData) add(name string, values []float64) error {
	t, err := tab.data()
	if err != nil {
		return err
	}
	if err := t.checkColumn(name, len(values)); err != nil {
		return err
	}
	// The FFI marshals the script array into a fresh Go slice for this call.
	t.columns[name] = values
	t.rows = len(values)
	return nil
}

func (tab tabularData) drop(name string) (bool, error) {
	t, err := tab.data()
	if err != nil {
		return false, err
	}
	if _, ok := t.columns[name]; !ok {
		return false, nil
	}
	delete(t.columns, name)
	if len(t.columns) == 0 {
		t.rows = 0
	}
	return true, nil
}

func (tab tabularData) compute(name string, codes []string) error {
	t, err := tab.data()
	if err != nil {
		return err
	}
	if err := t.checkColumn(name, t.rows); err != nil {
		return err
	}
	expr, err := t.compile(codes)
	if err != nil {
		return err
	}
	column := make([]float64, t.rows)
	for i := range column {
		column[i] = expr.eval(i)
	}
	t.columns[name] = column
	return nil
}

func (tab tabularData) aggregate(name string, codes []string) (float64, error) {
	t, err := tab.data()
	if err != nil {
		return 0, err
	}
	expr, err := t.compile(codes)
	if err != nil {
		return 0, err
	}
	if name != "sum" {
		return 0, fmt.Errorf(`Unsupported aggregate function "%s"`, name) //nolint:staticcheck // DWScript message.
	}
	var sum float64
	for i := range t.rows {
		sum += expr.eval(i)
	}
	return sum, nil
}
