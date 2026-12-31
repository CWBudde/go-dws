package frontend

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func privateMethodHint(line, column int, name string) expectedMessage {
	return hintAt(line, column, fmt.Sprintf("Private method %q declared but never used", name))
}

func missingBody(line, column int, owner, name string) expectedMessage {
	return syntaxAt(line, column, fmt.Sprintf("Method %q of class %q not implemented", name, owner))
}

// dwsCompiler.pas:1731–1741 checks the completed program's dictionary
// before initializing the tables. Only a stop skips those two steps.
func TestCompile_PrivateTiming(t *testing.T) {
	const (
		field     = "type TObj = class\n private F: Integer;\nend;"
		method    = "type TObj = class\n private procedure M; begin end;\nend;"
		overloads = `type TObj = class
 private procedure M(i: Integer); overload; begin end;
 procedure M(s: String); overload; begin end;
end;`
		implemented = `type I = interface procedure M; end;
type TObj = class(TObject,I)
 private procedure M; begin end;
 procedure N; begin end;
end;`
		recoverable = "\nvar i: Integer;\ni := 'a';"
		pending     = "\ntype TPending = class procedure P; end;"
	)
	for _, tt := range []struct {
		name, source string
		hints        []expectedMessage
	}{
		{"field", field, []expectedMessage{privateFieldHint(2, 10, "F")}},
		{"method", method, []expectedMessage{privateMethodHint(2, 20, "M")}},
		{"overloads", overloads, []expectedMessage{privateMethodHint(2, 20, "M"), privateMethodHint(3, 12, "M")}},
		{"interface", implemented, []expectedMessage{privateMethodHint(4, 12, "N")}},
	} {
		for _, kind := range []string{"class", "record"} {
			if kind == "record" && tt.name == "interface" {
				continue
			}
			t.Run(kind+"/"+tt.name, func(t *testing.T) {
				source := strings.Replace(tt.source, "class", kind, 1)
				last := strings.Count(source, "\n") + 1
				mismatch := syntaxAt(last+2, 6, `Incompatible types: Cannot assign "String" to "Integer"`)
				body := missingBody(last+3, 33, "TPending", "P")
				want := append([]expectedMessage{mismatch}, tt.hints...)
				checkOrderedMessages(t, source, tt.hints...)
				checkOrderedMessages(t, source+recoverable, want...)
				checkOrderedMessages(t, source+recoverable+pending, append(want, body)...)
				checkMessagesWithOptions(t, source+recoverable+pending,
					Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: true}, mismatch, body)
				checkOrderedMessages(t, source+recoverable+pending+"\nMissing;",
					mismatch, stopAt(last+4, 1, `Unknown name "Missing"`))
				checkOrderedMessages(t, source+pending+"\nvar a := ;", stopAt(last+2, 10, "Expression expected"))
				checkOrderedMessages(t, source+pending+"\n{$FATAL 'stop'}", fatalAt(last+2, 3, "stop"))
				checkOrderedMessages(t, source+pending, append(tt.hints, missingBody(last+1, 33, "TPending", "P"))...)
			})
		}
	}
}

func TestCompile_PrivateTimingMissingImplementations(t *testing.T) {
	const source = `type I = interface procedure M; end;
type TObj = class(TObject,I)
 private procedure M;
 procedure N;
end;
type TRec = record
 private F: Integer;
 procedure Z(s: String); overload;
 procedure Z(i: Integer); overload;
end;`
	checkOrderedMessages(t, source,
		privateMethodHint(8, 12, "Z"), privateMethodHint(9, 12, "Z"),
		privateFieldHint(7, 10, "F"), privateMethodHint(4, 12, "N"),
		missingBody(3, 20, "TObj", "M"), missingBody(4, 12, "TObj", "N"),
		missingBody(8, 12, "TRec", "Z"), missingBody(9, 12, "TRec", "Z"))
	const field = "type TObj = class\n private F: Integer;\nend;\n"
	checkOrderedMessages(t, field+"procedure P; forward;", privateFieldHint(2, 10, "F"),
		syntaxAt(4, 11, `The function "P" was forward declared but not implemented`))
}

func TestCompile_PrivateTimingAmbiguousDeclaration(t *testing.T) {
	for _, kind := range []string{"record", "class"} {
		const members = `
 private F: Integer;
 procedure M; overload;
 procedure M; overload;
end;`
		source := "type T = " + kind + members
		conflict := syntaxAt(4, 2, `Overload of "M" will be ambiguous with a previously declared version`)
		checkOrderedMessages(t, source, conflict, privateMethodHint(3, 12, "M"), privateMethodHint(4, 12, "M"),
			privateFieldHint(2, 10, "F"), missingBody(3, 12, "T", "M"), missingBody(4, 12, "T", "M"))
		checkOrderedMessages(t, source+"\nMissing;", conflict, stopAt(6, 1, `Unknown name "Missing"`))
	}
}

