package dwscript

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEngine_UnitCompilationAndExecution(t *testing.T) {
	dir := t.TempDir()
	sources := map[string]string{
		"Numbers.dws": `unit Numbers; interface function Twice(n: Integer): Integer; implementation function Twice(n: Integer): Integer; begin Result := n * 2; end; end.`,
		"Facade.dws":  `unit Facade; interface function Answer: Integer; implementation uses Numbers; function Answer: Integer; begin Result := Twice(21); end; initialization PrintLn('init'); finalization PrintLn('final'); end.`,
	}
	for name, source := range sources {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var output bytes.Buffer
	engine, err := New(WithUnitSearchPaths(dir), WithOutput(&output))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(`uses Facade; PrintLn(Facade.Answer());`)
	if err != nil {
		t.Fatal(err)
	}
	// Execution uses the analyzed unit trees and can be repeated without reparsing.
	for name := range sources {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		output.Reset()
		result, err := engine.Run(program)
		if err != nil {
			t.Fatal(err)
		}
		if !result.Success || output.String() != "init\n42\nfinal\n" {
			t.Fatalf("result=%+v output=%q", result, output.String())
		}
	}
}

func TestEngine_UnitCompileError(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "U.dws"), []byte("unit U; interface implementation end."), 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(WithUnitSearchPaths(dir))
	if err != nil {
		t.Fatal(err)
	}
	_, err = engine.Compile(`uses U; var n: Integer := 'bad';`)
	if err == nil || !strings.Contains(err.Error(), "Cannot assign String to Integer") {
		t.Fatalf("expected type error, got %v", err)
	}
}

func TestEngine_UnitInitializationOrder(t *testing.T) {
	testBuildDrivers(t, "init_order1", "init_order2", "init_order3", "init_order4", "init_order5", "init_order6")
}

func TestEngine_QualifiedUnits(t *testing.T) {
	testBuildDrivers(t, "unit_namespace1", "dotted_test", "unit_prefix")
}

func testBuildDrivers(t *testing.T, names ...string) {
	t.Helper()
	dir := filepath.Join("..", "..", "testdata", "fixtures", "BuildScripts")
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			read := func(ext string) string {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(dir, name+ext))
				if err != nil {
					t.Fatal(err)
				}
				return strings.ReplaceAll(string(data), "\r\n", "\n")
			}
			var output bytes.Buffer
			engine, err := New(WithUnitSearchPaths(dir), WithOutput(&output))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(read(".dws"))
			if err != nil {
				t.Fatal(err)
			}
			want := read(".txt")
			for range 3 {
				output.Reset()
				result, err := engine.Run(program)
				if err != nil {
					t.Fatal(err)
				}
				if !result.Success || output.String() != want {
					t.Fatalf("got %q, want %q", output.String(), want)
				}
			}
		})
	}
}

