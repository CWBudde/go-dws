package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func TestCompile_PrivateMethodReferences(t *testing.T) {
	for _, kind := range []string{"record", "class"} {
		t.Run(kind, func(t *testing.T) {
			plain := "type T = " + kind + "\n private procedure M; begin end;\n"
			unused := privateMethodHint(2, 20, "M")
			for _, call := range []string{"M;", "M();", "Self.M;", "Self.M();"} {
				checkOrderedMessages(t, plain+" public procedure Run; begin "+call+" end; end;")
			}
			checkOrderedMessages(t, plain+" public procedure Run; begin var M := 1; PrintLn(M); end; end;", unused)
			checkOrderedMessages(t, plain+" public procedure Run; begin var M := 1; PrintLn(M); Self.M(); end; end;")
			checkOrderedMessages(t, "procedure P; begin "+plain+"end; end;")
			checkOrderedMessages(t, "type T = "+kind+"\n private procedure M;\nend;\nprocedure T.M; begin end;", unused)

			static := "type T = " + kind + "\n private class procedure C; begin end;\n"
			checkOrderedMessages(t, static+"end;", privateMethodHint(2, 26, "C"))
			for _, call := range []string{"C;", "C();", "T.C();"} {
				checkOrderedMessages(t, static+" public class procedure Run; begin "+call+" end; end;")
			}
			accessor := "type T = " + kind + `
 private function Get: Integer; begin Result := 0; end;
 procedure SetV(i: Integer); begin end;
 public property P: Integer `
			checkOrderedMessages(t, accessor+"read Get write SetV; end;")
			checkOrderedMessages(t, accessor+"read (Get()); end;", privateMethodHint(3, 12, "SetV"))
			checkOrderedMessages(t, "type T = "+kind+`
 private function Get(i: Integer): Integer; begin Result := i; end;
 procedure SetV(i, v: Integer); begin end;
 public property P[i: Integer]: Integer read Get write SetV;
end;`)
		})
	}
}

func TestCompile_PrivateAccessorReferences(t *testing.T) {
	const members = `type T = class
 private function Get: Integer; overload; begin Result := 1; end;
 function Get(i: Integer): Integer; overload; begin Result := i; end;
 procedure SetV(v: Integer); overload; begin end;
 procedure SetV(i, v: Integer); overload; begin end;
 public property P: Integer read Get write SetV;
end;`
	checkOrderedMessages(t, members, privateMethodHint(5, 12, "SetV"), privateMethodHint(3, 11, "Get"))

	// Accessors are recorded by symbol even when validation fails.
	const prop = "type T = class\n private F: Integer;\n public property P: String "
	checkOrderedMessages(t, prop+"read F;\nend;", syntaxAt(3, 33, `Field/method "F" has an incompatible type`))
	checkOrderedMessages(t, prop+"write F;\nend;", syntaxAt(3, 34, `Symbol "F" has an incompatible type`))
	checkOrderedMessages(t, `type T = class
 private function Get: Integer; begin Result:=1; end;
 public property P: String read Get;
end;`, syntaxAt(3, 33, `Field/method "Get" has an incompatible type`))
	checkOrderedMessages(t, `type T = class
 private procedure M; begin PrintLn('called'); end;
 public procedure Run; begin var p: procedure := Self.M; p(); end;
end;
var obj := new T; obj.Run();`)
}

func TestCompile_PrivateFieldUnitPendingRoutine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Data.pas")
	const unit = `unit Data;
interface
type T = record private F: Integer; end;
procedure Pending;
implementation
end.`
	if err := os.WriteFile(path, []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Filename: filepath.Join(dir, "Main.dws"), HintsLevel: semantic.HintsLevelPedantic}
	hint := privateFieldHint(3, 25, "F")
	hint.path, hint.unit = path, "Data"
	body := syntaxAt(4, 11, `The function "Pending" was forward declared but not implemented`)
	body.path, body.unit = path, "Data"
	checkMessagesWithOptions(t, "uses Data;", opts, hint, body)
	checkMessagesWithOptions(t, "uses Data; Default.Low(; {$HINT 'late'}", opts, stopAt(1, 20, `Unknown name "Default.Low"`))
	checkMessagesWithOptions(t, "uses Data; Missing;", opts, stopAt(1, 12, `Unknown name "Missing"`))
	checkMessagesWithOptions(t, "uses Data; var i:=1; i:='a';", opts,
		syntaxAt(1, 25, `Incompatible types: Cannot assign "String" to "Integer"`), hint, body)

	const recovered = "procedure Test; begin var i:=1; i:='a'; PrintLn(i); end;\n"
	if err := os.WriteFile(path, []byte(strings.TrimSuffix(unit, "end.")+recovered+"end."), 0600); err != nil {
		t.Fatal(err)
	}
	mismatch := syntaxAt(6, strings.Index(recovered, "'a'")+1, `Incompatible types: Cannot assign "String" to "Integer"`)
	mismatch.path, mismatch.unit = path, "Data"
	checkMessagesWithOptions(t, "uses Data; Default.Low(; {$HINT 'late'}", opts, mismatch, stopAt(1, 20, `Unknown name "Default.Low"`))
	checkMessagesWithOptions(t, "uses Data;", opts, mismatch, hint, body)
}

