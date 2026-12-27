package lower_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/structure"
)

func TestLower_Exceptions(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		regions   int
	}{
		{"caught", "try PrintLn(StrToInt('bad')) except on e: Exception do PrintLn(e.Message) end;", 1},
		{"explicit", "try raise Exception.Create('bad') except on e:Exception do PrintLn(e.ClassName); end;", 1},
		{"cleanup", "try PrintLn(1) finally PrintLn(2) end;", 1},
		{"rethrow", "try try raise Exception.Create('bad') except raise end; except PrintLn('caught') end;", 2},
		{"both", "try try PrintLn(1) finally PrintLn(2) end; except PrintLn('error') end;", 2},
		{"nested", "function F:Integer; begin try Exit(2) finally Inc(Result); end; end; PrintLn(F());", 1},
		{"loop", "for var i:=1 to 5 do try if i=2 then continue; if i=4 then break; PrintLn(i); finally PrintLn(10+i); end;", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := verified(t, checked(t, tc.src))
			sum := 0
			for _, f := range m.Functions {
				sum += len(f.Regions)
			}
			if sum != tc.regions || !strings.Contains(ir.Dump(m), "exception") {
				t.Fatal(ir.Dump(m))
			}
			if _, err := structure.Build(m); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestLower_ExceptionFixtures(t *testing.T) {
	for _, name := range []string{"exceptobj", "exceptobj3", "raise_nil", "exception_log", "exception_scoping", "exceptions", "exceptions3", "try_except_finally"} {
		t.Run(name, func(t *testing.T) { runRuntimeFixture(t, name) })
	}
}

func TestLower_ExceptionScope(t *testing.T) {
	r := checked(t, `procedure Log;
 begin
  if Assigned(ExceptObject) then PrintLn(ExceptObject.Message) else PrintLn('none');
 end;
 Log;
 try raise Exception.Create('outer') except
  Log;
  try raise Exception.Create('inner') except Log end;
  Log
 end;
 Log;`)
	runUnitJS(t, r, "none\nouter\ninner\nouter\nnone\n", "")
}

func TestLower_ExceptionTransfers(t *testing.T) {
	r := checked(t, `procedure Early;
 begin
   try raise Exception.Create('early') except PrintLn(ExceptObject.Message); Exit end;
 end;
 try raise Exception.Create('outer') except
  Early;
  PrintLn(ExceptObject.Message);
  try
   try raise Exception.Create('inner')
   except raise Exception.Create('new') end;
  except PrintLn(ExceptObject.Message) end;
  PrintLn(ExceptObject.Message)
 end;
 PrintLn(ExceptObject = nil);`)
	runUnitJS(t, r, "early\nouter\nnew\nouter\nTrue\n", "")
}

func TestLower_ExceptionAncestors(t *testing.T) {
	r := checked(t, `type EParent = class(Exception) end;
type EChild = class(EParent) end;
type ESibling = class(EParent) end;
type EAlias = EParent;
type EBadText = class(EConvertError) end;
try
  try raise new EChild('x') except
    on s: ESibling do PrintLn('wrong sibling');
    on e: EParent do begin PrintLn(e.ClassName); raise end;
  end;
except
  on e: EAlias do PrintLn(e.Message);
  on e: Exception do PrintLn('wrong handler');
end;
try raise new EBadText('bad') except
  on e: EConvertError do PrintLn(e.Message);
end;`)
	runUnitJS(t, r, "EChild\nx\nbad\n", "")
}

func TestLower_ExceptionUnits(t *testing.T) {
	r := checkedUnits(t, `uses Errors;
type EParent = class(Exception) end;
try Fail except
  on e: EParent do PrintLn('wrong type');
  on e: Exception do PrintLn(e.Message);
end;`, map[string]string{
		"Errors": `unit Errors; interface
procedure Fail;
implementation
type EParent = class(Exception) end;
type EChild = class(EParent) end;
procedure Fail; begin raise new EChild('x') end;
end.`,
	})
	runUnitJS(t, r, "x\n", "")
}

func TestLower_ExceptionNil(t *testing.T) {
	r := checked(t, `procedure Test(e: Exception);
 begin
  PrintLn(nil = e); PrintLn(e <> nil);
 end;
 Test(nil);
 try raise EConvertError.Create('bad') except
  on e:EConvertError do Test(e);
 end;`)
	runUnitJS(t, r, "True\nFalse\nFalse\nTrue\n", "")
}
