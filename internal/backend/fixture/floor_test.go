package fixture

import (
	"bytes"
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
