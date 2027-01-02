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

func TestJSONQueryFilterAndOrder(t *testing.T) {
	e := queryEngine(t, true)
	const src = `var calls:=0;
function Source: JSONVariant;
begin
   Inc(calls);
   Result:=JSON.Parse('[{"V":1,"ID":"a"},{"V":2,"ID":"b"},{"V":0,"ID":"c"},{"V":1,"ID":"d"}]');
end;
var V:=99;
var minimum:=0;
var q:=from Source() where V > minimum order by V DeSc;
PrintLn(JSON.Stringify(q));
PrintLn(calls);
PrintLn(V);`
	checkQuery(t, e, src, `[{"V":2,"ID":"b"},{"V":1,"ID":"a"},{"V":1,"ID":"d"}]
1
99
`)
	const data = `var rows:=JSON.Parse('[{"V":2},{"V":null},{},{"V":0},{"V":-1},{"v":1}]');
var q:=from rows `
	for _, tc := range []struct{ clause, want string }{
		{"where V = Null", `[{"V":null}]`},
		{"where V = Unassigned", `[{},{"v":1}]`},
		{"where V = 0", `[{"V":0}]`},
		{"where V > 0", `[{"V":2}]`},
		{"where 0 < V", `[{"V":2}]`},
		{"where (V >= 0) and (V <> 2)", `[{"V":0}]`},
		{"where (V < 0) or (V = Null)", `[{"V":null},{"V":-1}]`},
		{"where V <= -1", `[{"V":-1}]`},
		{"where V > 0 and V < 3", `[{"V":2}]`},
		{"where V > 2 order by V", `[]`},
		{"order by V", `[{},{"v":1},{"V":null},{"V":-1},{"V":0},{"V":2}]`},
		{"order by V DESC", `[{},{"v":1},{"V":2},{"V":0},{"V":-1},{"V":null}]`},
	} {
		t.Run(tc.clause, func(t *testing.T) {
			checkQuery(t, e, data+tc.clause+"; PrintLn(JSON.Stringify(q));", tc.want+"\n")
		})
	}
}

