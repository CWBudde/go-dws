package fixture

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJavaScriptProfileFloor(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": "PrintLn(42);", "a.jstxt": "42\n", "a.optimized.jstxt": "42\n",
		"b.pas": "PrintLn(bad);", "b.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\n",
		"c.pas": "PrintLn(1);", "c.txt": "wrong",
	})
	run := func(name string) Report {
		t.Helper()
		r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", name, 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := run("ExecutionOptimized")
	if len(before.Passed) != 1 || len(before.Diagnostics) != 1 || len(before.Failed) != 1 {
		t.Fatalf("control: %+v", before)
	}
	var floor bytes.Buffer
	if err := before.WriteFloor(&floor); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		change  func(*Report)
		problem string
	}{
		{"control", func(*Report) {}, ""},
		{"gain", func(r *Report) { r.Failed = nil; r.Passed = []string{"a.pas", "c.pas"} }, ""},
		{"replace failed driver", func(r *Report) { r.Failed = []Failure{{Name: "d.pas", Stage: "output"}} }, "c.pas"},
		{"swap diagnostic", func(r *Report) { r.Diagnostics, r.Passed = r.Passed, r.Diagnostics }, "a.pas"},
		{"skip", func(r *Report) { r.Skipped = []string{"other.pas"} }, "skipped"},
		{"duplicate", func(r *Report) { r.Passed = []string{"a.pas", "a.pas"} }, "a.pas"},
		{"emission", func(r *Report) { r.Passed = nil; r.Emitted = []string{"a.pas"} }, "emission"},
		{"lose execution", func(r *Report) { r.Failed = []Failure{{Name: "c.pas", Stage: "lower"}} }, "c.pas"},
		{"other row", func(r *Report) { r.Profile = "ExecutionOptimizedAndObfuscated" }, "ExecutionOptimizedAndObfuscated"},
		{"other folder", func(r *Report) { r.Category = "Algorithms" }, "category"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := before
			tc.change(&r)
			checkJSFloor(t, r, floor.Bytes(), tc.problem)
		})
	}
	// The driver still prints the right result, but the wrong oracle
	// would silently be used if the optimized override disappeared.
	if err := os.Remove(filepath.Join(root, "SimpleScripts", "a.optimized.jstxt")); err != nil {
		t.Fatal(err)
	}
	checkJSFloor(t, run(before.Profile), floor.Bytes(), "expectation")
}

func checkJSFloor(t *testing.T, r Report, data []byte, problem string) {
	t.Helper()
	err := r.CheckFloor(bytes.NewReader(data))
	if problem == "" && err != nil || problem != "" && (err == nil || !strings.Contains(err.Error(), problem)) {
		t.Errorf("want %q, got %v", problem, err)
	}
}

func TestJavaScriptCompilationFloor(t *testing.T) {
	root := fixtures(t, "ArrayPass", map[string]string{"a.pas": "PrintLn(1);", "b.pas": "PrintLn(2);"})
	t.Setenv("PATH", t.TempDir())
	r, err := RunJavaScriptCategory(t.Context(), root, "ArrayPass", "CompilationNormal", time.Second*5)
	if err != nil {
		t.Fatal(err)
	}
	var floor bytes.Buffer
	if err := r.WriteFloor(&floor); err != nil {
		t.Fatal(err)
	}
	checkJSFloor(t, r, floor.Bytes(), "")
	r.Emitted = nil
	r.Diagnostics = []string{"a.pas", "b.pas"}
	checkJSFloor(t, r, floor.Bytes(), "emission")
}

func TestJavaScriptMissingDriver(t *testing.T) {
	root := fixtures(t, "BuildScripts", map[string]string{"a.dws": "PrintLn(1);", "b.dws": "PrintLn(2);"})
	run := func() Report {
		t.Helper()
		r, err := RunJavaScriptCategory(t.Context(), root, "BuildScripts", "ExecutionNonOptimized", 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	var floor bytes.Buffer
	if err := run().WriteFloor(&floor); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "BuildScripts")
	if err := os.Rename(filepath.Join(path, "b.dws"), filepath.Join(path, "c.dws")); err != nil {
		t.Fatal(err)
	}
	checkJSFloor(t, run(), floor.Bytes(), "b.dws")
}

func TestJavaScriptFloorRows(t *testing.T) {
	root := fixtures(t, "SimpleScripts", map[string]string{
		"a.pas": "PrintLn(42);", "a.jstxt": "41", "a.optimized.jstxt": "42", "a.txt": "42",
	})
	measure := func(profile string) Report {
		t.Helper()
		r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", profile, 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	compile := measure("CompilationNormal")
	plain := measure("ExecutionNonOptimized")
	optimized := measure("ExecutionOptimized")
	var b bytes.Buffer
	if err := WriteJavaScriptFloors(&b, compile, plain, optimized); err != nil {
		t.Fatal(err)
	}
	for _, r := range []Report{compile, plain, optimized} {
		checkJSFloor(t, r, b.Bytes(), "")
	}
	if err := os.WriteFile(filepath.Join(root, "SimpleScripts", "a.jstxt"), []byte("40"), 0600); err != nil {
		t.Fatal(err)
	}
	checkJSFloor(t, measure(plain.Profile), b.Bytes(), "expectation")
	checkJSFloor(t, measure(optimized.Profile), b.Bytes(), "")
	other := optimized
	other.Category = "Another"
	for _, bad := range [][]Report{
		nil, {compile, compile}, {plain, other},
		{{Target: "js", Profile: "Unknown"}},
		{{Target: "js", Profile: plain.Profile}},
	} {
		var out bytes.Buffer
		if err := WriteJavaScriptFloors(&out, bad...); err == nil || out.Len() != 0 {
			t.Errorf("wrote invalid rows: %v, %s", err, &out)
		}
	}
}

func TestJavaScriptExecutionReplacedByRejection(t *testing.T) {
	// Keep the expectation and the matching count unchanged. Initially
	// the script prints this exact diagnostic as ordinary console text.
	root := fixtures(t, "SimpleScripts", map[string]string{
		"same.pas": `PrintLn('Errors >>>>'); PrintLn('Syntax Error: Unknown name "bad" [line: 1, column: 9]');`,
		"same.txt": "Errors >>>>\nSyntax Error: Unknown name \"bad\" [line: 1, column: 9]\n",
	})
	measure := func() Report {
		t.Helper()
		r, err := RunJavaScriptCategory(t.Context(), root, "SimpleScripts", "ExecutionOptimized", 10*time.Second)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := measure()
	var b bytes.Buffer
	if err := before.WriteFloor(&b); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "SimpleScripts", "same.pas"), []byte("PrintLn(bad);"), 0600); err != nil {
		t.Fatal(err)
	}
	after := measure()
	if len(before.Passed) != 1 || len(after.Diagnostics) != 1 || before.Expectations != after.Expectations {
		t.Fatalf("expected a matching execution followed by a matching diagnostic: %+v, %+v", before, after)
	}
	checkJSFloor(t, after, b.Bytes(), "lost execution")
}
