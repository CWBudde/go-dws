package inifiles_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
	"github.com/cwbudde/go-dws/pkg/dwscript/inifiles"
)

func TestIniFileGrantAndText(t *testing.T) {
	engine := func(grant bool) *dwscript.Engine {
		t.Helper()
		var caps dwscript.Capabilities
		if grant {
			caps.HostUnits = []string{"system.inifiles"}
		}
		e, err := dwscript.New(dwscript.WithOutput(nil), dwscript.WithCapabilities(caps))
		if err != nil {
			t.Fatal(err)
		}
		if err = inifiles.Register(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	compiler := engine(false)
	p, err := compiler.Compile(`uses System.IniFiles;
 Print('start'#10);
 var a:=TIniFile.CreateInMemory('; skip'#13#10'[Démo]'#13' a = b=c '#10'; note'#10'key='#10'[end]');
 PrintLn(a.ReadString('DÉMO','A','?'));
 PrintLn(a.ReadString('démo','key','?'));
 a.WriteString('démo','a','next');
 a.WriteString('end','key','v');
 a.DeleteKey('démo','KEY');
 Print(a.ToString);`)
	if err != nil {
		t.Fatal(err)
	}
	if r, err := compiler.Run(p); err == nil || !strings.Contains(err.Error(), "System.IniFiles") || r != nil && r.Output != "" {
		t.Fatalf("denied: %+v, %v", r, err)
	}
	const want = "start\nb=c\n\n[Démo]\r\na=next\r\n\r\n[end]\r\nkey=v\r\n\r\n"
	for i := range 2 {
		if r, err := engine(true).Run(p); err != nil || r.Output != want {
			t.Fatalf("run %d: %+v, %v, want %q", i+1, r, err, want)
		}
	}
	for _, source := range []string{"TIniFile.Create('file.ini');", "TIniFile.CreateInMemory('').UpdateFile;", "Print(IniText(nil));"} {
		if _, err := compiler.Compile(source); err == nil {
			t.Errorf("compiled %s", source)
		}
	}
}
