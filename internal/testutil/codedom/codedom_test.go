// Package codedom checks Pascal syntax against UCodeDOMTests.pas. None of
// these programs is compiled, executed or counted as an interpreter pass.
package codedom

import (
	"os"
	"strings"
	"testing"
	"testing/fstest"
)

const root = "../../../testdata/fixtures"

func TestCodeDOM(t *testing.T) {
	inv, err := inventory(os.DirFS(root))
	if err != nil {
		t.Fatal(err)
	}
	t.Run("Inventory", func(t *testing.T) {
		if len(inv.verbose) != 23 || len(inv.compact) != 46 || len(inv.parse) != 870 {
			t.Fatalf("got %d verbose, %d compact, %d parse inputs", len(inv.verbose), len(inv.compact), len(inv.parse))
		}
		for _, tc := range []struct{ name, source, want string }{
			{"LiteralString/1", "a := '1';", "Main,1StatementList,2Assignment,3Reference,4Token name <<a>>,3Token :=,3Token UnicodeString Literal <<'1'>>,2Token ;"},
			{"TailComment/3", "a\n\n/* bla\nbla */", "Main,1Reference,2Token name <<a>> [LF],1Comment,2Token comment <</* bla,bla */>> [PL] [LF]"},
		} {
			found := false
			for _, d := range inv.compact {
				if d.name == tc.name {
					found = true
					if d.source != tc.source || d.want != tc.want {
						t.Errorf("%s: wrong Pascal decoding: %+q", tc.name, d)
					}
				}
			}
			if !found {
				t.Errorf("missing compact assertion %s", tc.name)
			}
		}
	})
	runExamples(t, "Verbose", statements(inv.verbose))
	runExamples(t, "Compact", statements(inv.compact))
}

// PLAN 19.3 covers expressions and statements. Declarations follow in 19.4.
func statements(in []example) []example {
	var out []example
	for _, d := range in {
		switch strings.Fields(d.source)[0] {
		case "type", "const", "unit", "procedure", "var":
			continue
		}
		out = append(out, d)
	}
	return out
}

func TestVerboseText(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"  Main \r\n\t next  \n\t\r\n", "  Main \n\t next"},
		{"\r\nMain\n\nline\rthree\u00a0  ", "\nMain\n\nline\rthree\u00a0"},
		{"Main\n   Call  \n      Token (\n", "Main\n   Call  \n      Token ("},
	} {
		if got := verboseText(tc.in); got != tc.want {
			t.Errorf("got %q, want %q", got, tc.want)
		}
	}
}

func TestCodeDOMDrivers(t *testing.T) {
	for _, tc := range []struct{ name, files, problem string }{
		{"partners", "a.pas a.txt", ""},
		{"missing source", "a.txt", "missing"},
		{"missing expectation", "a.pas", "missing"},
		{"wrong case", "a.pas A.txt", "missing"},
		{"duplicate source", "a.pas A.pas a.txt", "duplicate"},
		{"duplicate expectation", "a.pas a.txt A.TXT", "duplicate"},
		{"both dropped", "", "a.pas"},
		{"swapped", "b.pas b.txt", "a.pas"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fstest.MapFS{"DOMParser": {Mode: os.ModeDir}}
			for _, name := range strings.Fields(tc.files) {
				dir["DOMParser/"+name] = &fstest.MapFile{Data: []byte("\xef\xbb\xbfMain\r\n")}
			}
			got, err := pairs(dir, []string{"a.pas"})
			if tc.problem != "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) {
					t.Fatalf("got %v, want %q", err, tc.problem)
				}
			} else if err != nil || len(got) != 1 || got[0].name != "a" || got[0].source != "Main\r\n" || got[0].want != "Main" {
				t.Fatalf("pair: got %+q, %v", got, err)
			}
		})
	}
}

func TestCodeDOMRejectsDrift(t *testing.T) {
	b, err := os.ReadFile(root + "/UCodeDOMTests.pas")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, from, to string }{
		{"wrong folder", "'ArrayPass'", "'SimpleScripts'"},
		{"different exclusion", "'include_expr.pas'", "'unknown.pas'"},
		{"disabled exclusion", "if StrEndsWith(FTests[i], 'Sections.pas')", "// if StrEndsWith(FTests[i], 'Sections.pas')"},
		{"changed iteration", "downto 0", "downto 1"},
		{"commented folder", "CollectFiles(basePath+'SetOfPass'", "// CollectFiles(basePath+'SetOfPass'"},
		{"added exclusion", "if StrEndsWith(FTests[i], 'Sections.pas')", "if StrEndsWith(FTests[i], 'extra.pas') then FTests.Delete(i);\n      if StrEndsWith(FTests[i], 'Sections.pas')"},
		{"changed suffix", "'*.pas'", "'*.dws'"},
		{"removed assertion", "ToOutline('a(1.0)')", "Other('a(1.0)')"},
		{"renamed case", "TCodeDOMTests.ArrayTypes;", "TCodeDOMTests.Different;"},
		{"duplicate case", "TCodeDOMTests.ArrayTypes;", "TCodeDOMTests.ArrayIndex;"},
		{"same count swap", "ToOutline('a(1.0)')", "ToOutline('a(1.5)')"},
		{"duplicate source", "ToOutline('a(1.0)')", "ToOutline('var a := 1;')"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			unit := strings.Replace(string(b), tc.from, tc.to, 1)
			if unit == string(b) {
				t.Fatalf("control not found: %q", tc.from)
			}
			if _, err := assertions(unit); err == nil {
				t.Errorf("accepted %s", tc.name)
			}
		})
	}
}

func TestCodeDOMParseInventory(t *testing.T) {
	for _, tc := range []struct{ name, files, problem string }{
		{"unit", "Unit.pas other.dws Unit.txt", ""},
		{"omission", "other.dws", "Unit.pas"},
		{"substitution", "Other.pas", "Unit.pas"},
		{"duplicate", "Unit.pas UNIT.pas", "duplicate"},
		{"extra", "Unit.pas new.pas", "new.pas"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := fstest.MapFS{}
			for _, name := range strings.Fields(tc.files) {
				dir["BuildScripts/"+name] = &fstest.MapFile{}
			}
			got, err := parseFiles(dir, []string{"BuildScripts"}, []string{"BuildScripts/Unit.pas"})
			if tc.problem != "" {
				if err == nil || !strings.Contains(err.Error(), tc.problem) {
					t.Fatalf("got %v, want %q", err, tc.problem)
				}
			} else if err != nil || len(got) != 1 || got[0] != "BuildScripts/Unit.pas" {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}
