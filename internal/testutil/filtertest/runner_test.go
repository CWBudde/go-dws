// Package filtertest checks upstream template drivers separately from the
// interpreter's .pas inventory. Only these trusted local inputs are executed.
package filtertest

import (
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type driver struct {
	name, source, want string
}

func discover(dir fs.FS, suite string) ([]driver, error) {
	entries, err := fs.ReadDir(dir, ".")
	if err != nil {
		return nil, err
	}
	seen, err := indexFiles(entries, suite)
	if err != nil {
		return nil, err
	}

	eol := "\n"
	if suite == "HTMLFilterScripts" {
		eol = "\r\n"
	}
	var cases []driver
	for _, entry := range entries {
		name := entry.Name()
		ext := path.Ext(name)
		stem := strings.TrimSuffix(name, ext)
		if ident.Equal(ext, ".txt") {
			if seen[ident.Normalize(stem+".dws")] != stem+".dws" {
				return nil, fmt.Errorf("%s: missing driver for %s", suite, name)
			}
			continue
		}
		if !ident.Equal(ext, ".dws") {
			continue
		}
		if seen[ident.Normalize(stem+".txt")] != stem+".txt" {
			return nil, fmt.Errorf("%s: missing expectation for %s", suite, name)
		}
		source, err := readLines(dir, name, "\r\n")
		if err != nil {
			return nil, err
		}
		want, err := readLines(dir, stem+".txt", eol)
		if err != nil {
			return nil, err
		}
		cases = append(cases, driver{stem, source, want})
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("%s: no drivers", suite)
	}
	return cases, nil
}

// Like TStringList.LoadFromFile followed by .Text, terminate every line
// including an unterminated last one, without manufacturing an empty line.
func readLines(dir fs.FS, name, eol string) (string, error) {
	b, err := fs.ReadFile(dir, name)
	if err != nil {
		return "", err
	}
	s, err := encoding.DecodeBytes(b)
	if err != nil {
		return "", fmt.Errorf("%s: decode: %w", name, err)
	}
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
	if s != "" && !strings.HasSuffix(s, "\n") {
		s += "\n"
	}
	return strings.ReplaceAll(s, "\n", eol), nil
}

func (d driver) compare(stage, got string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %s: %w", d.name, stage, err)
	}
	if got == d.want {
		return nil
	}
	i := 0
	for i < len(got) && i < len(d.want) && got[i] == d.want[i] {
		i++
	}
	for i > 0 && i < len(got) && !utf8.RuneStart(got[i]) {
		i--
	}
	prefix := got[:i]
	line := strings.Count(prefix, "\n") + 1
	column := utf8.RuneCountInString(prefix[strings.LastIndexByte(prefix, '\n')+1:]) + 1
	excerpt := func(s string) string { return s[max(0, i-35):min(len(s), i+65)] }
	return fmt.Errorf("%s: %s differs at line %d, column %d\nwant %q\n got %q", d.name, stage, line, column, excerpt(d.want), excerpt(got))
}

func indexFiles(entries []fs.DirEntry, suite string) (map[string]string, error) {
	seen := make(map[string]string)
	for _, entry := range entries {
		name := entry.Name()
		ext := path.Ext(name)
		if !ident.Equal(ext, ".dws") && !ident.Equal(ext, ".txt") {
			continue
		}
		key := ident.Normalize(name)
		if first, ok := seen[key]; ok {
			return nil, fmt.Errorf("%s: duplicate %s and %s", suite, first, name)
		}
		if !entry.Type().IsRegular() || ext == name {
			return nil, fmt.Errorf("%s: invalid fixture %s", suite, name)
		}
		seen[key] = name
	}
	return seen, nil
}
