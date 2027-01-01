// Package inifiles provides the in-memory subset of DWScript System.IniFiles.
// Each TIniFile manages a separate document with no backing file.
package inifiles

import (
	_ "embed"
	"errors"
	"slices"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

//go:embed inifiles.pas
var source string

// Register installs System.IniFiles as an implicit unit. Under an explicit
// policy, grant System.IniFiles in the executing engine's Capabilities.HostUnits.
func Register(e *dwscript.Engine) error {
	return e.RegisterUnit(dwscript.HostUnit{
		Name: "System.IniFiles", Implicit: true, Source: source,
		Bindings: map[string]any{
			"InitIni":     func(f tIniFile, content string) error { return f.Attach(parse(content), nil) },
			"IniSections": tIniFile.sections,
			"IniKeys":     tIniFile.keys,
			"IniRead":     tIniFile.read,
			"IniWrite":    tIniFile.write,
			"IniDelete":   tIniFile.deleteKey,
			"IniErase":    tIniFile.erase,
			"IniText":     tIniFile.text,
		},
	})
}

type tIniFile struct{ dwscript.Object }

func (f tIniFile) document() (*document, error) {
	v, err := f.State()
	if err != nil {
		return nil, err
	}
	d, ok := v.(*document)
	if !ok {
		return nil, errors.New("invalid INI document")
	}
	return d, nil
}

func (f tIniFile) sections() ([]string, error) {
	d, err := f.document()
	if err != nil {
		return nil, err
	}
	return slices.Clone(d.names), nil
}

func (f tIniFile) keys(section string) ([]string, error) {
	d, err := f.document()
	if err != nil {
		return nil, err
	}
	s, ok := d.get(section)
	if !ok {
		return nil, nil
	}
	return slices.Clone(s.names), nil
}

func (f tIniFile) read(section, name, fallback string) (string, error) {
	d, err := f.document()
	if err != nil {
		return "", err
	}
	if s, ok := d.get(section); ok {
		if v, found := s.get(name); found {
			return v, nil
		}
	}
	return fallback, nil
}

func (f tIniFile) write(section, name, value string) error {
	d, err := f.document()
	if err != nil {
		return err
	}
	d.ensure(section).set(name, value)
	return nil
}

func (f tIniFile) deleteKey(section, name string) error {
	d, err := f.document()
	if err != nil {
		return err
	}
	if s, ok := d.get(section); ok {
		s.remove(name)
	}
	return nil
}

func (f tIniFile) erase(section string) error {
	d, err := f.document()
	if err != nil {
		return err
	}
	d.remove(section)
	return nil
}

func (f tIniFile) text() (string, error) {
	d, err := f.document()
	if err != nil {
		return "", err
	}
	return d.text(), nil
}
