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

// A unit registered against built-ins must keep those bindings when
// the importing script can also see files with the same names.
func TestHostUnitBuiltinImports(t *testing.T) {
	dir := t.TempDir()
	e := unitEngine(t, WithCapabilities(Capabilities{
		SourceRoots: []string{dir}, HostUnits: []string{"Numbers", "Provider"},
	}))
	installUnit(t, e, HostUnit{Name: "Numbers", Source: "unit Numbers; interface const Base=40; implementation end."})
	installUnit(t, e, HostUnit{Name: "Provider", Source: `unit Provider;
interface uses System, Numbers;
function Answer: Integer;
implementation uses Internal, Default;
function Answer:Integer; begin Result:=Base+Internal.Abs(-2); end;
end.`})
	const script = "uses Provider; Print(Answer);"
	hostOutput(t, e, script, "42")
	for _, name := range []string{"System", "Internal", "Default"} {
		source := "unit " + name + "; interface implementation initialization Print('file'); end."
		if err := os.WriteFile(filepath.Join(dir, name+".pas"), []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
	}
	hostOutput(t, e, script, "42")
	for _, source := range []string{"uses System, Provider;", "uses Provider, System;", "uses Internal, Provider;", "uses Provider, Internal;"} {
		hostOutput(t, e, source+" Print(Answer);", "file42")
	}
	hostOutput(t, e, "uses System; Print('main');", "filemain")
}
