package frontend

import (
	"strings"
	"testing"
)

const readOnlyPrefix = `type TObj = class F: Integer; property Prop: Integer read F; end;
var t := new TObj;
`

const readOnlyWrite = "Cannot set a value for a read-only property"

func TestCompile_ReadOnlyWrite(t *testing.T) {
	const inner = `"end" expected but "Integer Literal" found`
	const routine = `"ensure" or "end" expected but "Integer Literal" found`
	for _, tt := range []struct {
		name, source string
		want         []expectedMessage
	}{
		{"script", "t.Prop := 1; Missing;", []expectedMessage{
			syntaxAt(3, 3, readOnlyWrite), stopAt(3, 11, `Unexpected "Integer Literal"`),
		}},
		{"nested", "begin t.Prop := 1; end; Missing;", []expectedMessage{
			syntaxAt(3, 9, readOnlyWrite), stopAt(3, 17, inner),
		}},
		{"repeat", "repeat t.Prop := 1; until False;", []expectedMessage{
			syntaxAt(3, 10, readOnlyWrite), stopAt(3, 18, `"until" expected but "Integer Literal" found`),
		}},
		{"try", "try t.Prop := 1; finally end;", []expectedMessage{
			syntaxAt(3, 7, readOnlyWrite), stopAt(3, 15, `"except" or "finally" expected but "Integer Literal" found`),
		}},
		{"except", "try except t.Prop := 1; end;", []expectedMessage{
			syntaxAt(3, 14, readOnlyWrite), stopAt(3, 22, `"finally" or "end" expected but "Integer Literal" found`),
		}},
		{"finally", "try finally t.Prop := 1; end;", []expectedMessage{
			syntaxAt(3, 15, readOnlyWrite), stopAt(3, 23, inner),
		}},
		{"procedure", "procedure Run; begin t.Prop := 1; end;", []expectedMessage{
			syntaxAt(3, 24, readOnlyWrite), stopAt(3, 32, routine),
		}},
		{"nested procedure block", "procedure Run; begin\nbegin t.Prop := 1; end; end;", []expectedMessage{
			syntaxAt(4, 9, readOnlyWrite), stopAt(4, 17, inner),
		}},
		{"implicit", "type TChild = class(TObj) procedure Run; end;\nprocedure TChild.Run; begin Prop := 1; end;", []expectedMessage{
			syntaxAt(4, 29, readOnlyWrite), stopAt(4, 37, routine),
		}},
		{"inherited", "type TChild = class(TObj) procedure Run; end;\nprocedure TChild.Run; begin inherited Prop := 1; end;", []expectedMessage{
			syntaxAt(4, 39, readOnlyWrite), stopAt(4, 47, routine),
		}},
		{"earlier error", "var k: Integer; k := 'a'; begin t.Prop := 1; end;", []expectedMessage{
			syntaxAt(3, 22, `Incompatible types: Cannot assign "String" to "Integer"`),
			syntaxAt(3, 35, readOnlyWrite), stopAt(3, 43, inner),
		}},
		{"reached directive", "begin t.Prop := {$HINT 'early'} 1; end;", []expectedMessage{
			syntaxAt(3, 9, readOnlyWrite), hintAt(3, 19, "early"), stopAt(3, 33, inner),
		}},
		{"reached directive before EOF", "begin t.Prop := {$HINT 'seen'}", []expectedMessage{
			syntaxAt(3, 9, readOnlyWrite), hintAt(3, 19, "seen"), stopAt(3, 14, `"end" expected`),
		}},
		{"directives around operator", "begin t.Prop {$HINT 'a'} := {$WARNING 'b'} 1; {$HINT 'c'} end;", []expectedMessage{
			hintAt(3, 16, "a"), syntaxAt(3, 9, readOnlyWrite), warningAt(3, 31, "b"), stopAt(3, 44, inner),
		}},
		{"fatal before value", "begin t.Prop := {$FATAL 'early'} 1; end;", []expectedMessage{
			syntaxAt(3, 9, readOnlyWrite), fatalAt(3, 19, "early"),
		}},
		{"late directive and pending forward", "procedure Later; forward;\nbegin t.Prop := 1; {$FATAL 'late'}", []expectedMessage{
			syntaxAt(4, 9, readOnlyWrite), stopAt(4, 17, inner),
		}},
		{"comment and next line", "begin t.Prop := { ignored }\n 1; end;", []expectedMessage{
			syntaxAt(3, 9, readOnlyWrite), stopAt(4, 2, inner),
		}},
		{"unread name", "t.Prop := Missing(1;", []expectedMessage{
			syntaxAt(3, 3, readOnlyWrite), stopAt(3, 11, `Unexpected "name"`),
		}},
		{"unread binary", "t.Prop := 2 + True;", []expectedMessage{
			syntaxAt(3, 3, readOnlyWrite), stopAt(3, 11, `Unexpected "Integer Literal"`),
		}},
	} {
		t.Run(tt.name, func(t *testing.T) { checkOrderedMessages(t, readOnlyPrefix+tt.source, tt.want...) })
	}
}

