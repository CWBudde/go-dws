package frontend

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func privateFieldHint(line, column int, name string) expectedMessage {
	return hintAt(line, column, fmt.Sprintf("Private field %q declared but never used", name))
}

func TestCompile_PrivateFieldReferences(t *testing.T) {
	unused := []expectedMessage{privateFieldHint(2, 10, "F")}
	for _, kind := range []string{"record", "class"} {
		prefix := "type TObj = " + kind + "\n private F: Integer;"
		for _, tt := range []struct {
			name, member, suffix string
			want                 []expectedMessage
		}{
			{"unused", "", "", unused},
			{"implicit read", "public procedure Use; begin PrintLn(F); end;", "", nil},
			{"implicit write", "public procedure Use; begin F := 1; end;", "", nil},
			{"compound write", "public procedure Use; begin F += 1; end;", "", nil},
			{"explicit read", "public procedure Use; begin PrintLn(Self.F); end;", "", nil},
			{"explicit write", "public procedure Use; begin Self.F := 1; end;", "", nil},
			{"other instance", "public procedure Use(Other: TObj); begin PrintLn(Other.F); end;", "", nil},
			{"var argument", "public procedure Use; begin Inc(F); end;", "", nil},
			{"out of line", "public procedure Use;", "procedure TObj.Use; begin PrintLn(F); end;", nil},
			{"local shadows field", "public procedure Use; begin var F := 1; PrintLn(F); end;", "", unused},
			{"parameter shadows field", "public procedure Use(F: Integer); begin PrintLn(F); end;", "", unused},
			{"explicit receiver bypasses shadow", "public procedure Use(F: Integer); begin Self.F := F; end;", "", nil},
			{"read accessor", "public property P: Integer read F;", "", nil},
			{"write accessor", "public property P: Integer write F;", "", nil},
			{"method accessor", "public function Get: Integer; begin Result := F; end; property P: Integer read Get;", "", nil},
			{"read expression", "public property P: Integer read (F + F);", "", nil},
			{"explicit expression", "public property P: Integer read (Self.F * 2);", "", nil},
			{"write expression", "public property P: Integer write (F := Value);", "", nil},
			{"index expression", "public property P[I: Integer]: Integer read (F + I);", "", nil},
			{"index shadows field", "public property P[F: Integer]: Integer read (F + 1);", "", unused},
			{"class variable", "class var V: Integer;", "", unused},
		} {
			t.Run(kind+"/"+tt.name, func(t *testing.T) {
				source := prefix + " " + tt.member + "\nend;\n" + tt.suffix
				checkOrderedMessages(t, source, tt.want...)
				checkMessagesWithOptions(t, source, Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: true})
			})
		}
	}
}

func TestCompile_PrivateFieldIdentity(t *testing.T) {
	const source = `type TFirst = record
 private First, Second: Integer;
 public procedure Use; begin First := 1; end;
end;
type TContainer = class
 private Second: Integer;
end;
type TSecond = record
 private First, Second: Integer;
 public procedure Use; begin PrintLn(Second); end;
end;`
	checkOrderedMessages(t, source,
		privateFieldHint(9, 10, "First"), privateFieldHint(2, 17, "Second"), privateFieldHint(6, 10, "Second"))
	checkMessagesWithOptions(t, source, Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: true})
	checkMessagesWithOptions(t, source, Options{HintsLevel: semantic.HintsLevelDisabled})
	checkMessagesWithOptions(t, source, Options{HintsLevel: semantic.HintsLevelPedantic, SkipTypeCheck: true})
	for _, kind := range []string{"record", "class"} {
		checkOrderedMessages(t, "type TObj = "+kind+"\n private class var V: Integer;\nend;")
		checkOrderedMessages(t, "type TObj = "+kind+"\n private Z, A: Integer;\nend;",
			privateFieldHint(2, 10, "Z"), privateFieldHint(2, 13, "A"))
		checkOrderedMessages(t, "procedure Run; begin type TObj = "+kind+" private F: Integer; end; end;")
	}
}

func TestCompile_PrivateFieldRecordValues(t *testing.T) {
	const prefix = "type TObj = record\n private F: Integer;"
	checkOrderedMessages(t, prefix+" public procedure Use; begin var v: TObj := (F: 1); PrintLn(v); end; end;")
	checkOrderedMessages(t, prefix+" end;\nconst c: TObj = (F: 1);",
		syntaxAt(3, 18, `Member symbol "F" is not visible from this scope`))
	checkOrderedMessages(t, prefix+" public procedure Use; begin PrintLn(f); end; end;",
		hintAt(2, 58, `"f" does not match case of declaration ("F")`))
	checkOrderedMessages(t, "type TObj = record\n private Value: Integer; public property P: Integer write (PrintLn(Value)); end;",
		privateFieldHint(2, 10, "Value"))
	const callbacks = `type TCall = function: Integer;
type TObj = record
 private F: TCall;
 public procedure Use; begin `
	for _, body := range []string{"PrintLn(F());", "PrintLn(Self.F());", "var f2: TCall := F; PrintLn(f2());", "if Assigned(Self.F) then PrintLn(1);"} {
		checkOrderedMessages(t, callbacks+body+" end; end;")
	}
}

func TestCompile_PrivateFieldUnits(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Data.pas")
	const unit = `unit Data;
interface
type TPublic = record
 private V: Integer;
end;
implementation
type TLocal = record
 private V: Integer;
 public procedure Touch; begin V := 1; end;
end;
type THidden = record
 private V: Integer;
end;
type TContainer = class
 private V: Integer;
end;
end.`
	if err := os.WriteFile(path, []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	const source = `uses Data;
type TMain = record
 private V: Integer;
end;`
	opts := Options{Filename: filepath.Join(dir, "Main.dws"), HintsLevel: semantic.HintsLevelPedantic}
	unitHint := func(line int) expectedMessage {
		h := privateFieldHint(line, 10, "V")
		h.path, h.unit = path, "Data"
		return h
	}
	checkMessagesWithOptions(t, source, opts, privateFieldHint(3, 10, "V"), unitHint(4), unitHint(12), unitHint(15))
	checkMessagesWithOptions(t, source+"\ntype TPending = class procedure P; end;", opts,
		privateFieldHint(3, 10, "V"), unitHint(4), unitHint(12), unitHint(15), missingBody(5, 33, "TPending", "P"))
	checkMessagesWithOptions(t, source+"\n{$HINTS OFF}", opts)
	// ReadConstRecord records the resolved write even when it also reports
	// visibility. The same-named implementation fields remain untouched.
	checkMessagesWithOptions(t, "uses Data;\nconst c: TPublic = (V: 1);", opts,
		syntaxAt(2, 21, `Member symbol "V" is not visible from this scope`), unitHint(12), unitHint(15))
	if err := os.WriteFile(filepath.Join(dir, "Facade.pas"), []byte("unit Facade; uses Data;"), 0600); err != nil {
		t.Fatal(err)
	}
	checkMessagesWithOptions(t, "uses Facade, Data;", opts, unitHint(4), unitHint(12), unitHint(15))
	checkMessagesWithOptions(t, source+"\nMissing;", opts, stopAt(5, 1, `Unknown name "Missing"`))
	checkMessagesWithOptions(t, source+"\nvar B := ;", opts, stopAt(5, 10, "Expression expected"))
	opts.DisableSymbolDictionaryDiagnostics = true
	checkMessagesWithOptions(t, source, opts)
}