func TestJSONQueryOrderKeys(t *testing.T) {
	e := queryEngine(t, true)
	for _, tc := range []struct{ name, rows, clause, want string }{
		{"empty", "[]", "where V > 0 order by V desc", "[]"},
		{"two keys", `[{"V":2,"ID":"a"},{"V":1,"ID":"a"},{"V":1,"ID":"b"}]`,
			"order by V asc, ID desc", `[{"V":1,"ID":"b"},{"V":1,"ID":"a"},{"V":2,"ID":"a"}]`},
		{"missing and complex", `[{"V":"b"},2,{"V":[]},{"V":"a"},{}]`,
			"order by V", `[2,{"V":[]},{},{"V":"a"},{"V":"b"}]`},
		{"integers and floats", `[{"V":9007199254740993},{"V":1.5},{"V":9007199254740992},{"V":-2}]`,
			"order by V", `[{"V":-2},{"V":1.5},{"V":9007199254740992},{"V":9007199254740993}]`},
		{"exact mixed keys", `[{"V":9007199254740993},{"V":9007199254740992.0,"ID":1},{"V":9007199254740992,"ID":2}]`,
			"order by V", `[{"V":9007199254740992,"ID":1},{"V":9007199254740992,"ID":2},{"V":9007199254740993}]`},
		{"field comparison", `[{"A":1,"B":"01"},{"A":3,"B":2}]`,
			"where A = B", `[{"A":1,"B":"01"}]`},
		{"boolean comparison", `[{"Active":false},{"Active":true},{"Active":null},{}]`,
			"where Active > False", `[{"Active":true}]`},
		{"mixed", `[{"V":"2"},{"V":3},{"V":"10"},{"V":false},{"V":null},{"V":true}]`,
			"order by V", `[{"V":null},{"V":false},{"V":true},{"V":3},{"V":"10"},{"V":"2"}]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "var rows:=JSON.Parse('" + tc.rows + "'); var before:=JSON.Stringify(rows); var q:=from rows " + tc.clause +
				"; PrintLn(JSON.Stringify(q)); PrintLn(JSON.Stringify(rows)=before);"
			checkQuery(t, e, src, tc.want+"\nTrue\n")
		})
	}
}

func TestJSONQueryPredicateScope(t *testing.T) {
	e := queryEngine(t, true)
	const init = `var rows:=JSON.Parse('[{"Item":1}]');
var q:=from rows where `
	checkQueryError(t, e, init+"Item;", 2, 24, "Comparison expected")
	checkQueryError(t, e, init+"Item = 1;\nPrintLn(Item);", 3, 9, `Unknown name "Item"`)
	checkQuery(t, e, init+"Item = 1;\nPrintLn(q[0].Item);", "1\n")
	checkQuery(t, e, `var calls:=0;
function Bound: Integer;
begin
   Inc(calls);
   if calls=2 then raise Exception.Create('stop');
   Result:=0;
end;
var rows:=JSON.Parse('[{"Item":1},{"Item":2},{"Item":3}]');
try
   var q:=from rows where Item > Bound();
   PrintLn(JSON.Stringify(q));
except
   on E:Exception do PrintLn(E.Message)
end;
PrintLn(calls);`, "stop\n2\n")
}

func TestJSONQueryFilterSnapshot(t *testing.T) {
	e := queryEngine(t, true)
	checkQuery(t, e, `var rows:=JSON.Parse('[{"V":1},{"V":2}]');
function Minimum:Integer;
begin
   rows[1].V:=0;
   Result:=0;
end;
var q:=from rows where V > Minimum() order by V desc;
PrintLn(JSON.Stringify(q));
PrintLn(JSON.Stringify(rows));`, "[{\"V\":2},{\"V\":1}]\n[{\"V\":1},{\"V\":0}]\n")
	checkQuery(t, e, `var rows:=JSON.Parse('{"b":{"V":2},"a":{"V":1}}');
var q:=from rows where V>0; PrintLn(JSON.Stringify(q));`, "[{\"V\":2},{\"V\":1}]\n")
}

func TestJSONQueryNonfatalDirective(t *testing.T) {
	e := queryEngine(t, true)
	const src = `{$HINT 'active'}
var rows:=JSON.Parse('[{"V":2}]');
var q:=from rows where V>0;
PrintLn(JSON.Stringify(q));`
	checkQuery(t, e, strings.Replace(src, "{$HINT 'active'}", "", 1), "[{\"V\":2}]\n")
	checkQuery(t, e, src, "[{\"V\":2}]\n")
}

func TestJSONQueryGroupAndProject(t *testing.T) {
	e := queryEngine(t, true)
	for _, tc := range []struct{ name, rows, clause, want string }{
		{"duplicate rows", `[{"K":1,"ID":"a"},{"K":1,"ID":"a"},{"K":0,"ID":"b"}]`,
			"group by K order by ID desc select ID",
			`{"K":{"0":[{"ID":"b"}],"1":[{"ID":"a"},{"ID":"a"}]}}`},
		{"typed group keys", `[{"K":1,"ID":3},{"K":"1","ID":2},{"K":true,"ID":1},{"K":false},{"K":null,"ID":0},{"K":1.5,"ID":4},{"K":"","ID":5}]`,
			"group by K select id",
			`{"K":{"1":[{"ID":3},{"ID":2}],"true":[{"ID":1}],"false":[{}],"null":[{"ID":0}],"1.5":[{"ID":4}],"":[{"ID":5}]}}`},
		{"missing and complex keys", `[{"K":[],"ID":1},{"K":"a","ID":2},{"ID":3},{"K":{}},4,null,["v"]]`,
			"group by K select ID", `{"GROUP_FAIL":[{"ID":1},{"ID":3},{},4,null,["v"]],"K":{"a":[{"ID":2}]}}`},
		{"nested groups", `[{"A":"x","B":2,"ID":3},{"A":"x","B":1,"ID":2},{"A":"x","ID":1},{"B":2,"ID":0}]`,
			"group by A, B order by ID desc select ID",
			`{"A":{"x":{"B":{"2":[{"ID":3}],"1":[{"ID":2}]},"GROUP_FAIL":[{"ID":1}]}},"GROUP_FAIL":[{"ID":0}]}`},
		{"key case", `[{"k":true,"ID":1},{"K":false,"id":2}]`,
			"group by K select ID", `{"GROUP_FAIL":[{"ID":1}],"K":{"false":[{"id":2}]}}`},
		{"projection order", `[{"Label":"x","ID":1,"extra":2,"id":3},{"Label":"y"},{},false]`,
			"select ID, label, id", `[{"Label":"x","ID":1,"id":3},{"Label":"y"},{},false]`},
		{"filtered away", `[{"K":1}]`, "where K < 0 group by K select ID", "{}"},
		{"empty group", "[]", "group by K", "{}"},
		{"empty projection", "[]", "select K", "[]"},
		{"marker as key", `[{"GROUP_FAIL":3}]`, "group by GROUP_FAIL", `{"GROUP_FAIL":{"3":[{"GROUP_FAIL":3}]}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "var rows:=JSON.Parse('" + tc.rows + "'); var q:=from rows " + tc.clause +
				"; PrintLn(JSON.Stringify(q)); PrintLn(JSON.Stringify(rows));"
			checkQuery(t, e, src, tc.want+"\n"+tc.rows+"\n")
		})
	}
}

