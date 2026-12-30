//go:build filterbrowser

package filtertest

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
)

// Exercise the actual template compiler and page, including any ordinary
// JavaScript between blocks. A failed stage never supplies an empty result.
func checkScripts(t *testing.T, drivers []driver) {
	t.Helper()
	var pages []string
	var ready []driver
	for _, d := range drivers {
		html, err := render(d)
		if err != nil {
			t.Run(d.name, func(t *testing.T) { t.Fatal(d.compare("template", "", err)) })
			continue
		}
		pages = append(pages, html)
		ready = append(ready, d)
	}
	if len(pages) == 0 {
		t.Fatal("no browser scripts compiled")
	}
	got, err := observe(t.Context(), pages, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for i, d := range ready {
		t.Run(d.name, func(t *testing.T) {
			r := got[i]
			var problem error
			if r.Error != "" {
				problem = errors.New(r.Error)
			}
			if err := d.compare("browser", r.Body, problem); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestJSFilterScripts(t *testing.T) {
	var drivers []driver
	for _, d := range inventory(t, "JSFilterScripts", jsNames) {
		if slices.Contains(strings.Fields("two_blocks two_blocks2 type_alias neg_constant exception"), d.name) {
			drivers = append(drivers, d)
		}
	}
	checkScripts(t, drivers)
}

func TestJSBlockOrder(t *testing.T) {
	checkScripts(t, []driver{
		{"separate tags", `<script>function Print(n){document.write(n)}
  <%pas2js var n:=1; Print(n) %></script>+<script>
  <%pas2js n+=2; Print(n) %></script>`, "1+3"},
		{"adjacent", `<script>function Print(n){document.write(n)}
  <%pas2js %><%pas2js Print(2)%><%pas2js%><%pas2js Print(3)%></script>`, "23"},
		{"terminator", `<script>function Print(s){document.write(s.length)}
  <%pas2js Print('</ScRiPt>'); %></script>`, "9"},
		{"host", `<script>function Print(n){document.write(typeof n)}
  function PrintLn(n){document.write('line'+n)}
  <%pas2js Print(3);Print(True);PrintLn(42) %></script>`, "numberbooleanline42"},
	})
}
