package fixture

import (
	"context"
	"strings"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
)

// An executionProfile pairs the upstream compiler configuration with the
// matching output protocol. All profiles use the same verified backend path.
type executionProfile struct {
	js        *fixtureconfig.JavaScriptProfile
	compile   func(context.Context, *frontend.Result, string) (backend.Program, error)
	analyze   func(path, source string) *frontend.Result
	rejection func(string) string
	render    func([]string, backend.Result) string
	equal     func(want, got string) bool
}

func executionProfileFor(target, category string) executionProfile {
	if target == fixtureconfig.JSCodegen {
		return executionProfile{
			analyze:   fixtureconfig.AnalyzeJavaScript,
			rejection: func(diagnostics string) string { return "Errors >>>>\n" + diagnostics + "\n" },
			render:    javaScriptOutput,
			equal:     sameJavaScriptOutput,
		}
	}
	profile := executionProfile{
		analyze: func(path, source string) *frontend.Result {
			return fixtureconfig.AnalyzeSource(path, source, false, fixtureconfig.HintsLevel(category))
		},
		rejection: func(diagnostics string) string { return fixtureconfig.CompileFailureOutput(category, diagnostics) },
		render:    output,
		equal:     sameOutput,
	}
	if target == fixtureconfig.JSDWScript {
		// Native diagnostics arrive as lines without their final terminator.
		// Keep the exact JavaScript comparison for both compiler and script output.
		profile.rejection = func(diagnostics string) string {
			return fixtureconfig.CompileFailureOutput(category, diagnostics) + "\n"
		}
		profile.equal = sameJavaScriptOutput
	}
	return profile
}

// UJSCodeGenTests.Execution wraps uncaught exceptions inside the JS program.
// The harness then prefixes the whole result with any compiler diagnostics.
func javaScriptOutput(messages []string, result backend.Result) string {
	if f := result.Failure; f != nil {
		result.Output = "Errors >>>>\nRuntime Error: " + f.Message + "\nResult >>>>\n" + result.Output
		result.Failure = nil
	}
	return output(messages, result)
}

func sameJavaScriptOutput(want, got string) bool {
	// TStringList.Text terminates every expected line. Chromium's console
	// callback concatenates the actual messages without adding a newline.
	want = strings.ReplaceAll(want, "\r\n", "\n")
	want = strings.ReplaceAll(want, "\r", "\n")
	if want != "" && !strings.HasSuffix(want, "\n") {
		want += "\n"
	}
	return want == strings.ReplaceAll(got, "\r\n", "\n")
}

func (p executionProfile) expected(target, category, path string) (string, bool, error) {
	if p.js != nil {
		text, _, err := p.js.Expected(path)
		return text, true, err
	}
	return fixtureconfig.BackendExpected(target, category, path)
}
