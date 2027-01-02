// Package timeseries provides the in-memory subset of System.Data.TimeSeries.
// Each TimeSeries object owns its sequences and their shared timeline.
package timeseries

import (
	_ "embed"
	"errors"
	"fmt"
	"slices"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

//go:embed timeseries.pas
var source string

// Register installs System.Data.TimeSeries for explicit imports. With an
// explicit access policy, grant the unit in the running engine's HostUnits.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "System.Data.TimeSeries", Source: source,
		Bindings: map[string]any{
			"InitSeries": func(ts timeSeries) error {
				return ts.Attach(&series{names: make(map[string]*sequence)}, nil)
			},
			"AddSeries":   timeSeries.add,
			"CountSeries": timeSeries.count,
			"PackSeries":  timeSeries.optimize,
			"WriteSample": timeSeries.store,
			"ReadSample":  timeSeries.get,
			"NextStamp":   timeSeries.next,
			"ReadSamples": timeSeries.extract,
		},
	})
}

type timeSeries struct{ dwscript.Object }

// Timestamps are shared, values are sparse. A write to one sequence
// never needs to allocate or shift values in any other sequence.
type series struct {
	names              map[string]*sequence
	times              []int64
	count, initialized int64
}

func (ts timeSeries) data() (*series, error) {
	v, err := ts.State()
	if err != nil {
		return nil, err
	}
	s, ok := v.(*series)
	if !ok {
		return nil, errors.New("invalid TimeSeries")
	}
	return s, nil
}

func (ts timeSeries) add(name string, decimals int64) (int64, error) {
	s, err := ts.data()
	if err != nil {
		return 0, err
	}
	if decimals < -20 || decimals > 20 {
		return 0, fmt.Errorf("sequence decimal precision %d outside -20..20", decimals)
	}
	// Names are data, compared exactly by DWScript's SequenceByName.
	// Repeated names get separate indices but lookup finds the first.
	index := s.count
	if _, ok := s.names[name]; !ok {
		s.names[name] = &sequence{index: index, decimals: int(decimals)}
	}
	s.count++
	return index, nil
}

func (ts timeSeries) count() (int64, error) {
	s, err := ts.data()
	if err != nil {
		return 0, err
	}
	return s.count, nil
}

func (ts timeSeries) lookup(name string) (*series, *sequence, error) {
	s, err := ts.data()
	if err != nil {
		return nil, nil, err
	}
	seq := s.names[name]
	if seq == nil {
		return nil, nil, fmt.Errorf(`Unknown sequence "%s"`, name) //nolint:staticcheck // Match DWScript’s script-visible diagnostic.
	}
	return s, seq, nil
}

func (ts timeSeries) store(name string, stamp int64, value float64) error {
	s, seq, err := ts.lookup(name)
	if err != nil {
		return err
	}
	if err := seq.store(stamp, value); err != nil {
		return err
	}
	if n := len(s.times); n == 0 || stamp > s.times[n-1] {
		s.times = append(s.times, stamp)
	} else if i, found := slices.BinarySearch(s.times, stamp); !found {
		s.times = slices.Insert(s.times, i, stamp)
	}
	s.initialized = max(s.initialized, seq.index+1)
	return nil
}

func (ts timeSeries) optimize() error {
	s, err := ts.data()
	if err != nil {
		return err
	}
	for _, seq := range s.names {
		seq.optimize()
	}
	return nil
}

func (ts timeSeries) get(name string, stamp int64) (float64, error) {
	s, seq, err := ts.lookup(name)
	if err != nil {
		return 0, err
	}
	if _, found := slices.BinarySearch(s.times, stamp); found {
		s.initialized = max(s.initialized, seq.index+1)
	}
	return seq.sample(stamp), nil
}

func (ts timeSeries) next(stamp *int64) (bool, error) {
	s, err := ts.data()
	if err != nil {
		return false, err
	}
	// Only a cursor before the first timestamp can start between samples.
	// Inside the timeline, advancement requires an exact match.
	i, found := slices.BinarySearch(s.times, *stamp)
	if found {
		i++
	} else if i != 0 {
		return false, nil
	}
	if i == len(s.times) {
		return false, nil
	}
	*stamp = s.times[i]
	return true, nil
}

func (ts timeSeries) extract(name string, first, last int64, ignoreNulls bool, times *[]int64, values *[]float64) error {
	s, seq, err := ts.lookup(name)
	if err != nil {
		return err
	}
	// The reference allocates columns through the highest sequence
	// accessed at an existing timestamp. Later columns have no rows yet.
	if first > last || seq.index >= s.initialized {
		return nil
	}
	start, _ := slices.BinarySearch(s.times, first)
	end, found := slices.BinarySearch(s.times, last)
	if found {
		end++
	}
	seq.extract(s.times[start:end], ignoreNulls, times, values)
	return nil
}
