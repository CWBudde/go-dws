package rt

import (
	"fmt"
	"math"
	"time"
)

// DWScript exposes its xorshift state XORed with this initial value.
const mathDefaultSeed uint64 = 88172645463325252

func mathRandomCalls(s serviceTable) {
	s.add("random", func(r *Runtime, _ []any) any { return r.mathRandom() }, Float)
	s.add("setrandseed", func(r *Runtime, args []any) any {
		r.randomState = uint64(r.IntegerValue(args[0])) ^ mathDefaultSeed
		return nil
	}, Void, Integer)
	s.add("randseed", func(r *Runtime, _ []any) any {
		return int64(r.mathSeed() ^ mathDefaultSeed)
	}, Integer)
	s.add("randomize", func(r *Runtime, _ []any) any {
		r.randomState = uint64(time.Now().UnixNano())
		return nil
	}, Void)
	s.add("randomint", func(r *Runtime, args []any) any {
		n := r.IntegerValue(args[0])
		if n <= 0 {
			r.Fail(fmt.Sprintf("RandomInt() expects max > 0, got %d", n))
			return nil
		}
		return int64(r.mathRandom() * float64(n))
	}, Integer, Integer)
	s.add("randg", mathRandG, Float)
	s.add("randg", mathRandG, Float, Float, Float)
}

func (r *Runtime) mathSeed() uint64 {
	if r.randomState == 0 {
		return mathDefaultSeed
	}
	return r.randomState
}

func (r *Runtime) mathRandom() float64 {
	x := r.mathSeed()
	x ^= x << 13
	x ^= x >> 17
	x ^= x << 5
	r.randomState = x
	return float64(x>>1) / (1 << 63)
}

func mathRandG(r *Runtime, args []any) any {
	mean, sigma := 0.0, 1.0
	if len(args) == 2 {
		mean, sigma = r.NumberValue(args[0]), r.NumberValue(args[1])
	}
	for {
		x, y := 2*r.mathRandom()-1, 2*r.mathRandom()-1
		n := x*x + y*y
		if n > 0 && n < 1 {
			return math.Sqrt(-2*math.Log(n)/n)*x*sigma + mean
		}
	}
}
