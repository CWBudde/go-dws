// Package ziplib binds the in-memory subset of DWScript's System.Zip.
// No binding opens a file or extracts an archive to the filesystem.
package ziplib

import (
	"archive/zip"
	_ "embed"
	"errors"
	"hash/crc32"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/pkg/dwscript"
)

//go:embed zip.pas
var source string

// Register installs System.Zip as an implicit unit. Under an explicit
// policy, grant System.Zip in the executing engine's Capabilities.HostUnits.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "System.Zip", Implicit: true, Source: source,
		Bindings: map[string]any{
			"StartDeflate":   tDeflateCompressor.start,
			"WriteDeflate":   tDeflateCompressor.write,
			"FlushDeflate":   tDeflateCompressor.flush,
			"DeflateCRC":     tDeflateCompressor.checksum,
			"DeflateSizeIn":  tDeflateCompressor.sizeIn,
			"DeflateSizeOut": tDeflateCompressor.sizeOut,
			"StartZip":       func(w tZipWriter) error { return w.Attach(newWriter(), nil) },
			"AddZipData":     tZipWriter.add,
			"FinishZip":      tZipWriter.finish,
			"OpenZip":        tZipReader.open,
			"ZipCount":       tZipReader.count,
			"ZipIndex":       tZipReader.index,
			"ZipName":        tZipReader.name,
			"ZipData":        tZipReader.data,
			"ZipFullSize":    tZipReader.fullSize,
			"ZipPackedSize":  tZipReader.zipSize,
			"CloseZip":       tZipReader.close,
		},
	})
}

func state[T any](o dwscript.Object) (*T, error) {
	v, err := o.State()
	if err != nil {
		return nil, err
	}
	s, ok := v.(*T)
	if !ok {
		return nil, errors.New("invalid System.Zip object")
	}
	return s, nil
}

type tDeflateCompressor struct{ dwscript.Object }
type compressor struct {
	input, output []byte
	level         int64
	size          int64
	crc           uint32
}

func (c tDeflateCompressor) start(level int64) error {
	if err := checkLevel(level); err != nil {
		return err
	}
	return c.Attach(&compressor{level: level}, nil)
}

func (c tDeflateCompressor) write(data string) error {
	s, err := state[compressor](c.Object)
	if err != nil {
		return err
	}
	if s.output != nil {
		return errors.New("Compressor already flushed") //nolint:staticcheck // Match the script-visible DWScript diagnostic.
	}
	b, err := scriptBytes(data, maxBytes-len(s.input))
	if err != nil {
		return err
	}
	s.input = append(s.input, b...)
	s.size += int64(len(b))
	s.crc = crc32.Update(s.crc, crc32.IEEETable, b)
	return nil
}

func (c tDeflateCompressor) flush() (string, error) {
	s, err := state[compressor](c.Object)
	if err != nil {
		return "", err
	}
	if s.output == nil {
		s.output, err = deflate(s.input, s.level)
		if err != nil {
			return "", err
		}
		s.input = nil
	}
	return encoding.BytesToScriptString(s.output), nil
}

func (c tDeflateCompressor) checksum() (int64, error) {
	s, err := state[compressor](c.Object)
	if err != nil {
		return 0, err
	}
	return int64(s.crc), nil
}

func (c tDeflateCompressor) sizeIn() (int64, error) {
	s, err := state[compressor](c.Object)
	if err != nil {
		return 0, err
	}
	return s.size, nil
}

func (c tDeflateCompressor) sizeOut() (int64, error) {
	s, err := state[compressor](c.Object)
	if err != nil {
		return 0, err
	}
	return int64(len(s.output)), nil
}

type tZipWriter struct{ dwscript.Object }

func (w tZipWriter) add(data string, level int64, name string) error {
	s, err := state[writer](w.Object)
	if err != nil {
		return err
	}
	return s.add(data, level, name)
}

func (w tZipWriter) finish() (string, error) {
	s, err := state[writer](w.Object)
	if err != nil {
		return "", err
	}
	return s.finish()
}

type tZipReader struct{ dwscript.Object }

func (r tZipReader) open(data string) error {
	b, err := scriptBytes(data, maxBytes)
	if err != nil {
		return err
	}
	z, err := openArchive(b)
	if err != nil {
		return err
	}
	return r.Attach(z, nil)
}

func (r tZipReader) archive() (*archive, error) {
	a, err := state[archive](r.Object)
	if err != nil {
		return nil, err
	}
	if a.closed {
		return nil, errors.New("ZIP reader already closed")
	}
	return a, nil
}

func (r tZipReader) close() error {
	a, err := r.archive()
	if err != nil {
		return err
	}
	*a = archive{closed: true}
	return nil
}

func (r tZipReader) count() (int64, error) {
	a, err := r.archive()
	if err != nil {
		return 0, err
	}
	return int64(len(a.files)), nil
}

func (r tZipReader) index(name string) (int64, error) {
	a, err := r.archive()
	if err != nil {
		return 0, err
	}
	for i, f := range a.files {
		if f.Name == name {
			return int64(i), nil
		}
	}
	return -1, nil
}

func (r tZipReader) file(i int64) (*zip.File, error) {
	a, err := r.archive()
	if err != nil {
		return nil, err
	}
	return a.file(i)
}

func (r tZipReader) name(i int64) (string, error) {
	f, err := r.file(i)
	if err != nil {
		return "", err
	}
	return f.Name, nil
}

func (r tZipReader) fullSize(i int64) (int64, error) {
	f, err := r.file(i)
	if err != nil {
		return 0, err
	}
	return int64(f.UncompressedSize64), nil
}

func (r tZipReader) zipSize(i int64) (int64, error) {
	f, err := r.file(i)
	if err != nil {
		return 0, err
	}
	return int64(f.CompressedSize64), nil
}

func (r tZipReader) data(i int64) (string, error) {
	a, err := r.archive()
	if err != nil {
		return "", err
	}
	return a.data(i)
}
