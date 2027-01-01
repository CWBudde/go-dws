package ziplib

import (
	"bytes"
	"compress/flate"
	"errors"
	"math/bits"
)

func checkLevel(level int64) error {
	if level < flate.DefaultCompression || level > flate.BestCompression {
		return errors.New("compression level must be between -1 and 9")
	}
	return nil
}

// deflate emits a raw RFC 1951 stream. DWScript's small zlib streams
// finish in the data block. Go's streaming encoder emits a separate
// empty final block and selects different matches on tiny inputs.
func deflate(src []byte, level int64) ([]byte, error) {
	if err := checkLevel(level); err != nil {
		return nil, err
	}
	if len(src) <= 1024 {
		if level != flate.NoCompression {
			if block := fixedBlock(src); len(block) < len(src)+4 {
				return block, nil
			}
		}
		// Final stored block, little-endian LEN and NLEN (RFC 1951 section 3.2.4).
		lo, hi := byte(len(src)), byte(len(src)>>8)
		return append([]byte{1, lo, hi, ^lo, ^hi}, src...), nil
	}
	var buf bytes.Buffer
	w, err := flate.NewWriter(&buf, int(level))
	if err != nil {
		return nil, err
	}
	if _, err = w.Write(src); err != nil {
		return nil, err
	}
	if err = w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// fixedBlock uses one final block with fixed codes (RFC 1951 section 3.2.6).
// Like zlib's fast matcher, use zero for an absent match. A match
// can overlap its previous occurrence, e.g. a run of one repeated byte.
func fixedBlock(src []byte) []byte {
	var out bitWriter
	out.write(3, 3)
	recent := make(map[[3]byte]int, len(src))
	for pos := 0; pos < len(src); {
		n := 1
		if len(src)-pos >= 3 {
			key := [3]byte(src[pos:])
			prev := recent[key]
			recent[key] = pos
			if prev != 0 {
				n = 3
				for n < 258 && pos+n < len(src) && src[prev+n] == src[pos+n] {
					n++
				}
				out.match(n, pos-prev)
			}
		}
		if n == 1 {
			out.symbol(int(src[pos]))
		}
		pos += n
	}
	out.symbol(256)
	return out.data
}

type bitWriter struct {
	data []byte
	used int
}

// DEFLATE packs fields low bit first and reverses only Huffman codes.
func (w *bitWriter) write(value, width int) {
	for width > 0 {
		if w.used == 0 {
			w.data = append(w.data, 0)
		}
		n := min(width, 8-w.used)
		w.data[len(w.data)-1] |= byte(value << w.used)
		w.used = (w.used + n) % 8
		value >>= n
		width -= n
	}
}

func (w *bitWriter) huffman(code, width int) {
	w.write(int(bits.Reverse16(uint16(code))>>(16-width)), width)
}

func (w *bitWriter) symbol(s int) {
	switch {
	case s < 144:
		w.huffman(0x30+s, 8)
	case s < 256:
		w.huffman(0x190+s-144, 9)
	case s < 280:
		w.huffman(s-256, 7)
	default:
		w.huffman(0xc0+s-280, 8)
	}
}

// RFC 1951 section 3.2.5 groups four length codes or two distance
// codes at each additional bit width. The low bits are literal.
func matchCode(v, groupBits int) (code, extra, width int) {
	width = max(0, bits.Len(uint(v))-groupBits-1)
	return (v >> width) + (width << groupBits), v & ((1 << width) - 1), width
}

func (w *bitWriter) match(length, distance int) {
	if length == 258 {
		w.symbol(285)
	} else {
		code, extra, width := matchCode(length-3, 2)
		w.symbol(257 + code)
		w.write(extra, width)
	}
	code, extra, width := matchCode(distance-1, 1)
	w.huffman(code, 5)
	w.write(extra, width)
}