// A property access checks the receiver now. Checking for a setter body
// must wait until all implementations have been read.
func TestCompile_PrivateTimingForwardSetter(t *testing.T) {
	const source = `type T = class
 private F: Integer; procedure SetV(v: Integer);
 public property P: Integer write SetV;
end;
T.P := 1; `
	write := syntaxAt(5, 3, "Write access of property should be a static method")
	receiver := syntaxAt(5, 3, "Class method or constructor expected")
	unused := privateFieldHint(2, 10, "F")
	checkOrderedMessages(t, source, write, receiver, unused, missingBody(2, 32, "T", "SetV"))
	checkOrderedMessages(t, source+"Missing;", write, receiver, stopAt(5, 11, `Unknown name "Missing"`))
	checkOrderedMessages(t, source+"var a := ;", write, receiver, stopAt(5, 20, "Expression expected"))
	checkOrderedMessages(t, source+"procedure T.SetV(v: Integer); begin end;", write, receiver, unused)
}

// FindStructMember returns the resolved symbol alongside a visibility error.
// In contrast, a recovered method body has no suDeclaration to hint about.
func TestCompile_PrivateTimingRecovery(t *testing.T) {
	const source = `type T = class
 private F, Unused: Integer;
 procedure M; begin end;
end;
`
	unused, field, method := privateFieldHint(2, 13, "Unused"), privateFieldHint(2, 10, "F"), privateMethodHint(3, 12, "M")
	checkOrderedMessages(t, source+"procedure T.Bogus; begin end;",
		syntaxAt(5, 13, `"Bogus" is not a method of class "T"`), unused, method, field)
	for _, tt := range []struct {
		expr   string
		column int
	}{
		{"var o := T.Create; o.F := 1;", 22},
		{"var o := T.Create; PrintLn(o.F);", 30},
		{"type A = class(T) procedure P; begin F := 1; end; end;", 38},
		{"type A = class(T) procedure P; begin PrintLn(F); end; end;", 46},
	} {
		checkOrderedMessages(t, source+tt.expr, syntaxAt(5, tt.column, `Member symbol "F" is not visible from this scope`), unused, method)
	}
	for _, call := range []string{"o.M;", "o.M();"} {
		checkOrderedMessages(t, source+"var o := T.Create; "+call,
			syntaxAt(5, 22, `Member symbol "M" is not visible from this scope`), unused, field)
	}
	for _, call := range []string{"M();", "Self.M();", "Self.M;", "M;"} {
		checkOrderedMessages(t, strings.TrimSuffix(source, "end;\n")+" public procedure P; begin "+call+" end; end;", unused, field)
	}
	for _, call := range []string{"M();", "Self.M();", "Self.M;", "M;"} {
		identColumn := 38
		if strings.HasPrefix(call, "Self.") {
			identColumn += 5
		}
		checkOrderedMessages(t, source+"type A = class(T) procedure P; begin "+call+" end; end;",
			syntaxAt(5, identColumn, `Member symbol "M" is not visible from this scope`), unused, field)
	}
}

func TestCompile_PrivateTimingOverloadsFixture(t *testing.T) {
	source := diagnosticFixture(t, "OverloadsFail", "overloads_not_implem")
	want := []expectedMessage{
		privateFieldHint(4, 5, "F"),
		missingBody(6, 17, "TTest", "Create"),
		missingBody(7, 14, "TTest", "Exec"),
		missingBody(8, 14, "TTest", "Match"),
		missingBody(9, 14, "TTest", "Match"),
		missingBody(10, 20, "TTest", "Match"),
		missingBody(11, 20, "TTest", "Match"),
	}
	checkOrderedMessages(t, source, want...)
	checkMessagesWithOptions(t, source,
		Options{HintsLevel: semantic.HintsLevelPedantic, DisableSymbolDictionaryDiagnostics: true}, want[1:]...)
}

// HintIfUnused uses AddCompilerHintFmt's default hlNormal. HINTS directives
// affect the message list at emission, even at the very end of the source.
func TestCompile_PrivateTimingDirectives(t *testing.T) {
	const source = "type TObj = class\n private F: Integer; procedure M; begin end;\nend;\n"
	hints := []expectedMessage{privateMethodHint(2, 32, "M"), privateFieldHint(2, 10, "F")}
	for _, level := range []semantic.HintsLevel{semantic.HintsLevelNormal, semantic.HintsLevelStrict, semantic.HintsLevelPedantic} {
		opts := Options{HintsLevel: level}
		checkMessagesWithOptions(t, source, opts, hints...)
		checkMessagesWithOptions(t, source+"{$HINTS OFF}", opts)
		checkMessagesWithOptions(t, "{$HINTS OFF}"+source+"{$HINTS ON}", opts, hints...)
		checkMessagesWithOptions(t, "{$HINTS OFF}"+source+"{$HINTS NORMAL}", opts, hints...)
	}
	checkMessagesWithOptions(t, source, Options{HintsLevel: semantic.HintsLevelDisabled})
	checkOrderedMessages(t, source+"{$HINT 'earlier'}", append([]expectedMessage{hintAt(4, 3, "earlier")}, hints...)...)
	checkOrderedMessages(t, source+"{$ERROR 'earlier'}",
		append([]expectedMessage{{text: "earlier", line: 4, column: 3, directive: true}}, hints...)...)
}
