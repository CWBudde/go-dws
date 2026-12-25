package dwscript_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func unitGenericVisibilityEngines(t *testing.T) (*dwscript.Engine, *dwscript.Engine) {
	t.Helper()
	dir := t.TempDir()
	for name, source := range map[string]string{
		"Vals": `unit Vals; interface type TVal = record C: Integer; end; implementation end.`,
		"Facade": `unit Facade; interface uses Vals;
type TBox<T> = record V: T; Secret: TVal; end;
type TContainer<T> = class V: T; Secret: TVal; procedure PrintValue; end;
implementation
procedure TContainer<T>.PrintValue;
begin var local: TVal; PrintLn(local.C); end;
end.`,
		"OwnVals": `unit OwnVals; interface uses Vals;
type TThing<T> = record Value: T; end;
implementation end.`,
		"Bases": `unit Bases; interface type TBase = class end; implementation end.`,
		"Constrained": `unit Constrained; interface uses Bases;
type TThing<T: TBase> = record Value: T; end;
type TAnyObject<T: TObject> = record Value: T; end;
implementation end.`,
		"Wrapped": `unit Wrapped; interface uses Constrained;
type TOuter<T> = record Inner: TThing<T>; end;
implementation end.`,
		"Children": `unit Children; interface uses Bases;
type TChild = class(TBase) end;
implementation end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	checked, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	unchecked, err := dwscript.New(dwscript.WithUnitSearchPaths(dir), dwscript.WithTypeCheck(false), dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}

	return checked, unchecked
}

func TestUnitGenericVisibility(t *testing.T) {
	checked, unchecked := unitGenericVisibilityEngines(t)
	checkUnitGenericFieldTypes(t, checked, unchecked)
	checkUnitGenericMethodTypes(t, checked, unchecked)
	const use = `var x: TThing<TVal>; x.Value.C := 42; PrintLn(x.Value.C);`
	const wrongChild = `Incompatible parameter types - "TBase" expected (instead of "TChild")`
	const mismatch = `Incompatible parameter types - "TBase" expected (instead of "Integer")`
	for _, tc := range []struct {
		name, source, message string
		column                int
	}{
		{"field type stays hidden", "uses Facade; type TLocal = Integer; var box: TBox<TLocal>;\nvar x: TVal;", `unknown type 'TVal'`, 8},
		{"bare hidden type", "uses OwnVals;\nvar x: TVal;", `unknown type 'TVal'`, 8},
		{"hidden argument", "uses OwnVals;\n" + use, `unknown type 'TVal'`, 15},
		{"hidden constraint", "uses Constrained;\nvar x: TThing<Integer>;", mismatch, 14},
		{"shadowed constraint", "uses Constrained; type TBase = class end; type TChild = class(TBase) end;\nvar x: TThing<TChild>;", wrongChild, 14},
		{"nested constraint", "uses Wrapped; type TChild = class end;\nvar x: TOuter<TChild>;", wrongChild, 14},
		{"visible constraint", "uses Constrained, Bases;\nvar x: TThing<Integer>;", mismatch, 14},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, err := checked.Compile(tc.source)
			var ce *dwscript.CompileError
			if program != nil || !errors.As(err, &ce) || len(ce.Errors) != 1 {
				t.Fatalf("want one compile error and no program, got %v", err)
			}
			if d := ce.Errors[0]; d.Message != tc.message || d.Line != 2 || d.Column != tc.column {
				t.Fatalf("unexpected diagnostic: %+v", d)
			}
			if _, err := unchecked.Compile(tc.source); err != nil {
				t.Fatalf("type checking disabled: %v", err)
			}
		})
	}
	for _, tc := range []struct{ name, source, output string }{
		{"explicit argument import", "uses OwnVals, Vals;\n" + use, "42\n"},
		{"nested subtype", `uses Wrapped, Children;
var x: TOuter<TChild>; x.Inner.Value := new TChild; PrintLn(x.Inner.Value.ClassName);`, "TChild\n"},
		{"subtype with hidden base", `uses Constrained, Children;
var x: TThing<TChild>; x.Value := new TChild;
var y: TAnyObject<TChild>; y.Value := x.Value; PrintLn(y.Value.ClassName);`, "TChild\n"},
		{"valid subtype", `uses Constrained, Bases;
type TChild = class(TBase) end;
var x: TThing<TChild>; x.Value := new TChild; PrintLn(x.Value.ClassName);`, "TChild\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := checked.Eval(tc.source)
			if err != nil || !result.Success || result.Output != tc.output {
				t.Fatalf("want %q, got %+v, %v", tc.output, result, err)
			}
		})
	}
}

func checkUnitGenericFieldTypes(t *testing.T, checked, unchecked *dwscript.Engine) {
	t.Helper()
	const shadow = `uses Facade; type TVal = record C: String; end;`
	const rejected = `x.Secret.C := 'wrong'; PrintLn(x.Secret.C);`
	for _, tc := range []struct{ name, source string }{
		{"unit specialization", "uses Facade; var x: TBox<Integer>; "},
		{"record specialization", shadow + " var x: TBox<TVal>; "},
		{"class specialization", shadow + " var x := new TContainer<TVal>; "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			program, err := checked.Compile(tc.source + "\n" + rejected)
			var ce *dwscript.CompileError
			if program != nil || !errors.As(err, &ce) || len(ce.Errors) != 1 {
				t.Fatalf("want one compile error and no program, got %v", err)
			}
			if d := ce.Errors[0]; d.Message != `Syntax Error: Incompatible types: Cannot assign "String" to "Integer"` || d.Line != 2 || d.Column != 15 {
				t.Fatalf("unexpected diagnostic: %+v", d)
			}
		})
	}
	checkUnitGenericFieldValues(t, checked, unchecked, shadow)
}

func checkUnitGenericFieldValues(t *testing.T, checked, unchecked *dwscript.Engine, shadow string) {
	t.Helper()
	const fields = `PrintLn(x.Secret.C); x.Secret.C := 42; x.V.C := 'text'; PrintLn(x.V.C); PrintLn(x.Secret.C);`
	for _, tc := range []struct{ name, source string }{
		{"record with local argument", "uses Facade; type TLocal = record C: String; end; var x: TBox<TLocal>; "},
		{"record with shadowed field type", shadow + " var x: TBox<TVal>; "},
		{"class with shadowed field type", shadow + " var x := new TContainer<TVal>; "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, engine := range []*dwscript.Engine{checked, unchecked} {
				result, err := engine.Eval(tc.source + fields)
				if err != nil || !result.Success || result.Output != "0\ntext\n42\n" {
					t.Errorf("unexpected result: %+v, %v", result, err)
				}
			}
		})
	}
}

func checkUnitGenericMethodTypes(t *testing.T, checked, unchecked *dwscript.Engine) {
	t.Helper()
	const src = `uses Facade; type TVal = record C: String; end; var x := new TContainer<TVal>; x.PrintValue;`
	for _, engine := range []*dwscript.Engine{checked, unchecked} {
		result, err := engine.Eval(src)
		if err != nil || !result.Success || result.Output != "0\n" {
			t.Errorf("unexpected method result: %+v, %v", result, err)
		}
	}
}
