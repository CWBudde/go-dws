package frontend

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

func diagnosticFixture(t *testing.T, suite, name string) string {
	t.Helper()
	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", suite, name+".pas"))
	if err != nil {
		t.Fatal(err)
	}
	return string(source)
}

// expectedMessage checks both the public tuple and the DWScript wire format.
// An ordinary error may be followed by other diagnostics. A stop may not.
type expectedMessage struct {
	text         string
	path, unit   string
	line, column int
	severity     Severity
	stop         bool
	directive    bool
}

func syntaxAt(line, column int, text string) expectedMessage {
	return expectedMessage{text: text, line: line, column: column, severity: SeverityError}
}

func stopAt(line, column int, text string) expectedMessage {
	m := syntaxAt(line, column, text)
	m.stop = true
	return m
}

func fatalAt(line, column int, text string) expectedMessage {
	m := stopAt(line, column, text)
	m.directive = true
	return m
}

func hintAt(line, column int, text string) expectedMessage {
	return expectedMessage{text: text, line: line, column: column, severity: SeverityHint}
}

func warningAt(line, column int, text string) expectedMessage {
	return expectedMessage{text: text, line: line, column: column, severity: SeverityWarning}
}

func checkOrderedMessages(t *testing.T, source string, want ...expectedMessage) {
	t.Helper()
	checkMessagesWithOptions(t, source, Options{HintsLevel: semantic.HintsLevelPedantic}, want...)
}

func checkMessagesWithOptions(t *testing.T, source string, opts Options, want ...expectedMessage) {
	t.Helper()
	if opts.Filename == "" {
		opts.Filename = "Main.dws"
	}
	for _, compat := range []bool{false, true} {
		opts.DWScriptCompatibility = compat
		result := CompileWithOptions(source, opts)
		if len(result.Diagnostics) != len(want) {
			t.Errorf("compatibility=%t: %s\n got %q\nwant %+v", compat, source, result.DiagnosticStrings(), want)
			continue
		}
		for i, w := range want {
			d := result.Diagnostics[i]
			kind := "Syntax Error"
			if w.directive {
				kind = "Compile Error"
			}
			switch w.severity {
			case SeverityHint:
				kind = "Hint"
			case SeverityWarning:
				kind = "Warning"
			}
			path, suffix := opts.Filename, ""
			if w.unit != "" {
				path, suffix = w.path, ", file: "+w.unit
			}
			wire := fmt.Sprintf("%s: %s [line: %d, column: %d%s]", kind, w.text, w.line, w.column, suffix)
			if d.SourceFile() != path || d.Severity != w.severity || d.Line != w.line || d.Column != w.column || d.Stop != w.stop || d.Render() != wire {
				t.Errorf("compatibility=%t: %s\nmessage %d = %q in %q (%d %d:%d, stop=%t), want %q in %q (stop=%t)",
					compat, source, i, d.Render(), d.SourceFile(), d.Severity, d.Line, d.Column, d.Stop, wire, path, w.stop)
			}
		}
	}
}