func TestEngine_UnitOverloadScope(t *testing.T) {
	testBuildDrivers(t, "overload_scope_simple")
	dir := filepath.Join("..", "..", "testdata", "fixtures", "BuildScripts")
	for _, tc := range []struct{ name, source, want, fail string }{
		{"private dispatch", "uses OverloadB, OverloadC; ExecB; ExecC;", "Hello ExecB From B\nHello ExecC From C\n", ""},
		{"public overloads", "uses OverloadB, OverloadC; Test(1,2); Test(3);", "a,b: 1,2\nc: 3\n", ""},
		{"reverse order", "uses OverloadC, OverloadB; Test(1,2); Test(3);", "a,b: 1,2\nc: 3\n", ""},
		{"private hidden", "uses OverloadB, OverloadC; Test('private');", "", `There is no overloaded version of "Test"`},
		{"transitive hidden", "uses OverloadB, OverloadC; Test;", "", `There is no overloaded version of "Test"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			engine, err := New(WithUnitSearchPaths(dir), WithOutput(&out))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(tc.source)
			if tc.fail != "" {
				if err == nil || !strings.Contains(err.Error(), tc.fail) {
					t.Fatalf("expected %q, got %v", tc.fail, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			res, err := engine.Run(program)
			if err != nil || !res.Success || out.String() != tc.want {
				t.Fatalf("result %v, error %v, got %q want %q", res, err, out.String(), tc.want)
			}
		})
	}
}

func TestEngine_PrivateOverloadCannotReplacePublicCall(t *testing.T) {
	dir := t.TempDir()
	const source = `unit U; interface
procedure Show(v: Variant); overload;
procedure Run;
implementation
procedure Show(v: Variant); begin PrintLn('public'); end;
procedure Show(v: String); overload; begin PrintLn('private'); end;
procedure Run; begin Show('x'); Show(1); end;
end.`
	if err := os.WriteFile(filepath.Join(dir, "U.pas"), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	engine, err := New(WithUnitSearchPaths(dir), WithOutput(&out))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile("uses U; Run; Show('x'); U.Show('x');")
	if err != nil {
		t.Fatal(err)
	}
	result, err := engine.Run(program)
	if err != nil || !result.Success || out.String() != "private\npublic\npublic\npublic\n" {
		t.Fatalf("result %v error %v got %q", result, err, out.String())
	}
}

func TestEngine_UnitRoutineVisibility(t *testing.T) {
	testBuildDrivers(t, "scope_to_main", "scope_to_unit")
}

func TestEngine_UnitPrivateStorage(t *testing.T) {
	testBuildDrivers(t, "implem_variable")
	dir := t.TempDir()
	for name, source := range map[string]string{
		"First.pas": `unit First; interface
type TCounter = class
  procedure Advance;
  class procedure Show;
end;
function Take(delta: Integer): Integer;
implementation
var counter := 1;
procedure TCounter.Advance; begin Inc(counter); end;
class procedure TCounter.Show; begin PrintLn(counter); end;
function Take(delta: Integer): Integer;
begin counter += delta; Result := counter; end;
initialization Inc(counter);
finalization PrintLn(counter);
end.`,
		"Second.pas": `unit Second; interface
function Next: Integer;
implementation
var counter := 10;
function Next: Integer;
begin Inc(counter); Result := counter; end;
end.`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	engine, err := New(WithUnitSearchPaths(dir), WithOutput(&out))
	if err != nil {
		t.Fatal(err)
	}
	program, err := engine.Compile(`uses First, Second;
procedure Probe(counter: Integer);
begin PrintLn(First.Take(3)); PrintLn(Next); PrintLn(counter); end;
var counter := 20;
Probe(40); TCounter.Create.Advance; TCounter.Show; PrintLn(Second.Next()); PrintLn(Take(2)); PrintLn(counter);`)
	if err != nil {
		t.Fatal(err)
	}
	const want = "5\n11\n40\n6\n12\n8\n20\n8\n"
	for range 2 {
		out.Reset()
		result, err := engine.Run(program)
		if err != nil || !result.Success || out.String() != want {
			t.Fatalf("result %v error %v got %q want %q", result, err, out.String(), want)
		}
	}
}

func TestEngine_UnitPrivateClass(t *testing.T) {
	testBuildDrivers(t, "scope_class")
}

func TestEngine_UnitPartialClass(t *testing.T) {
	testBuildDrivers(t, "partial_class")

	// Merely importing the class does not publish it.
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Facade.pas"), []byte("unit Facade; interface uses PartialA; implementation end."), 0600); err != nil {
		t.Fatal(err)
	}
	engine, err := New(WithUnitSearchPaths(dir, filepath.Join("..", "..", "testdata", "fixtures", "BuildScripts")))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.Compile("uses Facade; var t := new TTest;"); err == nil || !strings.Contains(err.Error(), `Unknown name "TTest"`) {
		t.Fatalf("expected a hidden transitive class, got %v", err)
	}
}

func TestEngine_UnitHelperConstants(t *testing.T) {
	testBuildDrivers(t, "helper_test4")
	dir := t.TempDir()
	for name, source := range map[string]string{
		"Labels.pas": `unit Labels; interface
const Prefix = 'unit';
type TLabels = helper for Integer
  class const Greeting: String = Prefix + '!';
end;
implementation
type TPrivate = helper for Integer
  class const Secret = 'hidden';
end;
end.`,
		"Facade.pas": "unit Facade; interface uses Labels; implementation end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, source, missing string }{
		{"direct", "uses Labels; const Msg: String = Integer.greeting + '?'; PrintLn(Msg);", ""},
		{"private", "uses Labels; PrintLn(Integer.Secret);", "Secret"},
		{"before import", "procedure Early; begin PrintLn(Integer.Greeting); end; uses Labels; Early;", "Greeting"},
		{"transitive", "uses Facade; PrintLn(Integer.Greeting);", "Greeting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			engine, err := New(WithUnitSearchPaths(dir), WithOutput(&out))
			if err != nil {
				t.Fatal(err)
			}
			program, err := engine.Compile(tc.source)
			if tc.missing != "" {
				if err == nil || !strings.Contains(err.Error(), `no accessible member with name "`+tc.missing+`"`) {
					t.Fatalf("expected hidden member %s, got %v", tc.missing, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			result, err := engine.Run(program)
			if err != nil || !result.Success || out.String() != "unit!?\n" {
				t.Fatalf("result %v error %v got %q", result, err, out.String())
			}
		})
	}
}

func TestEngine_UnitImplementationCycles(t *testing.T) {
	testBuildDrivers(t, "circular_dependency2", "circular_dependency3",
		"cross_dependency1", "cross_dependency2", "cross_dependency3", "cross_dependency4",
		"helper_test1", "helper_test2", "helper_test3")
}

func TestEngine_RunFreshUnitAfterSuccessAndFailure(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Counter.pas")
	const unit = `unit Counter; interface
function Take: Integer;
implementation
var count := 0;
function Take: Integer;
begin Inc(count); Result := count; end;
initialization Inc(count);
finalization PrintLn(count);
end.`
	if err := os.WriteFile(path, []byte(unit), 0o600); err != nil {
		t.Fatal(err)
	}
	fs := newMemFS()
	paths := []string{t.TempDir()}
	search := WithUnitSearchPaths(paths...)
	// New copies the paths when applying the option. Later changes must
	// leave this engine's search path intact.
	paths[0] = dir
	engine, err := New(search, WithPlatform(&memPlatform{fs: fs}), WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	paths[0] = t.TempDir()
	program, err := engine.Compile(`uses Counter;
PrintLn(Take());
PrintLn(LoadTextFromFile('input.txt'));
PrintLn(Take());`)
	if err != nil {
		t.Fatal(err)
	}
	// Require every execution to use the cached type-checked unit.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, input, output string
	}{
		{"success", "first", "2\nfirst\n3\n3\n"},
		{"failure_after_success", "", "2\n2\n"},
		{"success_after_failure", "last", "2\nlast\n3\n3\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			delete(fs.files, "input.txt")
			if tc.input != "" {
				fs.files["input.txt"] = []byte(tc.input)
			}
			result, err := engine.Run(program)
			want := Result{Success: tc.input != "", Output: tc.output}
			if want.Success && err != nil || !want.Success && (err == nil || !strings.Contains(err.Error(), "input.txt")) {
				t.Fatalf("unexpected Run error: %v", err)
			}
			if result == nil || *result != want {
				t.Fatalf("Run = %+v, want %+v", result, want)
			}
		})
	}
}
