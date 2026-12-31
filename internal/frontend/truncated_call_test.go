package frontend

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

// ReadName binds the unit member before ReadArguments can reach a stop.
// Only arguments of a successfully bound callee can contribute diagnostics.
func TestCompile_TruncatedQualifiedCall(t *testing.T) {
	unknown := stopAt(1, 9, `Unknown name "Default.Low"`)
	for _, tt := range []struct {
		name, source string
		want         []expectedMessage
	}{
		{"missing member", "Default.Low(;", []expectedMessage{unknown}},
		{"complete control", "Default.Low(Integer);", []expectedMessage{unknown}},
		{"at EOF", "Default.Low(", []expectedMessage{unknown}},
		{"at end", "begin Default.Low( end;", []expectedMessage{stopAt(1, 15, unknown.text)}},
		{"unknown argument", "Default.Low(Unknown, ; Later;", []expectedMessage{unknown}},
		{"completed argument has error", "Default.Low(12+'x' 1);", []expectedMessage{unknown}},
		{"late hint", "Default.Low({$HINT 'late'};", []expectedMessage{unknown}},
		{"late fatal", "Default.Low({$FATAL 'late'}", []expectedMessage{unknown}},
		{"prior hint", "{$HINT 'early'}\nDefault.Low(1 {$HINT 'late'} 2);", []expectedMessage{hintAt(1, 3, "early"), stopAt(2, 9, unknown.text)}},
		{"pending forward", "procedure F; forward;\nDefault.Low(Unknown, ; Later;", []expectedMessage{stopAt(2, 9, unknown.text)}},
		{"prior error", "var I: Integer; I := 'x';\nDefault.Low(Unknown 1);", []expectedMessage{
			syntaxAt(1, 22, `Incompatible types: Cannot assign "String" to "Integer"`), stopAt(2, 9, unknown.text),
		}},
		{"case", "default.lOW(Unknown 1);", []expectedMessage{
			hintAt(1, 1, `"default" does not match case of declaration ("Default")`), stopAt(1, 9, `Unknown name "Default.lOW"`),
		}},
		{"line break", "Default. {note}\nLow(Unknown, ;", []expectedMessage{stopAt(2, 1, unknown.text)}},
		{"initializer", "var X := Default.Low(;", []expectedMessage{stopAt(1, 18, unknown.text)}},
		{"nested", "PrintLn(Default.Low(;", []expectedMessage{stopAt(1, 17, unknown.text)}},
		{"nested identifier", "PrintLn(Internal.Missing(;", []expectedMessage{stopAt(1, 18, `Unknown name "Internal.Missing"`)}},
		{"nested group", "PrintLn((Default.Low(;", []expectedMessage{stopAt(1, 18, unknown.text)}},
		{"nested operand", "PrintLn(1+Default.Low(;", []expectedMessage{stopAt(1, 19, unknown.text)}},
		{"nested argument", "PrintLn(Default.Low(Unknown 1);", []expectedMessage{stopAt(1, 17, unknown.text)}},
		{"grouped callee", "PrintLn((Default.Low)(1 2);", []expectedMessage{stopAt(1, 18, unknown.text)}},
		{"wrong unit", "System.Abs(;", []expectedMessage{stopAt(1, 8, `Unknown name "System.Abs"`)}},
		{"known member", "Default.PrintLn(;", []expectedMessage{stopAt(1, 17, "Expression expected")}},
		{"known spelling", "default.println(;", []expectedMessage{
			hintAt(1, 1, `"default" does not match case of declaration ("Default")`), stopAt(1, 17, "Expression expected"),
		}},
		{"known completed argument", "Default.PrintLn(12+'x' 1);", []expectedMessage{syntaxAt(1, 19, "Invalid Operands"), stopAt(1, 24, `")" expected`)}},
		{"known stopped argument", "Internal.Abs(Missing, ;", []expectedMessage{stopAt(1, 14, `Unknown name "Missing"`)}},
		{"skip overload", "Internal.Abs(1,2 3);", []expectedMessage{stopAt(1, 18, `")" expected`)}},
		{"enumeration", diagnosticFixture(t, "FailureScripts", "enums8"), []expectedMessage{stopAt(3, 19, `There is no accessible method with name "low" for type TElement`)}},
	} {
		t.Run(tt.name, func(t *testing.T) { checkOrderedMessages(t, tt.source, tt.want...) })
	}
	t.Run("parse only", func(t *testing.T) {
		checkMessagesWithOptions(t, "Default.Low(;", Options{SkipTypeCheck: true}, stopAt(1, 13, "Expression expected"))
	})
}

