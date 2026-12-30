package fixture

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestFloor(t *testing.T) {
	before := Report{Target: "ir", Category: "SimpleScripts", Passed: []string{"a.pas", "b.pas"}, Diagnostics: []string{"c.pas"}, Failed: []Failure{{Name: "d.pas"}}}
	var floor bytes.Buffer
	if err := before.WriteFloor(&floor); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		change  func(*Report)
		problem string
	}{
		{"same", func(*Report) {}, ""},
		{"gain", func(r *Report) { r.Passed = append(r.Passed, "d.pas"); r.Failed = nil }, ""},
		{"swap", func(r *Report) { r.Passed = []string{"a.pas", "d.pas"}; r.Failed = []Failure{{Name: "b.pas"}} }, "b.pas"},
		{"skip", func(r *Report) { r.Failed = nil; r.Skipped = []string{"d.pas"} }, "scored"},
		{"frontend", func(r *Report) { r.Diagnostics = nil; r.Failed = append(r.Failed, Failure{Name: "c.pas"}) }, "c.pas"},
		{"execution", func(r *Report) { r.Passed = []string{"b.pas"}; r.Diagnostics = []string{"a.pas", "c.pas"} }, "a.pas"},
		{"target", func(r *Report) { r.Target = "js" }, "target"},
		{"suite", func(r *Report) { r.Category = "Algorithms" }, "category"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := before
			tc.change(&r)
			err := r.CheckFloor(bytes.NewReader(floor.Bytes()))
			if tc.problem == "" && err != nil || tc.problem != "" && (err == nil || !strings.Contains(err.Error(), tc.problem)) {
				t.Errorf("want %q, got %v", tc.problem, err)
			}
		})
	}
}

func TestRejectInvalidFloors(t *testing.T) {
	var out bytes.Buffer
	if err := (Report{Target: "ir", Category: "AutoFormat", Skipped: []string{"empty.pas"}}).WriteFloor(&out); err == nil || out.Len() != 0 {
		t.Fatalf("wrote an unusable floor: %s (%v)", out.String(), err)
	}
	r := Report{Target: "ir", Category: "SimpleScripts", Passed: []string{"a.pas", "b.pas"}}
	const prefix = `{"target":"ir","category":"SimpleScripts","scored":2,"diagnostics":[],`
	for _, bad := range []string{"", "{}", prefix + `"pass":[]}`, prefix + `"passed":null}`, prefix + `"passed":["b.pas","a.pas"]}`, prefix + `"passed":["a.pas","a.pas"]}`, prefix + `"passed":["a.pas"]}{}`} {
		if err := r.CheckFloor(strings.NewReader(bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestJavaScriptCodegenFloorRejectsNewFailures(t *testing.T) {
	const floor = `{"target":"js","category":"Sample","scored":3,"passed":["a.pas"],"diagnostics":["b.pas"]}`
	r := Report{Target: "js", Category: "Sample", Passed: []string{"a.pas"}, Diagnostics: []string{"b.pas"}, Failed: []Failure{{Name: "c.pas"}}}
	if err := r.CheckFloor(strings.NewReader(floor)); err != nil {
		t.Fatal(err)
	}
	r.Failed = append(r.Failed, Failure{Name: "new.pas"})
	if err := r.CheckFloor(strings.NewReader(floor)); err == nil || !strings.Contains(err.Error(), "2 failures") {
		t.Fatalf("new failures must count even when all named passes survive: %v", err)
	}
}

func TestLanguageFloorRate(t *testing.T) {
	for _, target := range []string{"js-dwscript", "wasm", "llvm", "bytecode", "bytecode-reload"} {
		floor := fmt.Sprintf(`{"target":"%s","category":"Sample","scored":1,"passed":["a.pas"],"diagnostics":[]}`, strings.TrimSuffix(target, "-reload"))
		for _, tc := range []struct {
			name            string
			matches, failed int
			wantPass        bool
		}{
			{"exact threshold", 9, 1, true},
			{"above threshold", 10, 1, true},
			{"rounds to 90 percent", 188, 21, false},
		} {
			t.Run(target+"/"+tc.name, func(t *testing.T) {
				r := Report{
					Target: target, Category: "Sample",
					Passed: []string{"a.pas"}, Skipped: []string{"skip.pas"},
					Failed: make([]Failure, tc.failed),
				}
				for i := 1; i < tc.matches; i++ {
					r.Diagnostics = append(r.Diagnostics, fmt.Sprintf("bad%03d.pas", i))
				}
				err := r.CheckFloor(strings.NewReader(floor))
				if tc.wantPass && err != nil || !tc.wantPass && (err == nil || !strings.Contains(err.Error(), "90%")) {
					t.Errorf("want pass %t for %d/%d, got %v", tc.wantPass, tc.matches, r.Scored(), err)
				}
			})
		}
	}
}

func TestBytecodePopulation(t *testing.T) {
	before := Report{Target: "bytecode", Category: "Sample", Passed: []string{"a.pas"}, Diagnostics: []string{"b.pas"}, Failed: []Failure{{Name: "c.pas"}}}
	for i := range 7 {
		before.Passed = append(before.Passed, fmt.Sprintf("d%d.pas", i))
	}
	var floor bytes.Buffer
	if err := before.WriteFloor(&floor); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{"bytecode", "bytecode-reload"} {
		t.Run(target, func(t *testing.T) {
			r := before
			r.Target = target
			check := func(lost string) {
				t.Helper()
				err := r.CheckFloor(bytes.NewReader(floor.Bytes()))
				if lost == "" && err != nil || lost != "" && (err == nil || !strings.Contains(err.Error(), lost)) {
					t.Fatalf("expected %q, got %v", lost, err)
				}
			}
			check("")
			// All three classifications are protected even with a constant score.
			r.Failed = []Failure{{Name: "new.pas"}}
			check("c.pas")
			r.Failed = nil
			r.Diagnostics = []string{"b.pas", "c.pas"}
			check("")
			r.Diagnostics = []string{"a.pas", "c.pas"}
			r.Passed = append([]string{"b.pas"}, before.Passed[1:]...)
			check("a.pas")
			check("b.pas")
		})
	}
}
