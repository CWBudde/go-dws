//go:build !js

package dwscript

import (
	"os"
	"path/filepath"
	"testing"
)

func TestHostUnitFromFile(t *testing.T) {
	dir := t.TempDir()
	for file, source := range map[string]string{
		"My.Math.pas":    "unit My.Math; interface const Answer=0; implementation end.",
		"CallerUnit.pas": "unit CallerUnit; interface function Call:Integer; implementation function Call:Integer; begin Result:=Answer; end; end.",
	} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	e := unitEngine(t, WithCapabilities(Capabilities{HostUnits: []string{"My.Math"}, SourceRoots: []string{dir}}))
	if err := e.RegisterUnit(HostUnit{Name: "Before", Source: "unit Before; interface uses My.Math; implementation end."}); err == nil {
		t.Fatal("host dependency read from disk")
	}
	installUnit(t, e, testMathUnit(true, 1))
	hostOutput(t, e, "uses CallerUnit; Print(Call());", "43")
}
