package frontend

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

// DebugBreak reads no argument expression: even a valid expression where ')'
// belongs is a punctuation stop, before any unknown-name or operand diagnostics.
func TestCompile_DebugBreak(t *testing.T) {
	tests := []struct {
		name, source, want string
	}{
		{"bare", "DebugBreak;", ""},
		{"empty parentheses", "DebugBreak();", ""},
		{"bare EOF", "DebugBreak", ""},
		{"empty parentheses EOF", "DebugBreak()", ""},
		{"missing close", "DebugBreak(;", `Syntax Error: ")" expected [line: 1, column: 12]`},
		{"argument is not read", "DebugBreak(Unknown);", `Syntax Error: ")" expected [line: 1, column: 12]`},
		{"literal is not read", "DebugBreak(1);", `Syntax Error: ")" expected [line: 1, column: 12]`},
		{"comma", "DebugBreak(,);", `Syntax Error: ")" expected [line: 1, column: 12]`},
		{"EOF anchor", "DebugBreak(", `Syntax Error: ")" expected [line: 1, column: 11]`},
		{"comment EOF", "DebugBreak( {note}", `Syntax Error: ")" expected [line: 1, column: 11]`},
		{"comment newline", "DebugBreak( {note}\n;", `Syntax Error: ")" expected [line: 2, column: 1]`},
		{"stop hides later errors", "DebugBreak(Unknown);\nMissing;", `Syntax Error: ")" expected [line: 1, column: 12]`},
		{"earlier error survives", "var I: Integer; I := 'x';\nDebugBreak(;", "Syntax Error: Incompatible types: Cannot assign \"String\" to \"Integer\" [line: 1, column: 22]\nSyntax Error: \")\" expected [line: 2, column: 12]"},
		{"ordinary call unchanged", "procedure F(X: Integer); begin end;\nF(;", `Syntax Error: Expression expected [line: 2, column: 3]`},
		{"no value", "PrintLn(DebugBreak);", `Syntax Error: Expression expected [line: 1, column: 19]`},
		{"no explicit value", "PrintLn(DebugBreak());", `Syntax Error: Expression expected [line: 1, column: 21]`},
		{"initializer has no value", "var X := DebugBreak;", `Syntax Error: Expression expected [line: 1, column: 20]`},
		{"constant recovery", "const X = DebugBreak;", `Syntax Error: Expression expected [line: 1, column: 21]`},
		{"typed constant recovery", "const X: Variant = DebugBreak;", `Syntax Error: Expression expected [line: 1, column: 30]`},
		{"constant stays defined during recovery", "const X = DebugBreak; PrintLn(X);", `Syntax Error: Expression expected [line: 1, column: 21]`},
		{"binary constant recovery", "const X = DebugBreak + 1; PrintLn(X);", `Syntax Error: Expression expected [line: 1, column: 22]`},
		{"unary constant recovery", "const X = -DebugBreak; PrintLn(X);", `Syntax Error: Expression expected [line: 1, column: 22]`},
		{"grouped statement has no value", "(DebugBreak);", `Syntax Error: Expression expected [line: 1, column: 12]`},
		{"grouped explicit statement has no value", "(DebugBreak());", `Syntax Error: Expression expected [line: 1, column: 14]`},
		{"nested grouped statement has no value", "((DebugBreak));", `Syntax Error: Expression expected [line: 1, column: 13]`},
		{"address punctuation stop", "var P := @DebugBreak(1);", `Syntax Error: ")" expected [line: 1, column: 22]`},
		{"no address", "var P := @DebugBreak;", "Syntax Error: Expression expected [line: 1, column: 21]\nSyntax Error: unexpected \"@\" [line: 1, column: 10]"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Compile(tt.source, "<test>", semantic.HintsLevelDisabled)
			if got := strings.Join(result.DiagnosticStrings(), "\n"); got != tt.want {
				t.Fatalf("got %q; want %q", got, tt.want)
			}
		})
	}
}

func TestCompile_DebugBreakCaseHintBeforeStop(t *testing.T) {
	result := Compile("debugbreak(;", "<test>", semantic.HintsLevelPedantic)
	want := "Hint: \"debugbreak\" does not match case of declaration (\"DebugBreak\") [line: 1, column: 1]\nSyntax Error: \")\" expected [line: 1, column: 12]"
	if got := strings.Join(result.DiagnosticStrings(), "\n"); got != want {
		t.Fatalf("got %q; want %q", got, want)
	}
}

