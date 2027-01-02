package tabular_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/tabular"
)

func engine(t *testing.T) *dwscript.Engine {
	t.Helper()
	e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(dwscript.Capabilities{
		HostUnits: []string{"System.Data.Tabular"},
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := tabular.Register(e); err != nil {
		t.Fatal(err)
	}
	return e
}

func check(t *testing.T, source, want string) {
	t.Helper()
	out, err := engine(t).Eval(source)
	if err != nil || out == nil || !out.Success || out.Output != want {
		t.Fatalf("got %+v, %v, want %q", out, err, want)
	}
}

func TestTabularColumns(t *testing.T) {
	// The two source slices must not alias each other or the caller.
	check(t, `uses System.Data.Tabular;
        var tab:=TabularData.Create;
        var v:array of Float:=[-2.0,0.5,3.0];
        tab.AddColumn('v',v);
        v[0]:=3;
        tab.AddColumn('V',v);
        v.Clear;
        PrintLn(tab.EvaluateAggregate('sum',['"v"']));
        PrintLn(tab.EvaluateAggregate('sum',['"V"','"v"','-']));
        tab.EvaluateNewColumn('v squared',['"v"','sqr']);
        tab.EvaluateNewColumn('difference',['"v squared"','"v"','-']);
        PrintLn(tab.DropColumn('v'));
        PrintLn(tab.DropColumn('v'));
        PrintLn(tab.DropColumn('v squared'));
        PrintLn(tab.EvaluateAggregate('sum',['"difference"']));
        PrintLn(tab.EvaluateAggregate('sum',['"V"']));`, "1.5\n5\nTrue\nFalse\nTrue\n11.75\n6.5\n")
}

func TestTabularPostfix(t *testing.T) {
	// Each row computes (a - (b - a)) squared. With a=[1,4] and b=[5,6]
	// that gives 9 and 4. A reversed subtraction or a stale stack changes it.
	check(t, `var tab:=new TabularData;
        tab.AddColumn('a',[1.0,4.0]);
        tab.AddColumn('b',[5.0,6.0]);
        var code:array of String:=['"a"','"b"','"a"','-','-','sqr'];
        tab.EvaluateNewColumn('result',code);
        PrintLn(tab.EvaluateAggregate('sum',code));
        code.Clear;
        PrintLn(tab.EvaluateAggregate('sum',['"result"','"a"','-']));`, "13\n8\n")
}

func TestTabularEmpty(t *testing.T) {
	check(t, `var tab:=new TabularData;
        PrintLn(tab.DropColumn('empty'));
        var empty:array of Float;
        tab.AddColumn('empty',empty);
        PrintLn(tab.EvaluateNewColumn('square',['"empty"','sqr']));
        PrintLn(tab.DropColumn('empty'));
        PrintLn(tab.EvaluateAggregate('sum',['"square"']));
        PrintLn(tab.DropColumn('square'));
        tab.AddColumn('new',[3.5]);
        PrintLn(tab.EvaluateAggregate('sum',['"new"']));`, "False\n0\nTrue\n0\nTrue\n3.5\n")
}

func TestTabularColumnErrors(t *testing.T) {
	for _, tc := range []struct{ name, body, want string }{
		{"unknown", `Print(tab.EvaluateAggregate('sum',['"V"']));`, `Unknown column "V"`},
		{"unknown input", `tab.EvaluateNewColumn('b',['"missing"']);`, `Unknown column "missing"`},
		{"removed", `tab.DropColumn('v'); Print(tab.EvaluateAggregate('sum',['"v"']));`, `Unknown column "v"`},
		{"empty name", `tab.AddColumn('',v);`, "Name should not be empty"},
		{"duplicate", `tab.AddColumn('v',v);`, `Column with name "v" already exists`},
		{"duplicate derived", `tab.EvaluateNewColumn('v',['"v"','sqr']);`, `Column with name "v" already exists`},
		{"empty derived name", `tab.EvaluateNewColumn('',['"v"']);`, "Name should not be empty"},
		{"short", `tab.AddColumn('b',[1.0]);`, "Mismatching number of elements (got 1, expected 2)"},
		{"long", `tab.AddColumn('b',[1.0,2.0,3.0]);`, "Mismatching number of elements (got 3, expected 2)"},
		{"zero first", `tab.DropColumn('v'); tab.AddColumn('a',new Float[0]); tab.AddColumn('b',v);`, "Mismatching number of elements (got 2, expected 0)"},
		{"no rows", `tab.DropColumn('v'); tab.AddColumn('a',[]); tab.EvaluateNewColumn('b',['"a"','-']);`, "Unbalanced opcodes"},
		{"empty table", `tab.DropColumn('v'); tab.EvaluateAggregate('sum',['"missing"']);`, `Unknown column "missing"`},
		{"aggregate", `Print(tab.EvaluateAggregate('SUM',['"v"']));`, `Unsupported aggregate function "SUM"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			check(t, `var tab:=new TabularData;
                var v:array of Float:=[3.0,7.0]; tab.AddColumn('v',v);
                try `+tc.body+` except on E:EHost do Print(E.Message); end;`, tc.want)
		})
	}
}

func TestTabularMalformedExpression(t *testing.T) {
	for _, tc := range []struct{ name, code, want string }{
		{"empty", "[]", "Unbalanced opcodes"},
		{"empty item", `['']`, "Syntax error"},
		{"bare column", `['v']`, "Syntax error"},
		{"missing quote", `['"v']`, "Syntax error"},
		{"extra quote", `['"v""']`, "Syntax error"},
		{"trailing text", `['"v"junk']`, "Syntax error"},
		{"unknown operation", `['"v"','square']`, "Syntax error"},
		{"missing unary operand", `['sqr']`, "Unbalanced opcodes"},
		{"missing left", `['-','"v"','"v"']`, "Unbalanced opcodes"},
		{"missing right", `['"v"','-']`, "Unbalanced opcodes"},
		{"excess operands", `['"v"','"v"']`, "Unbalanced opcodes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := engine(t)
			for _, call := range []string{"tab.EvaluateNewColumn('b',", "tab.EvaluateAggregate('sum',"} {
				p, err := e.Compile(`var tab:=new TabularData;
                   tab.AddColumn('v',[2.0]);` + call + tc.code + ");")
				if err != nil {
					t.Fatal(err)
				}
				r, err := e.Run(p)
				if err == nil || !strings.Contains(err.Error(), tc.want) || r != nil && r.Output != "" {
					t.Fatalf("%s%s): got %+v, %v", call, tc.code, r, err)
				}
			}
		})
	}
}

// A deep postfix stack is independent of the interpreter's call stack.
// With an odd number of identical operands the result is the input.
func TestTabularDeepExpression(t *testing.T) {
	check(t, `var tab:=new TabularData;
        tab.AddColumn('v',[2.0,3.0]);
        var ops:array of String;
        for var i:=1 to 2049 do ops.Add('"v"');
        for var i:=1 to 2047 do ops.Add('-');
        try tab.EvaluateNewColumn('result',ops);
        except on E:EHost do PrintLn(E.Message); end;
        ops.Add('-');
        tab.EvaluateNewColumn('result',ops);
        PrintLn(tab.EvaluateAggregate('sum',['"result"']));
        PrintLn(tab.EvaluateAggregate('sum',ops));`, "Unbalanced opcodes\n5\n5\n")
}

func TestTabularCheckedSurface(t *testing.T) {
	e := engine(t)
	for _, call := range []string{
		"TabularData.CreateFromDataSet(nil);",
		"TabularData.ConnectToShared('data');",
		"tab.ExportToSeparated('data.txt');",
		"tab.AddColumn('v',['text']);",
		"tab.EvaluateAggregate('sum',[1.5]);",
		"InitTable(tab);",
	} {
		if _, err := e.Compile("var tab:=new TabularData; " + call); err == nil {
			t.Errorf("compiled %s", call)
		}
	}
}
