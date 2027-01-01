package codedom

import (
	_ "embed"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/pkg/ident"
)

type example struct{ name, source, want string }
type inputs struct {
	verbose, compact []example
	parse            []string
}

// Independent snapshots of the driver names. In particular, BuildScripts
// contributes Pascal units here even when a .dws file drives execution.
const verboseNames = `array_field.pas assign.plus.pas block.pas call.add.mult.pas
call.mult.add.pas call_nested.pas case_of.pas case_of_else.pas class_decl.pas
cmp.pas const_comment.pas const_record.pas forward.pas if.then.else.pas if.then.pas
if.then_nested.pas in_range.pas procedure.pas property_index_decl.pas repeat.pas
type_section.pas unary.pas while.pas`

const folders = `SimpleScripts ArrayPass AssociativePass HelpersPass InnerClassesPass
InterfacesPass LambdaPass OperatorOverloadPass OverloadsPass PropertyExpressionsPass
GenericsPass SetOfPass Algorithms BuildScripts`

var excluded = []string{
	"SimpleScripts/conditionals_ifndef.pas", "SimpleScripts/include_expr.pas",
	"BuildScripts/Sections.pas", "BuildScripts/UnfinishedDirective.pas",
}

//go:embed testdata/parse.txt
var parseNames string

func inventory(dir fs.FS) (inputs, error) {
	var inv inputs
	unit, err := read(dir, "UCodeDOMTests.pas")
	if err != nil {
		return inv, err
	}
	inv.compact, err = assertions(unit)
	if err != nil {
		return inv, err
	}
	inv.verbose, err = pairs(dir, strings.Fields(verboseNames))
	if err != nil {
		return inv, err
	}
	inv.parse, err = parseFiles(dir, strings.Fields(folders), lines(parseNames))
	return inv, err
}

func read(dir fs.FS, name string) (string, error) {
	b, err := fs.ReadFile(dir, name)
	if err != nil {
		return "", err
	}
	return encoding.DecodeBytes(b)
}

func lines(text string) []string {
	return strings.Split(strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n"), "\n")
}

// ParsePascal replaces CRLF and trims the end of the entire comparison.
// Indentation, spaces before line breaks and isolated CRs are significant.
func verboseText(s string) string {
	return strings.TrimRightFunc(strings.ReplaceAll(s, "\r\n", "\n"), func(r rune) bool { return r <= ' ' })
}

func files(dir fs.FS, folder string, extensions ...string) ([]string, error) {
	entries, err := fs.ReadDir(dir, folder)
	if err != nil {
		return nil, err
	}
	var names []string
	seen := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !ident.Contains(extensions, path.Ext(name)) {
			continue
		}
		key := ident.Normalize(name)
		if other, ok := seen[key]; ok {
			return nil, fmt.Errorf("%s: duplicate files %q and %q", folder, name, other)
		}
		seen[key] = name
		names = append(names, name)
	}
	return names, nil
}

func checkNames(group string, got, want []string) error {
	for i := range min(len(got), len(want)) {
		if got[i] != want[i] {
			return fmt.Errorf("%s driver %d: got %q, want %q", group, i+1, got[i], want[i])
		}
	}
	if len(got) > len(want) {
		return fmt.Errorf("%s: unexpected %q", group, got[len(want)])
	}
	if len(got) < len(want) {
		return fmt.Errorf("%s: missing %q", group, want[len(got)])
	}
	return nil
}

func pairs(dir fs.FS, want []string) ([]example, error) {
	names, err := files(dir, "DOMParser", ".pas", ".txt")
	if err != nil {
		return nil, err
	}
	var sources []string
	for _, name := range names {
		stem := strings.TrimSuffix(name, path.Ext(name))
		for _, ext := range []string{".pas", ".txt"} {
			if !slices.Contains(names, stem+ext) {
				return nil, fmt.Errorf("DOMParser: missing %s%s for %s", stem, ext, name)
			}
		}
		if path.Ext(name) == ".pas" {
			sources = append(sources, name)
		}
	}
	if err := checkNames("DOMParser", sources, want); err != nil {
		return nil, err
	}
	var out []example
	for _, name := range sources {
		stem := strings.TrimSuffix(name, ".pas")
		code, err := read(dir, "DOMParser/"+name)
		if err != nil {
			return nil, err
		}
		text, err := read(dir, "DOMParser/"+stem+".txt")
		if err != nil {
			return nil, err
		}
		out = append(out, example{stem, code, verboseText(text)})
	}
	return out, nil
}

func parseFiles(dir fs.FS, groups, want []string) ([]string, error) {
	var all []string
	for _, group := range groups {
		names, err := files(dir, group, ".pas")
		if err != nil {
			return nil, err
		}
		for _, name := range names {
			all = append(all, group+"/"+name)
		}
	}
	if err := checkNames("ParseWithoutErrors", all, want); err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(name string) bool { return slices.Contains(excluded, name) }), nil
}
