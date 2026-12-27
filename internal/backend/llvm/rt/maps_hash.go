package rt

import (
	"math"
	"math/bits"
	"reflect"
)

// Keys and IndexOf compare inline elements structurally. Dynamic arrays
// and objects keep identity, while bound methods compare receiver and target.
func (r *Runtime) sameElement(a, b any) bool {
	a, b = variantPayload(a), variantPayload(b)
	if isJSON(a) || isJSON(b) {
		return r.variantEqual(a, b)
	}
	switch x := a.(type) {
	case *Set:
		y, ok := b.(*Set)
		return ok && x.Equal(y)
	case *Closure:
		y, ok := b.(*Closure)
		return ok && sameClosure(x, y)
	}
	left, inline := inlineCells(a)
	if !inline {
		return a == b
	}
	right, ok := inlineCells(b)
	if !ok || len(left) != len(right) {
		return false
	}
	for i := range left {
		if !r.sameElement(left[i].Value, right[i].Value) {
			return false
		}
	}
	return true
}

func isJSON(x any) bool {
	_, ok := x.(*jsonValue)
	return ok
}

const (
	mapBasis uint32 = 2166136261
	mapPrime uint32 = 16777619
)

// DWSHashCode mixes each data slot with FNV-1a. Zero is reserved for
// empty slots in the upstream table.
func (r *Runtime) mapHash(key any) uint32 {
	h := mapBasis
	if cells, ok := inlineCells(key); ok {
		for i := range cells {
			h = (h ^ r.mapSlotHash(cells[i].Value)) * mapPrime
		}
	} else {
		h = (h ^ r.mapSlotHash(key)) * mapPrime
	}
	if h == 0 {
		return mapBasis
	}
	return h
}

func (r *Runtime) mapSlotHash(x any) uint32 {
	x = variantPayload(x)
	switch v := x.(type) {
	case *jsonValue:
		// Like the evaluator, distribute JSON keys by their text. Equal
		// members of one document then share an entry.
		return mapStringHash(r.jsonText(v))
	case Text:
		return mapStringHash(v)
	case int64:
		return mapIntegerHash(uint64(v))
	case float64:
		if v == 0 {
			return mapIntegerHash(0)
		}
		return mapIntegerHash(math.Float64bits(v))
	case bool:
		if v {
			return mapIntegerHash(255)
		}
	case ClassRef:
		return mapIntegerHash(uint64(v))
	case *Closure:
		if v != nil {
			return mapIntegerHash(uint64(v.target))
		}
	case *Set:
		h := mapBasis
		for _, n := range v.bounds {
			h = (h ^ mapIntegerHash(n)) * mapPrime
		}
		return h
	default:
		if _, ok := inlineCells(x); ok {
			return r.mapHash(x)
		}
		// Reference-valued keys use the low word of the instance address.
		if p := reflect.ValueOf(x); p.Kind() == reflect.Pointer {
			return mapIntegerHash(uint64(uint32(p.Pointer())))
		}
	}
	return mapIntegerHash(0)
}

func mapIntegerHash(n uint64) uint32 {
	mix := func(v uint32) uint32 { return bits.RotateLeft32(v*0xcc9e2d51, 15) * 0x1b873593 }
	return max(1, (mix(uint32(n))+0xe6546b64)^mix(uint32(n>>32)))
}

// mapStringHash computes seed-zero xxHash32 over UTF-16LE. Load words
// directly from Text to preserve unpaired surrogates without transcoding.
func mapStringHash(t Text) uint32 {
	const (
		p1 uint32 = 2654435761
		p2 uint32 = 2246822519
		p3 uint32 = 3266489917
		p4 uint32 = 668265263
		p5 uint32 = 374761393
	)
	word := func(i int) uint32 {
		return uint32(t[i+1]) | uint32(t[i])<<8 | uint32(t[i+3])<<16 | uint32(t[i+2])<<24
	}
	h := p5
	i := 0
	if len(t) >= 16 {
		round := func(v uint32, i int) uint32 { return bits.RotateLeft32(v+word(i)*p2, 13) * p1 }
		a, b, c, d := p1, p2, uint32(0), uint32(0)
		a += p2
		d -= p1
		for ; i+16 <= len(t); i += 16 {
			a = round(a, i)
			b = round(b, i+4)
			c = round(c, i+8)
			d = round(d, i+12)
		}
		h = bits.RotateLeft32(a, 1) + bits.RotateLeft32(b, 7) + bits.RotateLeft32(c, 12) + bits.RotateLeft32(d, 18)
	}
	h += uint32(len(t))
	for ; i+4 <= len(t); i += 4 {
		h = bits.RotateLeft32(h+word(i)*p3, 17) * p4
	}
	if i+2 <= len(t) {
		h = bits.RotateLeft32(h+uint32(t[i+1])*p5, 11) * p1
		h = bits.RotateLeft32(h+uint32(t[i])*p5, 11) * p1
	}
	h = (h ^ (h >> 15)) * p2
	h = (h ^ (h >> 13)) * p3
	return h ^ (h >> 16)
}
