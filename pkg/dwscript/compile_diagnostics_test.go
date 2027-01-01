package dwscript_test

import (
	"strings"
	"testing"

	"github.com/cwbudde/go-dws/pkg/dwscript"
)

func TestCompileWithDiagnostics(t *testing.T) {
	e, err := dwscript.New(dwscript.WithOutput(nil))
	if err != nil {
		t.Fatal(err)
	}
	var messages []dwscript.Diagnostic
	report := func(d dwscript.Diagnostic) { messages = append(messages, d) }
	p, err := e.CompileWithDiagnostics("", "var a:=1; PrintLn(--a);", report)
	if err != nil {
		t.Fatal(err)
	}
	if len(messages) != 1 || messages[0].Severity != dwscript.SeverityWarning || messages[0].Rendered != `Warning: Operator "--" is ambiguous [line: 1, column: 21]` {
		t.Fatalf("messages: %+v", messages)
	}
	for range 2 {
		if r, err := e.Run(p); err != nil || r.Output != "1\n" || len(messages) != 1 {
			t.Fatalf("run: %+v, %v, messages %+v", r, err, messages)
		}
	}
	messages = nil
	if _, err = e.CompileWithDiagnostics("main.pas", "PrintLn(UnknownVariable);", report); err == nil || len(messages) != 1 || messages[0].Severity != dwscript.SeverityError || !strings.Contains(messages[0].Rendered, "UnknownVariable") {
		t.Fatalf("compile failure: %v, messages: %+v", err, messages)
	}
}