func TestCompile_PrivateMethodUnitCompletion(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Data.pas")
	const unit = `unit Data;
interface
type TPublic = class
 private procedure M;
end;
implementation
type THidden = record
 private procedure P;
end;
end.`
	if err := os.WriteFile(path, []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	unitMessage := func(m expectedMessage) expectedMessage {
		m.path, m.unit = path, "Data"
		return m
	}
	h1, h2 := unitMessage(privateMethodHint(4, 20, "M")), unitMessage(privateMethodHint(8, 20, "P"))
	m1 := unitMessage(missingBody(4, 20, "TPublic", "M"))
	m2 := unitMessage(missingBody(8, 20, "THidden", "P"))
	opts := Options{Filename: filepath.Join(dir, "Main.dws"), HintsLevel: semantic.HintsLevelNormal}
	checkMessagesWithOptions(t, "uses Data;", opts, h1, h2, m1, m2)
	checkMessagesWithOptions(t, "uses Data;\n{$HINTS OFF}", opts, m1, m2)
	checkMessagesWithOptions(t, "uses Data;\nMissing;", opts, stopAt(2, 1, `Unknown name "Missing"`))
	checkMessagesWithOptions(t, "uses Data;\nvar a := ;", opts, stopAt(2, 10, "Expression expected"))
	checkMessagesWithOptions(t, "uses Data;\ntype T = class private F: Integer; procedure Q; end;", opts,
		privateMethodHint(2, 46, "Q"), privateFieldHint(2, 24, "F"), h1, h2,
		missingBody(2, 46, "T", "Q"), m1, m2)
	opts.DisableSymbolDictionaryDiagnostics = true
	checkMessagesWithOptions(t, "uses Data;", opts, m1, m2)
	if r := CompileWithOptions("uses Data;", opts); r.SemanticSuccessful || !r.HasFatalDiagnostics() {
		t.Fatalf("unit missing implementations accepted: %q", r.DiagnosticStrings())
	}
}

func TestCompile_PrivateMethodOverloads(t *testing.T) {
	for _, kind := range []string{"record", "class"} {
		t.Run(kind, func(t *testing.T) {
			base := "type T = " + kind + `
 private procedure M(i: Integer); overload; begin end;
 procedure M(s: String); overload; begin end;
 public procedure Run; begin `
			first, second := privateMethodHint(2, 20, "M"), privateMethodHint(3, 12, "M")
			for _, prefix := range []string{"", "Self."} {
				checkOrderedMessages(t, base+prefix+"M(1); end; end;", second)
				checkOrderedMessages(t, base+prefix+"M('s'); end; end;", first)
				bare := strings.Replace(base, "M(s: String)", "M", 1)
				for _, call := range []string{"M;", "M();"} {
					checkOrderedMessages(t, bare+prefix+call+" end; end;", first)
				}
			}
			checkMessagesWithOptions(t, base+"M(1); end; end;",
				Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: true})
		})
	}
}

// TStructuredTypeSymbol.DuckTypedMatchingMethod searches each overload,
// then recurses into the parent at cvPublic. TClassSymbol.AddInterface
// marks only the matching declaration as interfaced.
func TestCompile_PrivateMethodInterface(t *testing.T) {
	const source = `type I = interface procedure M(a: String); end;
type TObj = class(TObject, I)
 private procedure M(i: Integer); overload; begin end;
 procedure M(s: String); overload; begin end;
end;`
	checkOrderedMessages(t, source, privateMethodHint(3, 20, "M"))
	checkOrderedMessages(t, strings.Replace(source, "a: String", "a: Integer", 1), privateMethodHint(4, 12, "M"))
	checkOrderedMessages(t, strings.ReplaceAll(source, "; begin end;", ";"),
		privateMethodHint(3, 20, "M"), missingBody(3, 20, "TObj", "M"), missingBody(4, 12, "TObj", "M"))
	const inherited = `type I = interface procedure M; end;
type TBase = class
 private procedure M; begin end;
end;
type TChild = class(TBase, I) end;`
	checkOrderedMessages(t, inherited, syntaxAt(5, 28, `Missing matching method "M" for interface "I"`),
		privateMethodHint(3, 20, "M"))
	checkOrderedMessages(t, strings.Replace(inherited, "private ", "", 1))
	const implemented = `type I = interface procedure M; end;
type TBase = class(TObject, I)
 private procedure M; begin end;
end;
type TChild = class(TBase) end;`
	checkOrderedMessages(t, implemented)
}

func TestCompile_PrivateMethodTableOrder(t *testing.T) {
	const source = `type TAlpha = class
 private A: Integer;
 procedure Z;
end;
type TZulu = record
 private V: Integer;
 procedure B;
end;`
	// The dictionary iterates the tables backwards. Initialization walks
	// the tables forwards and sorts each type's missing bodies by position.
	checkOrderedMessages(t, source, privateFieldHint(6, 10, "V"), privateMethodHint(7, 12, "B"),
		privateMethodHint(3, 12, "Z"), privateFieldHint(2, 10, "A"),
		missingBody(3, 12, "TAlpha", "Z"), missingBody(7, 12, "TZulu", "B"))
	const reverse = `type TZulu = record
 private V: Integer;
 procedure B;
end;
type TAlpha = class
 private A: Integer;
 procedure Z;
end;`
	checkOrderedMessages(t, reverse, privateFieldHint(2, 10, "V"), privateMethodHint(3, 12, "B"),
		privateMethodHint(7, 12, "Z"), privateFieldHint(6, 10, "A"),
		missingBody(7, 12, "TAlpha", "Z"), missingBody(3, 12, "TZulu", "B"))
}
