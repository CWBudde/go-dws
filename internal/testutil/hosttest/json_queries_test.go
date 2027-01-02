package hosttest

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/ast"
	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/printer"
)

func runJSONQuery(d driver) result {
	e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil), dwscript.WithJSONQueries(true),
		dwscript.WithCapabilities(dwscript.Capabilities{}))
	if err != nil {
		return result{d.name, unavailable, err.Error()}
	}
	return execute(d, e)
}

func TestJSONQueryDrivers(t *testing.T) {
	for _, name := range []string{"base", "where", "order", "group", "select", "into"} {
		t.Run(name, func(t *testing.T) {
			d := fixture(t, "LinqJSON/"+name)
			if got := runJSONQuery(d); got.state != matched {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestJSONQuerySyntax(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithJSONQueries(enabled), dwscript.WithCapabilities(dwscript.Capabilities{}))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range allDrivers(t) {
			if !strings.HasPrefix(d.name, "LinqJSON/") {
				continue
			}
			tree, parseErr := e.Parse(d.source)
			checkQueryFormatting(t, d, enabled)
			if (parseErr == nil) != enabled {
				t.Errorf("%s: queries=%t, parse error: %v", d.name, enabled, parseErr)
			}
			if !enabled || parseErr != nil {
				continue
			}
			count := 0
			ast.Inspect(tree, func(node ast.Node) bool {
				if _, ok := node.(*ast.JSONQueryExpression); ok {
					count++
				}
				return true
			})
			if count != 1 {
				t.Errorf("%s: visited %d queries", d.name, count)
			}
		}
	}
}

func checkQueryFormatting(t *testing.T, d driver, enabled bool) {
	t.Helper()
	for _, opts := range []printer.Options{printer.DetailedOptions(), printer.CompactOptions(), printer.MultilineOptions(), printer.UpstreamOptions()} {
		opts.JSONQueries = enabled
		formatted, err := printer.FormatSource(d.source, opts)
		if !enabled {
			if err == nil {
				t.Errorf("%s: %s accepted query without extension", d.name, opts.Style)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %s: %v", d.name, opts.Style, err)
			continue
		}
		if again, err := printer.FormatSource(formatted, opts); err != nil || again != formatted {
			t.Errorf("%s: %s unstable (%v): %q -> %q", d.name, opts.Style, err, formatted, again)
		}
	}
}

func TestJSONQueryExtraDiagnostic(t *testing.T) {
	d := fixture(t, "LinqJSON/base")
	d.source = "{$HINT 'extra'}\n" + d.source
	if r := runJSONQuery(d); r.state != mismatch || !strings.Contains(r.detail, "extra") {
		t.Fatalf("unexpected compiler diagnostic should fail the comparison: %+v", r)
	}
}

func TestJSONQueryConnectorCompatibility(t *testing.T) {
	checks := ordinaryControls(t, controlGroup{"JSONConnectorPass", 82}, controlGroup{"JSONConnectorFail", 9})
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%t", enabled), func(t *testing.T) {
			// Only global_var uses shared state. Leave host files, units and calls disabled.
			for _, c := range checks {
				t.Run(c.name, func(t *testing.T) {
					e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithOutput(nil), dwscript.WithJSONQueries(enabled),
						dwscript.WithCapabilities(dwscript.Capabilities{SharedState: c.name == "JSONConnectorPass/global_var"}))
					if err != nil {
						t.Fatal(err)
					}
					c.check(t, e)
				})
			}
		})
	}
}

func TestJSONQueryDatabaseExcluded(t *testing.T) {
	dir := os.DirFS(root)
	files, err := fs.Glob(dir, "Linq/*.pas")
	if err != nil || len(files) != 7 {
		t.Fatalf("database inventory: %v, %v", files, err)
	}
	for _, enabled := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithDWScriptCompatibility(true), dwscript.WithJSONQueries(enabled), dwscript.WithCapabilities(dwscript.Capabilities{}))
		if err != nil {
			t.Fatal(err)
		}
		for _, file := range files {
			src, err := read(dir, file)
			if err != nil {
				t.Fatal(err)
			}
			if p, err := e.Compile(src); err == nil || p != nil {
				t.Errorf("%s unexpectedly compiled with queries=%t", file, enabled)
			}
		}
	}
}
