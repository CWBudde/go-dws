package printer_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/printer"
)

func TestJSONQueryFormat(t *testing.T) {
	for _, opts := range []printer.Options{printer.DetailedOptions(), printer.CompactOptions(), printer.UpstreamOptions()} {
		for _, enabled := range []bool{false, true} {
			opts.JSONQueries = enabled
			for _, source := range []string{
				"var from:=1; var x:=from+2;",
				"var data = JSON.NewArray; var x := data;",
				"var q = from data;",
				"var q := FrOm data WhEre Key>2 GrOuP By Tag ORDER BY Id DeSc, Name ASC SeLeCt Id, Name InTo @collect;",
				"var q:=from data { rows } where ID=3;",
			} {
				got, err := printer.FormatSource(source, opts)
				if !enabled && strings.HasPrefix(source, "var q") {
					if err == nil {
						t.Errorf("%v: query accepted without extension: %s", opts.Style, got)
					}
					continue
				}
				if err != nil {
					t.Errorf("%v queries=%t: %q: %v", opts.Style, enabled, source, err)
					continue
				}
				again, err := printer.FormatSource(got, opts)
				if err != nil || again != got {
					t.Errorf("%v queries=%t: %q -> %q (%v)", opts.Style, enabled, got, again, err)
				}
			}
		}
	}
}
