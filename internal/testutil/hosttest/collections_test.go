package hosttest

import (
	"slices"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/classes"
	"github.com/cwbudde/go-dws/pkg/dwscript/filepaths"
	"github.com/cwbudde/go-dws/pkg/dwscript/inifiles"
	"github.com/cwbudde/go-dws/pkg/dwscript/ziplib"
)

// Check the four units together. The list is the only owner of the
// document while it is serialized, and the archive lives for one run.
func TestHostCollectionsAcrossEngines(t *testing.T) {
	units := []string{"Classes", "System.Zip", "System.IniFiles", "System.FilePaths"}
	engine := func(grants []string) *dwscript.Engine {
		t.Helper()
		e, err := offline(grants)
		if err != nil {
			t.Fatal(err)
		}
		for _, register := range []func(*dwscript.Engine) error{classes.Register, ziplib.Register, inifiles.Register, filepaths.Register} {
			if err = register(e); err != nil {
				t.Fatal(err)
			}
		}
		return e
	}
	compiler := engine(nil)
	p, err := compiler.Compile(`Print('start ');
 var doc:=TIniFile.CreateInMemory('[s]'#10'key=value');
 var docs:=TList.Create; docs.Add(doc); doc:=nil;
 var w:=TZipWriter.CreateInMemory;
 w.AddData(TIniFile(docs[0]).ToString, 1, ChangeFileExt('demo.txt','.ini'));
 docs.Clear;
 var r:=TZipReader.FromData(w.CloseInMemory);
 var copy:=TIniFile.CreateInMemory(r.Data[0]);
 Print(r.Names[0]); Print(' '); Print(copy.ReadString('s','key'));`)
	if err != nil {
		t.Fatal(err)
	}
	allowed := engine(units)
	for i, denied := range units {
		e := engine(slices.Delete(slices.Clone(units), i, i+1))
		if r, err := e.Run(p); err == nil || !strings.Contains(err.Error(), denied) || r != nil && r.Output != "" {
			t.Errorf("without %s: %+v, %v", denied, r, err)
		}
		if r, err := allowed.Run(p); err != nil || r.Output != "start demo.ini value" {
			t.Fatalf("allowed: %+v, %v", r, err)
		}
	}
}
