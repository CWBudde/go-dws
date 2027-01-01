package ziplib

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"strings"
	"testing"
)

// Use archive/zip independently so the reader cannot depend on the
// in-memory writer's fixed timestamps or lack of data descriptors.
func descriptorArchive(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	writer := zip.NewWriter(&buf)
	for _, name := range []string{"a", "b"} {
		f, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Write(bytes.Repeat([]byte("abcd"), 8192)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestZipMalformedAndBounds(t *testing.T) {
	data := descriptorArchive(t)
	header := bytes.Index(data, []byte("PK\x01\x02"))
	second := bytes.LastIndex(data, []byte("PK\x01\x02"))
	if header < 0 || header == second {
		t.Fatal("missing directory")
	}
	for _, tc := range []struct {
		name   string
		offset int
		size   uint32
	}{
		{"huge", header + 24, 0xffffffff},
		{"aggregate", second + 24, maxBytes},
		{"compressed", header + 20, maxBytes + 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := bytes.Clone(data)
			binary.LittleEndian.PutUint32(raw[tc.offset:], tc.size)
			if _, err := openArchive(raw); err == nil {
				t.Fatal("accepted oversized archive")
			}
		})
	}
	for _, raw := range [][]byte{nil, []byte("not zip"), data[:len(data)-1], data[header:]} {
		if _, err := openArchive(raw); err == nil {
			t.Fatal("accepted missing or truncated data")
		}
	}
	z, err := openArchive(data)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		got, err := z.data(int64(i))
		if err != nil || got != strings.Repeat("abcd", 8192) {
			t.Fatalf("entry %d, length %d, %v", i, len(got), err)
		}
	}
	for _, tc := range []struct {
		name   string
		offset int
	}{
		{"crc", header + 16},
		{"understated", header + 24},
		{"truncated deflate", header + 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := bytes.Clone(data)
			binary.LittleEndian.PutUint32(raw[tc.offset:], 1)
			z, err := openArchive(raw)
			if err == nil {
				_, err = z.data(0)
			}
			if err == nil {
				t.Fatal("accepted corrupt data")
			}
		})
	}
}

func TestZipResourceLimits(t *testing.T) {
	if _, err := scriptBytes("x", 0); err == nil {
		t.Error("allowed oversized string")
	}
	if b, err := scriptBytes("ÿ", 1); err != nil || !bytes.Equal(b, []byte{255}) {
		t.Errorf("%v,%v", b, err)
	}
	w := newWriter()
	w.full = maxBytes - 1
	if err := w.add("xx", 0, "b"); err == nil {
		t.Fatal("allowed oversized full content")
	}
	if err := w.add("a", 0, "b"); err != nil {
		t.Fatal(err)
	}
	if err := w.add("", 0, strings.Repeat("n", 65536)); err == nil {
		t.Fatal("allowed oversized name")
	}
	w.size = maxBytes
	if err := w.add("", 0, ""); err == nil {
		t.Fatal("allowed oversized headers")
	}
	data, err := w.finish()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := scriptBytes(data, maxBytes)
	if err != nil {
		t.Fatal(err)
	}
	// Zero CRC in a descriptor-free entry is not checked by archive/zip.
	z, err := openArchive(raw)
	if err != nil {
		t.Fatal(err)
	}
	if z.files[0].CRC32 != crc32.ChecksumIEEE([]byte("a")) {
		t.Fatal("wrong checksum")
	}
	z.files[0].CRC32 = 0
	if _, err = z.data(0); !errors.Is(err, zip.ErrChecksum) {
		t.Errorf("checksum: %v", err)
	}
}

func TestZipEntryLimit(t *testing.T) {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w := newWriter()
	for i := 0; i <= maxEntries; i++ {
		if _, err := z.CreateRaw(&zip.FileHeader{Name: "a"}); err != nil {
			t.Fatal(err)
		}
		if err := w.add("", 0, "a"); (err != nil) != (i == maxEntries) {
			t.Fatalf("entry %d: %v", i, err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := openArchive(buf.Bytes()); err == nil {
		t.Fatal("accepted too many entries")
	}
}
