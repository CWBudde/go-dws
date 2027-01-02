package dwscript_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func queryEngine(t *testing.T, enabled bool) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(
		dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{}), dwscript.WithJSONQueries(enabled),
	)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func checkQuery(t *testing.T, e *dwscript.Engine, src, want string) {
	t.Helper()
	program, err := e.Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 2; i++ {
		out, err := e.Run(program)
		if err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
		if !out.Success || out.Output != want {
			t.Fatalf("run %d: got %q, want %q", i, out.Output, want)
		}
	}
}

func TestJSONQueryFrom(t *testing.T) {
	const source = `var rows := JSON.Parse('[{"item":{"id":1}},{"item":null}]');
var copy := FrOm rows;
copy[0].item.id := 99;
PrintLn(JSON.Stringify(copy));
PrintLn(JSON.Stringify(rows));`
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprintf("enabled=%t", enabled), func(t *testing.T) {
			e := queryEngine(t, enabled)
			checkQuery(t, e, `var from:=1; var where:=2; var group:=3; var order:=4; var by:=5;
var select:=6; var into:=7; var desc:=8; var asc:=9;
PrintLn(from+where+group+order+by+select+into+desc+asc);`, "45\n")
			checkQuery(t, e, `function From(i: Integer): Integer; begin Result:=i end; PrintLn(From(123));`, "123\n")
			if !enabled {
				if _, err := e.Compile(source); err == nil {
					t.Fatal("query compiled without extension")
				}
				return
			}
			checkQuery(t, e, `type Data = JSONVariant; var items:Data:=JSON.Parse('[1]'); var q:=from items; PrintLn(JSON.Stringify(q));`, "[1]\n")
			checkQuery(t, e, `procedure P(JSONVariant:JSONVariant); begin var q:=from JSONVariant; PrintLn(q[0]); end; P(JSON.Parse('[42]'));`, "42\n")
			checkQuery(t, e, source, `[{"item":{"id":99}},{"item":null}]
[{"item":{"id":1}},{"item":null}]
`)
			checkQuery(t, e, `var where:=JSON.Parse('{"from":[24]}'); var q:=from where; PrintLn(q.from[0]);`, "24\n")
		})
	}
}

func checkQueryError(t *testing.T, e *dwscript.Engine, src string, line, column int, message string) {
	t.Helper()
	_, err := e.Compile(src)
	var ce *dwscript.CompileError
	if !errors.As(err, &ce) || len(ce.Errors) != 1 {
		t.Fatalf("want one diagnostic, got %v", err)
	}
	d := ce.Errors[0]
	if d.Line != line || d.Column != column || !strings.Contains(d.Message, message) {
		t.Fatalf("want %q at %d:%d, got %v", message, line, column, err)
	}
}

func TestJSONQuerySourceErrors(t *testing.T) {
	e := queryEngine(t, true)
	for _, tc := range []struct {
		name, expr, message string
		col                 int
	}{
		{"unknown", "from Absent", `Unknown name "Absent"`, 15},
		{"missing", "from", "source", 14},
		{"not JSON", "from number", "JSONVariant", 15},
		{"type name", "from JSONVariant", "JSONVariant", 15},
		{"missing before where", "from where Value > 0", "source", 15},
		{"missing before order", "from order by ID", "source", 15},
		{"missing where operand", "from rows where ID = order by ID", "expected", 31},
		{"order by", "from rows order ID", "by", 26},
		{"empty predicate", "from rows where", "expected", 25},
		{"empty group", "from rows group by", "expected", 28},
		{"empty select", "from rows select", "expected", 26},
		{"empty into", "from rows into", "expected", 24},
		{"wrong order", "from rows select ID where ID = 0", "clause", 30},
		{"not SQL", "from rows join x on y", "clause", 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkQueryError(t, e, "var rows := JSON.NewArray; var number := 1;\nvar q := "+tc.expr+";", 2, tc.col, tc.message)
		})
	}
}

func TestJSONQueryUnit(t *testing.T) {
	const src = `unit QueryRows;
interface
function Records: JSONVariant;
implementation
function Records: JSONVariant;
begin
 var rows:=JSON.Parse('[{"i":21}]');
 Result:=from rows;
end;
end.`
	for _, enabled := range []bool{false, true} {
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithJSONQueries(enabled), dwscript.WithCapabilities(dwscript.Capabilities{HostUnits: []string{"QueryRows"}}))
		if err != nil {
			t.Fatal(err)
		}
		err = e.RegisterUnit(dwscript.HostUnit{Name: "QueryRows", Source: src})
		if !enabled {
			if err == nil {
				t.Fatal("query in a unit accepted without the extension")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		checkQuery(t, e, "uses QueryRows; PrintLn(JSON.Stringify(Records()));", "[{\"i\":21}]\n")
	}
}

func TestJSONQueryRequiresChecking(t *testing.T) {
	if _, err := dwscript.New(dwscript.WithJSONQueries(true), dwscript.WithTypeCheck(false)); err == nil || !strings.Contains(err.Error(), "type checking") {
		t.Fatalf("expected type checking requirement, got %v", err)
	}
	if _, err := dwscript.New(dwscript.WithTypeCheck(false)); err != nil {
		t.Fatal(err)
	}
}
