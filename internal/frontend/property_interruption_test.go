package frontend

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

const (
	propertyCloser = `")" expected`
	propertySemi   = `";" expected`
)

func bracketsAt(line, column int, name string) expectedMessage {
	return hintAt(line, column, `Property "`+name+`" reintroduced a method, you should remove empty brackets ()`)
}

func reintroducedPrefix(t *testing.T) string {
	t.Helper()
	prefix, _, ok := strings.Cut(diagnosticFixture(t, "FailureScripts", "property_reintroduce2"), "var a :=")
	if !ok {
		t.Fatal("fixture no longer has the declaration under test")
	}
	return prefix
}

// ReadPropertyExpr tests for an immediate ')' and leaves a mismatch unread.
// The declaration, statement loop or enclosing argument reader sees that same
// token. In particular a declaration's missing semicolon is recoverable.
func TestCompile_InterruptedPropertyRead(t *testing.T) {
	prefix := reintroducedPrefix(t)
	hint := bracketsAt(10, 17, "Prop2")
	integer := []expectedMessage{hint, syntaxAt(10, 18, propertyCloser), syntaxAt(10, 18, propertySemi), stopAt(10, 18, `Unexpected "Integer Literal"`)}
	for _, tt := range []struct {
		name, source string
		want         []expectedMessage
	}{
		{"fixture", "var a := t.Prop2(;", []expectedMessage{hint, syntaxAt(10, 18, propertyCloser)}},
		{"closed", "var a := t.Prop2();", []expectedMessage{hint}},
		{"unconsumed integer", "var a := t.Prop2(1;", integer},
		{"unconsumed integer with closer", "var a := t.Prop2(1); {$HINT 'late'}", integer},
		{"unconsumed expression with closer", "var a := t.Prop2(1 + Missing); Later;", integer},
		{"unconsumed expression", "var a := t.Prop2(1 + Missing; Later;", integer},
		{"unconsumed name", "var a := t.Prop2(Missing; Later;", []expectedMessage{
			hint, syntaxAt(10, 18, propertyCloser), syntaxAt(10, 18, propertySemi), stopAt(10, 18, `Unknown name "Missing"`),
		}},
		{"late directive", "var a := t.Prop2(1 {$HINT 'late'}; Missing;", integer},
		{"late fatal", "var a := t.Prop2(1; {$FATAL 'late'}", integer},
		{"EOF", "var a := t.Prop2(", []expectedMessage{hint, syntaxAt(10, 17, propertyCloser), syntaxAt(10, 17, propertySemi)}},
		{"directive before EOF", "var a := t.Prop2({$HINT 'seen'}", []expectedMessage{
			hint, hintAt(10, 20, "seen"), syntaxAt(10, 17, propertyCloser), syntaxAt(10, 17, propertySemi),
		}},
		{"nested directive before EOF", "PrintLn(t.Prop2({$HINT 'seen'}", []expectedMessage{
			bracketsAt(10, 16, "Prop2"), hintAt(10, 19, "seen"), syntaxAt(10, 16, propertyCloser), stopAt(10, 16, propertyCloser),
		}},
		{"EOF after comment", "var a := t.Prop2( {note}\n ", []expectedMessage{hint, syntaxAt(10, 17, propertyCloser), syntaxAt(10, 17, propertySemi)}},
		{"root end", "var a := t.Prop2(end;\nMissing;", []expectedMessage{
			hint, syntaxAt(10, 18, propertyCloser), syntaxAt(10, 18, propertySemi),
			syntaxAt(10, 18, "Unexpected END"), stopAt(11, 1, `Unknown name "Missing"`),
		}},
		{"block end", "begin var a := t.Prop2( end;", []expectedMessage{
			bracketsAt(10, 23, "Prop2"), syntaxAt(10, 25, propertyCloser), syntaxAt(10, 25, propertySemi),
		}},
		{"block integer", "begin var a := t.Prop2(1; end;", []expectedMessage{
			bracketsAt(10, 23, "Prop2"), syntaxAt(10, 24, propertyCloser), syntaxAt(10, 24, propertySemi),
			stopAt(10, 24, `"end" expected but "Integer Literal" found`),
		}},
		{"recover before directive", "var a := t.Prop2(;\n{$HINT 'later'}\nPrintLn(a); Missing;", []expectedMessage{
			hint, syntaxAt(10, 18, propertyCloser), hintAt(11, 3, "later"), stopAt(12, 13, `Unknown name "Missing"`),
		}},
		{"fatal after recovery", "var a := t.Prop2(; {$FATAL 'later'}", []expectedMessage{
			hint, syntaxAt(10, 18, propertyCloser), fatalAt(10, 22, "later"),
		}},
		{"recover before forward check", "procedure Pending; forward;\nvar a := t.Prop2(;", []expectedMessage{
			bracketsAt(11, 17, "Prop2"), syntaxAt(11, 18, propertyCloser), syntaxAt(10, 11, `The function "Pending" was forward declared but not implemented`),
		}},
		{"enclosing group", "var a := (t.Prop2(;\nMissing;", []expectedMessage{
			bracketsAt(10, 18, "Prop2"), syntaxAt(10, 19, propertyCloser), stopAt(10, 19, propertyCloser),
		}},
		{"one apparent closer", "PrintLn(t.Prop2(1);", []expectedMessage{
			bracketsAt(10, 16, "Prop2"), syntaxAt(10, 17, propertyCloser), stopAt(10, 17, propertyCloser),
		}},
		{"discarded call", "PrintLn(t.Prop2(;\n{$HINT 'late'} Missing;", []expectedMessage{
			bracketsAt(10, 16, "Prop2"), syntaxAt(10, 17, propertyCloser), stopAt(10, 17, propertyCloser),
		}},
		{"discarded call before integer", "PrintLn(t.Prop2(1; Later;", []expectedMessage{
			bracketsAt(10, 16, "Prop2"), syntaxAt(10, 17, propertyCloser), stopAt(10, 17, propertyCloser),
		}},
		{"fully parsed outer call", "PrintLn(t.Prop2(1), Missing); {$HINT 'late'}", []expectedMessage{
			bracketsAt(10, 16, "Prop2"), syntaxAt(10, 17, propertyCloser), stopAt(10, 17, propertyCloser),
		}},
		{"discarded call at EOF", "PrintLn(t.Prop2(", []expectedMessage{
			bracketsAt(10, 16, "Prop2"), syntaxAt(10, 16, propertyCloser), stopAt(10, 16, propertyCloser),
		}},
		{"prior argument", "PrintLn(1+'x', t.Prop2(;\nLater;", []expectedMessage{
			syntaxAt(10, 10, "Invalid Operands"), bracketsAt(10, 23, "Prop2"),
			syntaxAt(10, 24, propertyCloser), stopAt(10, 24, propertyCloser),
		}},
		{"prior stop", "PrintLn(Missing, t.Prop2(;", []expectedMessage{stopAt(10, 9, `Unknown name "Missing"`)}},
		{"ordinary property", "var a := t.Prop1(1; Later;", []expectedMessage{stopAt(10, 17, "Not a method")}},
		{"ordinary call", "var a := Internal.Abs(1; Later;", []expectedMessage{stopAt(10, 24, propertyCloser)}},
	} {
		t.Run(tt.name, func(t *testing.T) { checkOrderedMessages(t, prefix+tt.source, tt.want...) })
	}
	checkMessagesWithOptions(t, prefix+"var a := t.Prop2(1;", Options{HintsLevel: semantic.HintsLevelDisabled}, integer[1:]...)
}