func TestCompile_ReadOnlyWriteFirstToken(t *testing.T) {
	for _, tt := range []struct{ value, found string }{
		{"Missing", "identifier"}, {"Missing(3)", "identifier"},
		{"(Missing)", `"("`}, {"(1 + )", `"("`}, {"-1", `"-"`},
		{"1 + Missing", `"Integer Literal"`}, {"1 + )", `"Integer Literal"`},
		{"3.5", `"Float Literal"`}, {"'x'", `"UnicodeString Literal"`},
		{"true", `"True"`}, {"FALSE", `"False"`}, {"Nil", `"nil"`},
	} {
		t.Run(tt.value, func(t *testing.T) {
			checkOrderedMessages(t, readOnlyPrefix+"begin t.Prop := "+tt.value+"; end;",
				syntaxAt(3, 9, readOnlyWrite), stopAt(3, 17, `"end" expected but `+tt.found+" found"))
		})
	}
}

func TestCompile_ReadOnlyWriteControls(t *testing.T) {
	writable := strings.Replace(readOnlyPrefix, "read F;", "read F write F;", 1)
	checkOrderedMessages(t, writable+"begin t.Prop := 1; end;")
	checkOrderedMessages(t, writable+"begin t.Prop := Missing; end;", stopAt(3, 17, `Unknown name "Missing"`))
	checkOrderedMessages(t, writable+"begin t.Prop := 1+True; end;", syntaxAt(3, 18, "Invalid Operands"))
	checkOrderedMessages(t, writable+"begin t.Prop := 1 + ); end;", stopAt(3, 21, "Expression expected"))
	checkOrderedMessages(t, diagnosticFixture(t, "PropertyExpressionsFail", "expr_write_readonly_property"),
		syntaxAt(6, 43, readOnlyWrite), warningAt(6, 42, "Property writer does nothing"),
		hintAt(7, 44, "Constant Instruction - has no effect"), warningAt(7, 43, "Property writer does nothing"),
		syntaxAt(10, 48, `")" expected`), syntaxAt(10, 48, `";" expected`), stopAt(10, 48, "Name expected"))
}

func TestCompile_ReadOnlyWriteReceivers(t *testing.T) {
	for _, decl := range []string{
		"class F: Integer; property Prop: Integer read F; end;",
		"record F: Integer; property Prop: Integer read F; end;",
		"interface function Get: Integer; property Prop: Integer read Get; end;",
	} {
		prefix := "type TObj = " + decl + "\nvar t: TObj;\n"
		checkOrderedMessages(t, prefix+"begin t.Prop := Missing; end;",
			syntaxAt(3, 9, readOnlyWrite), stopAt(3, 17, `"end" expected but identifier found`))
	}
}

func TestCompile_ReadOnlyWriteBoundary(t *testing.T) {
	writable := strings.Replace(readOnlyPrefix, "read F;", "read F write F;", 1)
	for _, tt := range []struct {
		name, source     string
		after            []expectedMessage
		member, boundary int
	}{
		{"empty at semicolon", "begin t.Prop := ; end;", nil, 9, 17},
		{"empty at end", "begin t.Prop := end;", nil, 9, 17},
		{"empty at EOF", "t.Prop :=", nil, 3, 8},
		{"block at EOF", "begin t.Prop :=", []expectedMessage{stopAt(3, 14, `"end" expected`)}, 9, 14},
		{"continue", "begin t.Prop := ; Missing; end;", []expectedMessage{stopAt(3, 19, `Unknown name "Missing"`)}, 9, 17},
		{"later parser stop", "t.Prop := ; var z := ;", []expectedMessage{stopAt(3, 22, "Expression expected")}, 3, 11},
		{"reached hint", "t.Prop := ; {$HINT 'after'}", []expectedMessage{hintAt(3, 15, "after")}, 3, 11},
		{"invalid value", "begin t.Prop := ); end;", []expectedMessage{stopAt(3, 17, `"end" expected but ")" found`)}, 9, 17},
	} {
		t.Run(tt.name, func(t *testing.T) {
			want := append([]expectedMessage{syntaxAt(3, tt.member, readOnlyWrite)}, tt.after...)
			checkOrderedMessages(t, readOnlyPrefix+tt.source, want...)
			stop := stopAt(3, tt.boundary, "Expression expected")
			checkOrderedMessages(t, writable+tt.source, stop)
			checkMessagesWithOptions(t, readOnlyPrefix+tt.source, Options{SkipTypeCheck: true}, stop)
		})
	}
}
