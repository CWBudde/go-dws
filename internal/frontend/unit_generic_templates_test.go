package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompile_MissingUnitBeforeSpecialization(t *testing.T) {
	dir := t.TempDir()
	for _, skip := range []bool{false, true} {
		r := CompileWithOptions("uses Missing;", Options{UnitSearchPaths: []string{dir}, SkipTypeCheck: skip})
		if !r.HasFatalDiagnostics() || len(r.Diagnostics) != 1 || r.Diagnostics[0].Code != "E_UNIT_MISSING" || r.Diagnostics[0].Line != 1 || r.Diagnostics[0].Column != 6 {
			t.Fatalf("want missing-unit error at import, got %v", r.DiagnosticStrings())
		}
	}
}

func TestCompile_UnitSpecializationDiagnostics(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name, source, code string
	}{
		{"Wrong", "unit Something; interface procedure P; implementation procedure P; begin end; end.", "E_UNIT_NAME"},
		{"Early", "unit Early; interface type TBox<T> = class; implementation type TBox<T> = class V: T; end; end.", "E_GENERICS_DUPLICATE"},
		{"Dup", "unit Dup; interface type TBox<T> = class end; type tBox<T> = class end; implementation end.", "E_GENERICS_DUPLICATE"},
	} {
		path := filepath.Join(dir, tc.name+".pas")
		if err := os.WriteFile(path, []byte(tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		for _, skip := range []bool{false, true} {
			r := CompileWithOptions("uses "+tc.name+";", Options{UnitSearchPaths: []string{dir}, SkipTypeCheck: skip})
			if !r.HasFatalDiagnostics() || len(r.Diagnostics) != 1 {
				t.Fatalf("want one diagnostic for %s, got %v", tc.name, r.DiagnosticStrings())
			}
			d := r.Diagnostics[0]
			if d.Code != tc.code || d.SourceFile() != path || d.Line != 1 || d.Column == 0 || !strings.Contains(d.Render(), "file: "+tc.name+"]") {
				t.Errorf("unexpected diagnostic for %s: %+v", tc.name, d)
			}
		}
	}
}
