// Package classes installs the in-memory collection types from DWScript's
// Classes unit. It contains no file operations.
package classes

import (
	_ "embed"
	"errors"
	"strings"
	"unicode/utf16"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

//go:embed classes.pas
var source string

// Register installs Classes as an implicit unit. With an explicit policy
// grant "Classes" in [dwscript.Capabilities.HostUnits] on the running engine.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "Classes", Implicit: true, Source: source,
		Bindings: map[string]any{
			"InitBuilder":  func(b tStringBuilder) error { return b.Attach(new(builder), nil) },
			"WriteBuilder": tStringBuilder.write,
			"ReadBuilder":  tStringBuilder.read,
			"BuilderSize":  tStringBuilder.size,
			"ResetBuilder": tStringBuilder.reset,
			"ParseLines":   parseLines,
			"ParseComma":   parseComma,
			"FormatComma":  formatComma,
		},
	})
}

type tStringBuilder struct{ dwscript.Object }
type builder struct {
	text  strings.Builder
	bytes int64
}

func (b tStringBuilder) state() (*builder, error) {
	v, err := b.State()
	if err != nil {
		return nil, err
	}
	state, ok := v.(*builder)
	if !ok {
		return nil, errors.New("invalid string builder state")
	}
	return state, nil
}

func (b tStringBuilder) write(s string) error {
	state, err := b.state()
	if err != nil {
		return err
	}
	state.text.WriteString(s)
	// DWScript exposes the stream size in bytes, including both halves
	// of a UTF-16 surrogate pair, independently of script String.Length.
	for _, r := range s {
		state.bytes += int64(2 * utf16.RuneLen(r))
	}
	return nil
}

func (b tStringBuilder) read() (string, error) {
	state, err := b.state()
	if err != nil {
		return "", err
	}
	return state.text.String(), nil
}

func (b tStringBuilder) size() (int64, error) {
	state, err := b.state()
	if err != nil {
		return 0, err
	}
	return state.bytes, nil
}

func (b tStringBuilder) reset() error {
	state, err := b.state()
	if err != nil {
		return err
	}
	state.text.Reset()
	state.bytes = 0
	return nil
}