func TestJSONQueryProjectionOwnership(t *testing.T) {
	e := queryEngine(t, true)
	checkQuery(t, e, `var rows:=JSON.Parse('[{"K":"x","Info":{"ID":1}},{"K":"x","Info":{"ID":1}}]');
var q:=from rows group by K select Info;
q.K.x[0].Info.ID:=100;
PrintLn(JSON.Stringify(q));
PrintLn(JSON.Stringify(rows));`, `{"K":{"x":[{"Info":{"ID":100}},{"Info":{"ID":1}}]}}
[{"K":"x","Info":{"ID":1}},{"K":"x","Info":{"ID":1}}]
`)
}

func TestJSONQueryGroupCollision(t *testing.T) {
	e := queryEngine(t, true)
	for _, rows := range []string{`[{},{"GROUP_FAIL":"x"}]`, `[{"GROUP_FAIL":"x"},{}]`} {
		p, err := e.Compile("var rows:=JSON.Parse('" + rows + "');\nvar q:=from rows group by GROUP_FAIL;")
		if err != nil {
			t.Fatal(err)
		}
		for range 2 {
			_, err = e.Run(p)
			if err == nil || !strings.Contains(err.Error(), "GROUP_FAIL") || !strings.Contains(err.Error(), "line: 2, column: 27") {
				t.Fatalf("group collision: %v", err)
			}
		}
	}
}

func TestJSONQueryInto(t *testing.T) {
	e := queryEngine(t, true)
	const decl = `var calls:=0;
function Collect(items: JSONVariant): array of Integer;
begin
   Inc(calls);
   for var i:=0 to items.High() do
      Result.Add(JSON.Stringify(items[i].Value).ToInteger);
end;
var rows:=JSON.Parse('[{"Value":0},{"Value":1},{"Value":2}]');
`
	const show = `PrintLn(Length(ids));
for var n in ids do PrintLn(n);
PrintLn(calls);`
	checkQuery(t, e, decl+`var ids: array of Integer:=Collect(rows);
`+show, "3\n0\n1\n2\n1\n")
	checkQuery(t, e, decl+`var ids: array of Integer:=from rows where Value > 0 order by Value desc into @Collect;
`+show, "2\n2\n1\n1\n")
	checkQuery(t, e, decl+`var ids:=from rows where Value > 5 into @Collect;
`+show, "0\n1\n")
	checkQueryError(t, e, decl+"var ids:=from rows into @Collect;\nids.Add('wrong');", 10, 9, `"Integer" expected`)
	checkQuery(t, e, `type Data=JSONVariant;
function Describe(const items:Data):String;
begin Result:=JSON.Stringify(items); end;
var rows:=JSON.Parse('[{"K":"x","V":5}]');
var text:=from rows group by K select V into @Describe;
PrintLn(text);`, "{\"K\":{\"x\":[{\"V\":5}]}}\n")
}

func TestJSONQueryIntoInvalidSignatures(t *testing.T) {
	e := queryEngine(t, true)
	for _, tc := range []struct{ name, decl string }{
		{"no args", "function Wrong:Integer; begin Result:=0; end;"},
		{"extra args", "function Wrong(a,b:JSONVariant):Integer; begin Result:=0; end;"},
		{"optional extra", "function Wrong(a:JSONVariant; b:Integer=0):Integer; begin Result:=b; end;"},
		{"integer", "function Wrong(a:Integer):Integer; begin Result:=a; end;"},
		{"variant", "function Wrong(a:Variant):Integer; begin Result:=0; end;"},
		{"procedure", "procedure Wrong(a:JSONVariant); begin PrintLn(a); end;"},
		{"var", "function Wrong(var a:JSONVariant):Integer; begin Result:=0; end;"},
		{"lazy", "function Wrong(lazy a:JSONVariant):Integer; begin Result:=0; end;"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkQueryError(t, e, tc.decl+"\nvar rows:=JSON.NewArray;\nvar q:=from rows into @Wrong;", 3, 23, "one JSONVariant parameter")
		})
	}
	checkQueryError(t, e, "var rows:=JSON.NewArray;\nvar q:=from rows into @Missing;", 2, 23, `Unknown name "Missing"`)
	checkQueryError(t, e, "var rows:=JSON.NewArray;\nvar q:=from rows into Collect;", 2, 23, "Function reference expected")
}

