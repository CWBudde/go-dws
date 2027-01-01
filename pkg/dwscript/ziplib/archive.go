package ziplib

import (
	"archive/zip"
	"bufio"
	"bytes"
	"compress/flate"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/encoding"
)

// Apply the same independent bounds to the archive and the sum of
// uncompressed entry sizes. All arithmetic must also fit on 32-bit hosts.
const (
	maxBytes   = 16 << 20
	maxEntries = 4096
)

var errSize = errors.New("in-memory ZIP byte limit exceeded")

func scriptBytes(s string, remaining int) ([]byte, error) {
	// Data strings use one byte per script character, including #0.
	if len(s) > remaining && utf8.RuneCountInString(s) > remaining {
		return nil, errSize
	}
	return encoding.ScriptStringToBytes(s), nil
}

type writer struct {
	zip               *zip.Writer
	buf               bytes.Buffer
	size, full, count int
}

func newWriter() *writer {
	w := &writer{size: 22} // End of central directory, no comment.
	w.zip = zip.NewWriter(&w.buf)
	return w
}

func (w *writer) add(data string, level int64, name string) error {
	if w.zip == nil {
		return errors.New("ZIP writer already closed")
	}
	if err := checkLevel(level); err != nil {
		return err
	}
	if w.count >= maxEntries {
		return errors.New("too many ZIP entries")
	}
	if len(name) > math.MaxUint16 {
		return errors.New("ZIP entry name too long")
	}
	name = strings.ReplaceAll(name, `\`, "/")
	plain, err := scriptBytes(data, maxBytes-w.full)
	if err != nil {
		return err
	}
	// Raw ZIP headers, with known lengths and no extra fields or data
	// descriptors. Use the DOS epoch so this needs no host clock.
	h := &zip.FileHeader{
		Name: name, Flags: 1 << 11, CreatorVersion: 20, ReaderVersion: 20,
		ModifiedDate: 0x21, //nolint:staticcheck // CreateRaw writes the DOS fields directly and ignores Modified.
		CRC32:        crc32.ChecksumIEEE(plain), UncompressedSize64: uint64(len(plain)),
	}
	packed := plain
	if strings.HasSuffix(name, "/") {
		if len(plain) != 0 {
			return errors.New("ZIP directory cannot contain data")
		}
		h.ExternalAttrs = 0x10
	} else if level != 0 {
		h.Method = zip.Deflate
		packed, err = deflate(plain, level)
		if err != nil {
			return err
		}
	}
	// Local header + central directory record, each followed by its name.
	added := 30 + 46 + 2*len(name) + len(packed)
	if added > maxBytes-w.size {
		return errSize
	}
	h.CompressedSize64 = uint64(len(packed))
	dst, err := w.zip.CreateRaw(h)
	if err != nil {
		return err
	}
	if _, err = dst.Write(packed); err != nil {
		return err
	}
	w.count++
	w.full += len(plain)
	w.size += added
	return nil
}

func (w *writer) finish() (string, error) {
	if w.zip == nil {
		return "", errors.New("ZIP writer already closed")
	}
	if err := w.zip.Close(); err != nil {
		return "", err
	}
	out := encoding.BytesToScriptString(w.buf.Bytes())
	*w = writer{}
	return out, nil
}

// A DEFLATE decoder can reach the final block before consuming the
// advertised compressed size. archive/zip checks the decoded length and
// CRC, but would otherwise accept trailing bytes from the next record.
type entryInflater struct {
	io.ReadCloser
	src *bufio.Reader
}

func inflateEntry(raw io.Reader) io.ReadCloser {
	// Supplying ReadByte keeps flate from reading beyond the final byte.
	src := bufio.NewReader(raw)
	return &entryInflater{ReadCloser: flate.NewReader(src), src: src}
}

func (d *entryInflater) Read(p []byte) (int, error) {
	n, err := d.ReadCloser.Read(p)
	if err == io.EOF {
		if _, end := d.src.Peek(1); end != io.EOF {
			return n, zip.ErrFormat
		}
	}
	return n, err
}

type archive struct {
	files  []*zip.File
	closed bool
}

func openArchive(data []byte) (*archive, error) {
	if len(data) > maxBytes {
		return nil, errSize
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, err
	}
	if len(z.File) > maxEntries {
		return nil, errors.New("too many ZIP entries")
	}
	z.RegisterDecompressor(zip.Deflate, inflateEntry)
	remaining := uint64(maxBytes)
	for _, f := range z.File {
		if f.UncompressedSize64 > remaining || f.CompressedSize64 > uint64(len(data)) {
			return nil, errSize
		}
		remaining -= f.UncompressedSize64
		offset, err := f.DataOffset()
		if err != nil {
			return nil, err
		}
		if offset < 0 || offset > int64(len(data))-int64(f.CompressedSize64) {
			return nil, zip.ErrFormat
		}
	}
	return &archive{files: z.File}, nil
}

func (a *archive) file(i int64) (*zip.File, error) {
	if i < 0 || i >= int64(len(a.files)) {
		return nil, fmt.Errorf("ZIP file index out of bounds (%d)", i)
	}
	return a.files[i], nil
}

func (a *archive) data(i int64) (string, error) {
	f, err := a.file(i)
	if err != nil {
		return "", err
	}
	r, err := f.Open()
	if err != nil {
		return "", err
	}
	// Never trust the advertised length to stop the decompressor. Read
	// one byte past it to require EOF and complete the checksum check.
	b, err := io.ReadAll(io.LimitReader(r, int64(f.UncompressedSize64)+1))
	if closeErr := r.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return "", err
	}
	if uint64(len(b)) != f.UncompressedSize64 {
		return "", zip.ErrFormat
	}
	if crc32.ChecksumIEEE(b) != f.CRC32 {
		return "", zip.ErrChecksum
	}
	return encoding.BytesToScriptString(b), nil
}