// CheckSpecialNameCase precedes the DebugBreak punctuation check in
// ReadSpecialFunction. The call consumes no argument, even when nested.
func TestCompile_DebugBreakReachedHints(t *testing.T) {
	const casing = `"debugbreak" does not match case of declaration ("DebugBreak")`
	const closeParen = `")" expected`
	for _, tt := range []struct {
		name  string
		level semantic.HintsLevel
	}{
		{"pedantic", semantic.HintsLevelPedantic},
		{"strict", semantic.HintsLevelStrict},
		{"normal", semantic.HintsLevelNormal},
		{"disabled", semantic.HintsLevelDisabled},
	} {
		t.Run(tt.name, func(t *testing.T) {
			opts := Options{HintsLevel: tt.level}
			for _, prefix := range []string{"", "PrintLn("} {
				var want []expectedMessage
				if tt.level == semantic.HintsLevelPedantic {
					want = append(want, hintAt(1, len(prefix)+1, casing))
				}
				want = append(want, stopAt(1, len(prefix)+12, closeParen))
				checkMessagesWithOptions(t, prefix+"debugbreak(;", opts, want...)
			}
			checkMessagesWithOptions(t, diagnosticFixture(t, "FailureScripts", "debugbreak"), opts, stopAt(3, 12, closeParen))
		})
	}

	for _, tt := range []struct {
		name, source string
		want         []expectedMessage
	}{
		{"canonical", "PrintLn(DebugBreak(;", []expectedMessage{stopAt(1, 20, closeParen)}},
		{"comment and newline", "PrintLn(\n  debugbreak {note}\n  ( {more}\n  ;", []expectedMessage{hintAt(2, 3, casing), stopAt(4, 3, closeParen)}},
		{"EOF", "PrintLn(debugbreak(", []expectedMessage{hintAt(1, 9, casing), stopAt(1, 19, closeParen)}},
		{"EOF with comment", "PrintLn(debugbreak( {note}\n", []expectedMessage{hintAt(1, 9, casing), stopAt(1, 19, closeParen)}},
		{"nested sibling", "PrintLn(1, PrintLn(debugbreak(;", []expectedMessage{hintAt(1, 20, casing), stopAt(1, 31, closeParen)}},
		{"earlier argument", "PrintLn(1+'x', debugbreak(;", []expectedMessage{
			syntaxAt(1, 10, "Invalid Operands"), hintAt(1, 16, casing), stopAt(1, 27, closeParen),
		}},
		{"earlier call", "PrintLn(abs(2), debugbreak(; Later;", []expectedMessage{
			hintAt(1, 9, `"abs" does not match case of declaration ("Abs")`), hintAt(1, 17, casing), stopAt(1, 28, closeParen),
		}},
		{"earlier stop", "PrintLn(Unknown, debugbreak(;", []expectedMessage{stopAt(1, 9, `Unknown name "Unknown"`)}},
		{"missing member", "Default.Low(debugbreak(;", []expectedMessage{stopAt(1, 9, `Unknown name "Default.Low"`)}},
		{"unreached argument", "PrintLn(debugbreak(, Unknown);", []expectedMessage{hintAt(1, 9, casing), stopAt(1, 20, closeParen)}},
		{"intervening hint", "PrintLn(debugbreak({$HINT 'seen'}; {$HINT 'late'}", []expectedMessage{
			hintAt(1, 9, casing), hintAt(1, 22, "seen"), stopAt(1, 34, closeParen),
		}},
		{"directive before EOF", "PrintLn(debugbreak({$HINT 'seen'}", []expectedMessage{
			hintAt(1, 9, casing), hintAt(1, 22, "seen"), stopAt(1, 19, closeParen),
		}},
		{"warning before EOF", "PrintLn(debugbreak(\n{$WARNING 'seen'}", []expectedMessage{
			hintAt(1, 9, casing), warningAt(2, 3, "seen"), stopAt(1, 19, closeParen),
		}},
		{"error before EOF", "PrintLn(debugbreak({$ERROR 'seen'}", []expectedMessage{
			hintAt(1, 9, casing), {line: 1, column: 22, text: "seen", directive: true}, stopAt(1, 19, closeParen),
		}},
		{"error then reached hint", "PrintLn(1+'x', debugbreak({$HINT 'seen'}; {$HINT 'late'}", []expectedMessage{
			syntaxAt(1, 10, "Invalid Operands"), hintAt(1, 16, casing), hintAt(1, 29, "seen"), stopAt(1, 41, closeParen),
		}},
		{"error then reached warning", "PrintLn(1+'x', debugbreak(\n{$WARNING 'seen'}\n; {$HINT 'late'}", []expectedMessage{
			syntaxAt(1, 10, "Invalid Operands"), hintAt(1, 16, casing), warningAt(2, 3, "seen"), stopAt(3, 1, closeParen),
		}},
		{"error then directive before EOF", "PrintLn(1+'x', debugbreak({$HINT 'seen'}", []expectedMessage{
			syntaxAt(1, 10, "Invalid Operands"), hintAt(1, 16, casing), hintAt(1, 29, "seen"), stopAt(1, 26, closeParen),
		}},
		{"pending forward", "procedure F; forward;\nPrintLn(debugbreak(;\nMissing;", []expectedMessage{hintAt(2, 9, casing), stopAt(2, 20, closeParen)}},
		{"grouped", "PrintLn((debugbreak(;", []expectedMessage{hintAt(1, 10, casing), stopAt(1, 21, closeParen)}},
		{"operand", "PrintLn(1+debugbreak(;", []expectedMessage{hintAt(1, 11, casing), stopAt(1, 22, closeParen)}},
		{"array element", "PrintLn([debugbreak({$HINT 'seen'};", []expectedMessage{
			hintAt(1, 10, casing), hintAt(1, 23, "seen"), stopAt(1, 35, closeParen),
		}},
		{"second element", "PrintLn([1, debugbreak(;", []expectedMessage{hintAt(1, 13, casing), stopAt(1, 24, closeParen)}},
		{"earlier element stops", "PrintLn([Unknown, debugbreak(;", []expectedMessage{stopAt(1, 10, `Unknown name "Unknown"`)}},
		{"invalid array", "PrintLn([1, );", []expectedMessage{stopAt(1, 13, "Expression expected")}},
		{"address", "PrintLn(@debugbreak({$HINT 'seen'};", []expectedMessage{
			hintAt(1, 10, casing), hintAt(1, 23, "seen"), stopAt(1, 35, closeParen),
		}},
		{"address EOF", "PrintLn(@debugbreak(", []expectedMessage{hintAt(1, 10, casing), stopAt(1, 20, closeParen)}},
		{"unreached operator", "PrintLn('bad'*debugbreak(;", []expectedMessage{hintAt(1, 15, casing), stopAt(1, 26, closeParen)}},
		{"stopped left operand", "PrintLn(Unknown+debugbreak(;", []expectedMessage{stopAt(1, 9, `Unknown name "Unknown"`)}},
		{"two intrinsics", "PrintLn(debugbreak(), debugbreak(;", []expectedMessage{
			hintAt(1, 9, casing), syntaxAt(1, 21, "Expression expected"), hintAt(1, 23, casing), stopAt(1, 34, closeParen),
		}},
		{"completed intrinsic", "PrintLn(debugbreak());", []expectedMessage{hintAt(1, 9, casing), syntaxAt(1, 21, "Expression expected")}},
	} {
		t.Run(tt.name, func(t *testing.T) { checkOrderedMessages(t, tt.source, tt.want...) })
	}
	checkMessagesWithOptions(t, "PrintLn(debugbreak(;", Options{SkipTypeCheck: true, HintsLevel: semantic.HintsLevelPedantic},
		stopAt(1, 20, closeParen))
}

func TestCompile_DebugBreakFixture(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "fixtures", "FailureScripts", "debugbreak")
	source, err := os.ReadFile(path + ".pas")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile(path + ".txt")
	if err != nil {
		t.Fatal(err)
	}
	result := Compile(string(source), path+".pas", semantic.HintsLevelPedantic)
	if got := strings.Join(result.DiagnosticStrings(), "\n"); got != strings.TrimSpace(string(want)) {
		t.Fatalf("got %q; want %q", got, want)
	}
}