func TestJSONQueryIntoExceptions(t *testing.T) {
	e := queryEngine(t, true)
	checkQuery(t, e, `var calls:=0;
function Fail(data:JSONVariant):Integer;
begin
   Inc(calls);
   Result:=0;
   raise Exception.Create('callback failed');
end;
function Broken: JSONVariant;
begin
   Result:=JSON.NewArray;
   raise Exception.Create('source failed');
end;
var rows:=JSON.NewArray;
try
   var first:=from rows into @Fail;
   PrintLn('unreachable');
except
   on E:Exception do PrintLn(E.Message)
end;
try
   var second:=from Broken() into @Fail;
   PrintLn('unreachable');
except
   on E:Exception do PrintLn(E.Message)
end;
PrintLn(calls);`, "callback failed\nsource failed\n1\n")
}

func TestJSONQueryIntoBinding(t *testing.T) {
	e := queryEngine(t, true)
	checkQuery(t, e, `function Process(i: Integer):Integer; overload; begin Result:=-1; end;
function Process(items: JSONVariant):Integer; overload; begin Result:=items.High()+1; end;
var rows:=JSON.Parse('[1,2]');
var n:=from rows into @Process;
PrintLn(n);`, "2\n")
	checkQuery(t, e, `type Receiver=class
   Addend: Integer;
   function Process(items:JSONVariant):Integer;
   begin Result:=items.High()+Addend; end;
end;
var obj:=new Receiver;
obj.Addend:=23;
var rows:=JSON.Parse('[1,2]');
var n:=from rows into @obj.Process;
PrintLn(n);`, "24\n")
	checkQuery(t, e, `type TProcess=function(items:JSONVariant):Integer;
function Process(items:JSONVariant):Integer; begin Result:=items.High(); end;
var fn:TProcess:=@Process;
var rows:=JSON.Parse('[0,1,2]');
var n:=from rows into @fn;
PrintLn(n);`, "2\n")
}

func TestJSONQueryIntoMethodOverloads(t *testing.T) {
	e := queryEngine(t, true)
	const jsonMethod = `function Process(items:JSONVariant):Integer; overload; begin Result:=items.High(); end;`
	const intMethod = `function Process(n:Integer):Integer; overload; begin Result:=-1; end;`
	for _, tc := range []struct{ name, decl string }{
		{"JSON first", jsonMethod + intMethod},
		{"JSON last", intMethod + jsonMethod},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkQuery(t, e, "type Receiver=class "+tc.decl+`end;
var obj:=new Receiver;
var rows:=JSON.Parse('[0,1,2]');
var q:=from rows into @obj.Process;
PrintLn(q);
PrintLn(obj.Process(42));`, "2\n-1\n")
		})
	}
}

func TestJSONQueryIntoNil(t *testing.T) {
	checkQuery(t, queryEngine(t, true), `type Handler=function(items:JSONVariant):Integer;
var fn:Handler;
var rows:=JSON.NewArray;
try
var q:=from rows into @fn;
except
   on E:Exception do PrintLn(E.Message)
end;`, "Function pointer is nil [line: 5, column: 23]\n")
}

func TestJSONQueryIntoEnginePolicy(t *testing.T) {
	engine := func(queries, grant bool, result int64, calls *int) *dwscript.Engine {
		t.Helper()
		var caps dwscript.Capabilities
		if grant {
			caps.HostCalls = []string{"ReadValue"}
		}
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithJSONQueries(queries), dwscript.WithCapabilities(caps))
		if err != nil {
			t.Fatal(err)
		}
		if err := e.RegisterFunction("ReadValue", func() int64 { (*calls)++; return result }); err != nil {
			t.Fatal(err)
		}
		return e
	}
	var compilerCalls, runnerCalls, deniedCalls int
	compiler := engine(true, true, 20, &compilerCalls)
	p, err := compiler.Compile(`function Process(data:JSONVariant):Integer;
begin Result:=ReadValue()+Integer(data.High()); end;
var rows:=JSON.Parse('[0,1]');
var q:=from rows into @Process;
PrintLn(q);`)
	if err != nil {
		t.Fatal(err)
	}
	runner := engine(false, true, 40, &runnerCalls)
	denied := engine(false, false, 99, &deniedCalls)
	for range 2 {
		out, err := runner.Run(p)
		if err != nil || !out.Success || out.Output != "41\n" {
			t.Fatalf("allowed: %+v, %v", out, err)
		}
		if _, err := denied.Run(p); err == nil || !strings.Contains(err.Error(), "ReadValue") {
			t.Fatalf("want denied ReadValue, got %v", err)
		}
	}
	if compilerCalls != 0 || deniedCalls != 0 || runnerCalls != 2 {
		t.Fatalf("calls: compiler %d, denied %d, runner %d", compilerCalls, deniedCalls, runnerCalls)
	}
}

