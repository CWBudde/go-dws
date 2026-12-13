package dwscript

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDWScriptCompatibility(t *testing.T) {
	dir := t.TempDir()
	const body = "type TProc = procedure; procedure Take(lazy action: TProc); begin action(); end;"
	const lambda = "var f: procedure; f := lambda begin PrintLn('ok') end;"
	for name, source := range map[string]string{
		"Callbacks": "unit Callbacks; interface implementation " + body + " end.",
		"Lambdas":   "unit Lambdas; interface implementation initialization " + lambda + " end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".dws"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, strict := range []bool{false, true} {
		engine, err := New(WithUnitSearchPaths(dir), WithDWScriptCompatibility(strict))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct{ source, message string }{
			{body, "Lazy parameter cannot be a function pointer"},
			{"uses Callbacks;", "Lazy parameter cannot be a function pointer"},
			{lambda, "End of block expected"},
			{"uses Lambdas;", "parse errors in unit 'Lambdas'"},
		} {
			_, err := engine.Compile(tc.source)
			if (!strict && err != nil) || (strict && (err == nil || !strings.Contains(err.Error(), tc.message))) {
				t.Errorf("strict=%t, %s: %v", strict, tc.source, err)
			}
		}
		if _, err := engine.Parse(lambda); (err != nil) != strict {
			t.Errorf("Parse strict=%t: %v", strict, err)
		}
	}
}