func TestCompile_TruncatedCallClosers(t *testing.T) {
	// ReadArguments requires the closing parenthesis even when the next
	// token closes the block. The EOF anchor is the last token consumed.
	const closer = `")" expected`
	for _, tt := range []struct {
		source string
		want   []expectedMessage
	}{
		{"begin Internal.Abs(123 {$HINT 'early'} end; {$HINT 'late'} PrintLn('REACHED');", []expectedMessage{
			hintAt(1, 26, "early"), stopAt(1, 40, closer),
		}},
		{"begin PrintLn(1 end;", []expectedMessage{stopAt(1, 17, closer)}},
		{"var x:=1; begin PrintLn(x end;", []expectedMessage{stopAt(1, 27, closer)}},
		{"var x:=1; begin Internal.Abs(x end;", []expectedMessage{stopAt(1, 32, closer)}},
		{"var x:=1; PrintLn(x", []expectedMessage{stopAt(1, 19, closer)}},
		{"var x:=1; PrintLn(x {$HINT 'seen'}", []expectedMessage{hintAt(1, 23, "seen"), stopAt(1, 19, closer)}},
		{"PrintLn(1 {$HINT 'seen'}", []expectedMessage{hintAt(1, 13, "seen"), stopAt(1, 9, closer)}},
		{"var x:=1; begin PrintLn(x); end; {$HINT 'later'}", []expectedMessage{hintAt(1, 36, "later")}},
	} {
		checkOrderedMessages(t, tt.source, tt.want...)
	}
	const source = "default.println({$HINT 'seen'}"
	stop := stopAt(1, 16, "Expression expected")
	seen := hintAt(1, 19, "seen")
	checkOrderedMessages(t, source, hintAt(1, 1, `"default" does not match case of declaration ("Default")`), seen, stop)
	checkMessagesWithOptions(t, source, Options{SkipTypeCheck: true, HintsLevel: semantic.HintsLevelPedantic}, seen, stop)
	checkOrderedMessages(t, "Default.Low({$HINT 'late'}", stopAt(1, 9, `Unknown name "Default.Low"`))
	checkOrderedMessages(t, "PrintLn([Default.Low({$HINT 'late'};", stopAt(1, 18, `Unknown name "Default.Low"`))
	checkOrderedMessages(t, "PrintLn([1, Default.Low(;", stopAt(1, 21, `Unknown name "Default.Low"`))
	checkOrderedMessages(t, "PrintLn(@Default.Low(;", stopAt(1, 18, `Unknown name "Default.Low"`))
}

func TestCompile_TruncatedImportedCall(t *testing.T) {
	dir := t.TempDir()
	unit := "unit Tools; interface type T = class end; procedure Work; implementation procedure Work; begin end; end."
	if err := os.WriteFile(filepath.Join(dir, "Tools.pas"), []byte(unit), 0600); err != nil {
		t.Fatal(err)
	}
	opts := Options{Filename: filepath.Join(dir, "Main.dws"), HintsLevel: semantic.HintsLevelPedantic}
	checkMessagesWithOptions(t, "uses Tools;\nTools.Missing(Unknown 1);", opts, stopAt(2, 7, `Unknown name "Tools.Missing"`))
	checkMessagesWithOptions(t, "uses Tools;\nTools.PrintLn(;", opts, stopAt(2, 7, `Unknown name "Tools.PrintLn"`))
	checkMessagesWithOptions(t, "uses Tools;\nTools.T(;", opts, stopAt(2, 9, "Expression expected"))
	checkMessagesWithOptions(t, "uses Tools;\nTools.Work(Unknown 1);", opts, stopAt(2, 12, `Unknown name "Unknown"`))
}

// TestCompile_TruncatedCallKeepsCompletedArguments pins that a call whose argument
// list is cut short by a compiler stop still reports the diagnostics of the
// arguments it did complete. Upstream's ReadArguments compiles each argument as it
// reads it, so their errors precede the stop; the call itself is never resolved,
// so no argument-count or argument-type checks run against it.
func TestCompile_TruncatedCallKeepsCompletedArguments(t *testing.T) {
	tests := []struct {
		name   string
		source string
		want   []string
	}{
		{
			// FailureScripts/missing_parenthesis1
			name:   "function call",
			source: "PrintLn('dummy ('+IntToStr(12+')');",
			want: []string{
				`Syntax Error: Invalid Operands [line: 1, column: 30]`,
				`Syntax Error: ")" expected [line: 1, column: 35]`,
			},
		},
		{
			name:   "function call with an identifier first argument",
			source: "var i : Integer;\nPrintLn(i, 12+'x' 1);",
			want: []string{
				`Syntax Error: Invalid Operands [line: 2, column: 14]`,
				`Syntax Error: ")" expected [line: 2, column: 19]`,
			},
		},
		{
			name:   "constructor call",
			source: "type\n   TMyClass = class\n      constructor Create(i : Integer);\n   end;\n \nnew TMyClass(12+'x' 1);",
			want: []string{
				`Syntax Error: Invalid Operands [line: 6, column: 16]`,
				`Syntax Error: ")" expected [line: 6, column: 21]`,
			},
		},
		{
			name:   "method call",
			source: "var a : array of Integer;\na.Add(12+'x' 1);",
			want: []string{
				`Syntax Error: Invalid Operands [line: 2, column: 9]`,
				`Syntax Error: ")" expected [line: 2, column: 14]`,
			},
		},
		{
			name: "inherited call",
			source: "type TA = class procedure Foo(a: Integer); end;\ntype TB = class(TA) procedure Foo(a: Integer); end;\n" +
				"procedure TA.Foo(a: Integer); begin end;\nprocedure TB.Foo(a: Integer); begin inherited Foo(12+'x' 1);\nend;",
			want: []string{
				`Syntax Error: Invalid Operands [line: 4, column: 53]`,
				`Syntax Error: ")" expected [line: 4, column: 58]`,
			},
		},
		{
			// FailureScripts/array_index_bracket_missing1: the stopped argument is not
			// completed, so neither it nor the call is checked.
			name:   "argument cut short by its own stop",
			source: "procedure Test(Data: array of Float);\nbegin\n  \nend;\n\nTest([1.2, 2.2);",
			want:   []string{`Syntax Error: "]" expected [line: 6, column: 15]`},
		},
		{
			// FailureScripts/constructor_invalid_param: the completed argument is
			// valid; the truncated call is not checked against the constructor.
			name:   "constructor call with a missing comma",
			source: "type\n   TMyClass = class\n      constructor Create(i : Integer);\n   end;\n \nnew TMyClass(1 1);",
			want:   []string{`Syntax Error: ")" expected [line: 6, column: 16]`},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := Compile(tt.source, "<test>", semantic.HintsLevelPedantic)
			got := result.DiagnosticStrings()
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("diagnostics mismatch\n got: %q\nwant: %q", got, tt.want)
			}
		})
	}
}
