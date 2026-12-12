package interp

import (
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/fixtureconfig"
)

func TestEDelphiExceptionScoping(t *testing.T) {
	path := filepath.Join(fixturesRoot, "SimpleScripts", "exception_scoping.pas")
	if got, detail := runFixtureTest(path, false, fixtureconfig.HintsLevel("SimpleScripts")); got != testResultPassed {
		t.Fatal(detail)
	}
}

func TestEDelphiConstructorAndHandler(t *testing.T) {
	got := runQuickwinScript(t, `
 var e := 'outside';
 try
   raise EDelphi.Create('EConvertError', 'bad input');
 except
   on e: EDelphi do begin
     PrintLn(EDelphi(e).ClassName);
     PrintLn(e.ExceptionClass);
     PrintLn(e.Message);
     e.ExceptionClass := 'changed';
     PrintLn(e.ExceptionClass);
   end;
   on e: Exception do PrintLn('unexpected');
 end;
 PrintLn(e);
 `)
	assertOutput(t, got, "EDelphi\nEConvertError\nbad input\nchanged\noutside\n")
}
