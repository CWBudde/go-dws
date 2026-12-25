package interp

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/units"
)

func loadStorageUnits(t *testing.T, engine *Interpreter, sources map[string]string, names ...string) {
	t.Helper()
	dir := t.TempDir()
	for name, source := range sources {
		if err := os.WriteFile(filepath.Join(dir, name+".dws"), []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	registry := units.NewUnitRegistry([]string{dir})
	engine.SetUnitRegistry(registry)
	for _, name := range names {
		if _, err := engine.LoadUnit(name, nil); err != nil {
			t.Fatal(err)
		}
	}
	order, err := registry.ComputeInitializationOrder()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range order {
		unit, _ := registry.GetUnit(name)
		if err := engine.ImportUnitSymbols(unit); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResolveQualifiedVariable_OnlyOwnedExports(t *testing.T) {
	engine := New(&bytes.Buffer{})
	loadStorageUnits(t, engine, map[string]string{
		"First": "unit First; interface var Value := 10; const Count = 5; implementation var Hidden := 7; end.",
		"Last":  "unit Last; interface uses First; var Value := 20; implementation end.",
	}, "Last")
	engine.Env().Define("Value", &IntegerValue{Value: 30})
	engine.Env().Define("Hidden", &IntegerValue{Value: 40})
	for _, tc := range []struct{ unit, name, want string }{
		{"FIRST", "value", "10"},
		{"last", "VALUE", "20"},
		{"First", "Count", "5"},
		{"Last", "Count", ""},
		{"First", "Hidden", ""},
		{"First", "Missing", ""},
	} {
		got, err := engine.ResolveQualifiedVariable(tc.unit, tc.name)
		if tc.want == "" {
			if err == nil {
				t.Errorf("unexpected export %s.%s = %v", tc.unit, tc.name, got)
			}
		} else if err != nil || got.String() != tc.want {
			t.Errorf("%s.%s = %v, %v, want %s", tc.unit, tc.name, got, err, tc.want)
		}
	}
}

func TestImportUnitSymbols_LexicalStorage(t *testing.T) {
	var output bytes.Buffer
	engine := New(&output)
	loadStorageUnits(t, engine, map[string]string{
		"First": `unit First;
			interface var Value := 10; procedure ShowFirst;
			implementation
			var Offset := 1;
			procedure ShowFirst; begin PrintLn(Value + Offset) end;
			initialization Value := Value + Offset;
			finalization PrintLn(Value);
			end.`,
		"Last": `unit Last;
			var Value := 20;
			procedure ShowLast; begin PrintLn(Value) end;
			initialization Value := Value + 2;
			finalization PrintLn(Value);
			end.`,
	}, "First", "Last")
	if err := engine.InitializeUnits(); err != nil {
		t.Fatal(err)
	}
	result := engine.Eval(parseProgram(t, `
		uses First, Last;
		PrintLn(Value);
		Value := 25;
		var Value := 30;
		ShowFirst();
		ShowLast();
		PrintLn(Value);
	`))
	if isError(result) {
		t.Fatal(result.String())
	}
	if err := engine.FinalizeUnits(); err != nil {
		t.Fatal(err)
	}
	if got, want := output.String(), "22\n12\n25\n30\n11\n25\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