func TestJSONQueryLoopNames(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		e := queryEngine(t, enabled)
		for _, tc := range []struct{ name, script, want string }{
			{"to", "var from:=5; for var i:=1 to from step 2 do PrintLn(i);", "1\n3\n5\n"},
			{"downto", "var from:=0; for var i:=5 downto 1+from step (2) do PrintLn(i);", "5\n3\n1\n"},
			{"in", "var from:=[1,2,3,4]; for var i in from step 2 do PrintLn(i);", "1\n3\n"},
			{"named stride", "var from:=5; var where:=2; for var i:=1 to from step where do PrintLn(i);", "1\n3\n5\n"},
		} {
			t.Run(fmt.Sprintf("%s/enabled=%t", tc.name, enabled), func(t *testing.T) { checkQuery(t, e, tc.script, tc.want) })
		}
	}
	e := queryEngine(t, true)
	checkQuery(t, e, `var step:=JSON.Parse('[1,2]');
var q:=from step;
PrintLn(JSON.Stringify(q));
function Count(items: JSONVariant):Integer;
begin Result:=items.High()+1;end;
for var i:=1 to from step into @Count step 1 do PrintLn(i);`, "[1,2]\n1\n2\n")
}

func TestJSONQueryImplicitValues(t *testing.T) {
	e := queryEngine(t, true)
	const init = `var calls:=0;
function Data: JSONVariant;
begin
   Inc(calls);
   Result:=JSON.Parse('[{"V":1},{"V":2},{}]');
end;
function Bound(limit:Integer=2):Integer;
begin Result:=limit;end;
`
	for _, expr := range []string{"from Data() where V = Bound()", "from Data where V = Bound", "from Data where V = ((Bound))"} {
		t.Run(expr, func(t *testing.T) {
			checkQuery(t, e, init+"var q:="+expr+"; PrintLn(JSON.Stringify(q)); PrintLn(calls);", "[{\"V\":2}]\n1\n")
		})
	}
	checkQuery(t, e, init+`type TData=function:JSONVariant;
var source:TData:=@Data;
var q:=from source where V = 2;
PrintLn(JSON.Stringify(q));
PrintLn(calls);`, "[{\"V\":2}]\n1\n")
}

func TestJSONQueryImplicitCallErrors(t *testing.T) {
	e := queryEngine(t, true)
	for _, tc := range []struct{ name, decl, message string }{
		{"procedure", "procedure Bound; begin PrintLn(123);end;", "Value expected"},
		{"argument", "function Bound(i:Integer):Integer; begin Result:=i;end;", "More arguments expected"},
	} {
		for _, operand := range []string{"Bound()", "Bound", "(Bound)", "((Bound))"} {
			t.Run(tc.name+"/"+operand, func(t *testing.T) {
				prefix := "var q:=from rows where V = "
				src := tc.decl + `
var rows:=JSON.Parse('[{"V":1},{}]');
` + prefix + operand + ";"
				checkQueryError(t, e, src, 3, len(prefix)+strings.Index(operand, "Bound")+1, tc.message)
			})
		}
	}
	checkQueryError(t, e, `function Data(i:Integer):JSONVariant; begin Result:=JSON.NewArray; end;
var q:=from Data;`, 2, 13, "More arguments expected")
}

func TestJSONQueryLoopBound(t *testing.T) {
	e := queryEngine(t, true)
	const rows = `var step:=JSON.Parse('[{"V":2},{"V":3}]');
function Count(items:JSONVariant):Integer;
begin Result:=items.High()+1;end;
`
	for _, bound := range []string{"from step where (V = 3) into @Count", "from step where V > 2 into @Count", "from step where V = 2 into @Count"} {
		t.Run(bound, func(t *testing.T) {
			checkQuery(t, e, rows+"for var i:=1 to "+bound+" step 1 do PrintLn(i);", "1\n")
		})
	}
	checkQuery(t, e, `var step:=JSON.Parse('[[1,2]]');
function Count(items:JSONVariant):Integer;
begin Result:=items.High()+1;end;
for var i:=1 to from step[0] into @Count step 1 do PrintLn(i);`, "1\n2\n")
}