func TestCompile_InterruptedPropertyParseOnly(t *testing.T) {
	prefix := reintroducedPrefix(t) + "var a := t.Prop2("
	opts := Options{SkipTypeCheck: true, HintsLevel: semantic.HintsLevelPedantic}
	checkMessagesWithOptions(t, prefix+";", opts, stopAt(10, 18, "Expression expected"))
	checkMessagesWithOptions(t, prefix+"1;", opts, stopAt(10, 19, propertyCloser))
	checkMessagesWithOptions(t, prefix, opts, stopAt(10, 17, "Expression expected"), syntaxAt(10, 17, propertySemi))
	checkMessagesWithOptions(t, prefix+"end;", opts, stopAt(10, 18, "Expression expected"),
		syntaxAt(10, 18, propertySemi), syntaxAt(10, 18, "Unexpected END"))
}

func TestCompile_InterruptedMethodProperty(t *testing.T) {
	const prefix = `type T = class F: Integer; property P: Integer read F reintroduce; end;
type U = class(T) procedure Run; end;
procedure U.Run;
begin
`
	for _, receiver := range []string{"", "Self.", "inherited "} {
		t.Run(receiver+"P", func(t *testing.T) {
			decl := prefix + "var a := " + receiver + "P("
			pos := len(receiver) + 11
			hint := bracketsAt(5, pos, "P")
			checkOrderedMessages(t, decl+";\nPrintLn(a); Missing;\nend;",
				hint, syntaxAt(5, pos+1, propertyCloser), stopAt(6, 13, `Unknown name "Missing"`))
			checkOrderedMessages(t, decl+"1; {$HINT 'late'}\nend;",
				hint, syntaxAt(5, pos+1, propertyCloser), syntaxAt(5, pos+1, propertySemi),
				stopAt(5, pos+1, `"ensure" or "end" expected but "Integer Literal" found`))
			checkOrderedMessages(t, decl+"1); {$HINT 'late'}\nend;",
				hint, syntaxAt(5, pos+1, propertyCloser), syntaxAt(5, pos+1, propertySemi),
				stopAt(5, pos+1, `"ensure" or "end" expected but "Integer Literal" found`))
			checkOrderedMessages(t, prefix+"PrintLn("+receiver+"P(1), Missing);\nend;",
				bracketsAt(5, pos-1, "P"), syntaxAt(5, pos, propertyCloser), stopAt(5, pos, propertyCloser))
			checkOrderedMessages(t, prefix+"PrintLn("+receiver+"P(;\nend;",
				bracketsAt(5, pos-1, "P"), syntaxAt(5, pos, propertyCloser), stopAt(5, pos, propertyCloser))
			checkMessagesWithOptions(t, decl+"\nend;", Options{DisableSymbolDictionaryDiagnostics: true, HintsLevel: semantic.HintsLevelPedantic},
				hint, syntaxAt(6, 1, propertyCloser), syntaxAt(6, 1, propertySemi))
			checkOrderedMessages(t, decl+"\nend;", hint, syntaxAt(6, 1, propertyCloser), syntaxAt(6, 1, propertySemi),
				hintAt(5, 5, `Variable "a" declared but not used`))
			checkOrderedMessages(t, decl+"{$FATAL 'inside'}", hint, fatalAt(5, pos+3, "inside"))
			checkOrderedMessages(t, prefix+"F := "+receiver+"P(\nend;",
				bracketsAt(5, pos-4, "P"), syntaxAt(6, 1, propertyCloser))
			checkMessagesWithOptions(t, decl+";\nend;", Options{SkipTypeCheck: true}, stopAt(5, pos+1, "Expression expected"))
		})
	}
}
