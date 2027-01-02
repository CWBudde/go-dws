package timeseries

import (
	"cmp"
	"math"
	"slices"
	"strconv"
)

// A sequence has one representation at a time. Writes use a sparse map.
// Optimize replaces it with a contiguous, time-ordered slice. The timeline
// retains all timestamps, even when the value in every sequence is NaN.
type sequence struct {
	values   map[int64]float64
	packed   []point
	index    int64
	decimals int
}

type point struct {
	stamp int64
	value float64
}

func (seq *sequence) store(stamp int64, raw float64) error {
	value, err := roundSample(raw, seq.decimals)
	if err != nil {
		return err
	}
	// A write reopens only this sequence. Never rescale old samples.
	if seq.values == nil {
		seq.values = make(map[int64]float64, len(seq.packed)+1)
		for _, p := range seq.packed {
			seq.values[p.stamp] = p.value
		}
		seq.packed = nil
	}
	if math.IsNaN(value) {
		delete(seq.values, stamp)
	} else {
		seq.values[stamp] = value
	}
	return nil
}

// Fixed-point formatting rounds the original binary float to nearest
// even. Multiplying by a power of ten first can create a false tie.
func roundSample(value float64, decimals int) (float64, error) {
	switch {
	case math.IsNaN(value) || math.IsInf(value, 0):
		return value, nil
	case decimals == 0:
		return math.RoundToEven(value), nil
	case decimals < 0:
		// Subtract the IEEE remainder to round to an even multiple
		// without overflowing when scaling a large quotient back up.
		return value - math.Remainder(value, math.Pow10(-decimals)), nil
	}
	return strconv.ParseFloat(strconv.FormatFloat(value, 'f', decimals, 64), 64)
}

func (seq *sequence) optimize() {
	if seq.values == nil {
		return
	}
	seq.packed = make([]point, 0, len(seq.values))
	for stamp, v := range seq.values {
		seq.packed = append(seq.packed, point{stamp, v})
	}
	slices.SortFunc(seq.packed, func(a, b point) int { return cmp.Compare(a.stamp, b.stamp) })
	seq.values = nil
}

func (seq *sequence) search(stamp int64) (int, bool) {
	return slices.BinarySearchFunc(seq.packed, stamp, func(p point, t int64) int { return cmp.Compare(p.stamp, t) })
}

func (seq *sequence) sample(stamp int64) float64 {
	if seq.values != nil {
		if v, ok := seq.values[stamp]; ok {
			return v
		}
	} else if i, found := seq.search(stamp); found {
		return seq.packed[i].value
	}
	return math.NaN()
}

// Read a contiguous part of the shared timeline. In packed mode one
// binary search locates the start, then both slices advance together.
func (seq *sequence) extract(timeline []int64, ignoreNulls bool, times *[]int64, values *[]float64) {
	if len(timeline) == 0 {
		return
	}
	i, _ := seq.search(timeline[0])
	for _, stamp := range timeline {
		v, ok := seq.values[stamp]
		if i < len(seq.packed) && seq.packed[i].stamp == stamp {
			v, ok = seq.packed[i].value, true
			i++
		}
		if !ok {
			if ignoreNulls {
				continue
			}
			v = math.NaN()
		}
		*times = append(*times, stamp)
		*values = append(*values, v)
	}
}
