package ziplib

import (
	"bytes"
	"compress/flate"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"testing"
)

// Raw DEFLATE vectors from zlib 1.3.1 (level 1, windowBits -15).
func TestZipDeflateBytes(t *testing.T) {
	for _, tc := range []struct{ data, hex string }{
		{"", "0300"},
		{"abc", "4B4C4A0600"},
		{"hello", "CB48CDC9C90700"},
		{strings.Repeat("abc", 6), "4B4C4A4E444500"},
		{strings.Repeat("a", 50), "4B4C24150000"},
		{"\x00\x7f\x80\xff", "63A86FF80F00"},
		{strings.Repeat("hello", 10), "CB48CDC9C9CF20850000"},
	} {
		b, err := deflate([]byte(tc.data), 1)
		if err != nil || fmt.Sprintf("%X", b) != tc.hex {
			t.Errorf("%q: %X %v, want %s", tc.data, b, err, tc.hex)
		}
	}
}

func TestZipDeflateRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewPCG(17, 29))
	var inputs [][]byte
	for _, n := range []int{0, 1, 2, 3, 4, 8, 11, 24, 128, 255, 258, 259, 260, 512, 1023, 1024, 1025, 65535, 65536, 100005} {
		random := make([]byte, n)
		for i := range random {
			random[i] = byte(rng.Uint32())
		}
		inputs = append(inputs, random, bytes.Repeat([]byte{0xf6}, n), bytes.Repeat(random[:n/3], 3))
	}
	for _, data := range inputs {
		for _, level := range []int{-1, 0, 1, 7, 9} {
			packed, err := deflate(data, int64(level))
			if err != nil {
				t.Fatal(err)
			}
			r := flate.NewReader(bytes.NewReader(packed))
			unpacked, err := io.ReadAll(io.LimitReader(r, int64(len(data))+1))
			if closeErr := r.Close(); closeErr != nil {
				t.Error(closeErr)
			}
			if err != nil || !bytes.Equal(unpacked, data) {
				t.Fatalf("%d bytes level %d: got %d bytes, %v", len(data), level, len(unpacked), err)
			}
		}
	}
}

// Exercise every match length and distance width used by the short
// encoder in a single stream, including overlapping copies.
func TestZipDeflateCodes(t *testing.T) {
	var out bitWriter
	out.write(3, 3)
	want := make([]byte, 1024, 1024*160)
	for i := range want {
		want[i] = byte(i)
		out.symbol(int(want[i]))
	}
	for distance := 1; distance <= 1024; distance++ {
		length := 3 + (distance-1)%256
		out.match(length, distance)
		for range length {
			want = append(want, want[len(want)-distance])
		}
	}
	out.symbol(256)
	r := flate.NewReader(bytes.NewReader(out.data))
	got, err := io.ReadAll(io.LimitReader(r, int64(len(want))+1))
	if closeErr := r.Close(); closeErr != nil {
		t.Error(closeErr)
	}
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("decoded %d of %d bytes: %v", len(got), len(want), err)
	}
}
