// Package fixtureconfig shares upstream fixture scoring rules between the Go
// harness and the CLI compatibility report.
package fixtureconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/encoding"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// pedanticCategories are the fixture directories collected by upstream's
// UScriptTests (testdata/fixtures/UScriptTests.pas, lines 73-107), the only
// output-comparison runner that raises Config.HintsLevel to hlPedantic
// (line 111). Every other runner leaves it at the hlStrict default
// (dwsCompiler.pas TdwsConfiguration.Create), so pedantic-only diagnostics such
// as case-mismatch hints must stay silent there: FunctionsMath/lcm.pas spells
// the same builtin "Lcm" and "lcm" and expects no hint for either.
var pedanticCategories = map[string]bool{
	"SimpleScripts":           true,
	"ArrayPass":               true,
	"FailureScripts":          true,
	"AttributesFail":          true,
	"LambdaPass":              true,
	"LambdaFail":              true,
	"InterfacesPass":          true,
	"InterfacesFail":          true,
	"OperatorOverloadPass":    true,
	"OperatorOverloadFail":    true,
	"OverloadsPass":           true,
	"OverloadsFail":           true,
	"HelpersPass":             true,
	"HelpersFail":             true,
	"PropertyExpressionsPass": true,
	"PropertyExpressionsFail": true,
	"SetOfPass":               true,
	"SetOfFail":               true,
	"AssociativePass":         true,
	"AssociativeFail":         true,
	"GenericsPass":            true,
	"GenericsFail":            true,
	"InnerClassesPass":        true,
	"InnerClassesFail":        true,
}

// HintsLevel returns the compiler hint level used by a category's upstream runner.
func HintsLevel(category string) semantic.HintsLevel {
	if pedanticCategories[category] {
		return semantic.HintsLevelPedantic
	}
	return semantic.HintsLevelStrict
}

// MainFileName mirrors the logical source name passed to Compile by
// UScriptTests.pas, independent of the host operating system.
func MainFileName(source string) string {
	return `Test\` + filepath.Base(source)
}

// IncludeDir mirrors TScriptTests.DoInclude, which reads shared files
// from SimpleScripts for every category run by UScriptTests.
func IncludeDir(category, source string) string {
	dir := filepath.Dir(source)
	if pedanticCategories[category] {
		return filepath.Join(filepath.Dir(dir), "SimpleScripts")
	}
	return dir
}

// SourceExtension returns the upstream runner's source suffix for a category.
func SourceExtension(category string) string {
	if category == "BuildScripts" {
		return ".dws"
	}
	return ".pas"
}

// InitialDefines returns conditional symbols configured by an upstream runner.
func InitialDefines(category string) []string {
	if category == "BuildScripts" {
		return []string{"CONDITION"}
	}
	return nil
}

// SymbolDictionaryDiagnostics follows the runner that produces the ordinary
// .txt expectation. Compilation-only smoke tests may enable extra options.
func SymbolDictionaryDiagnostics(category string) bool {
	if pedanticCategories[category] {
		return category == "FailureScripts" || ident.HasSuffix(category, "Fail")
	}
	switch category {
	case "Algorithms", "BuildScripts", "COMConnector", "COMConnectorFailure", "EncodingLib", "External",
		"JSFilterScripts", "JSFilterScriptsFail", "JSONConnectorPass", "JSONConnectorFail", "Memory":
		return false
	default:
		// The functions runner and AutoFormat enable the dictionary.
		// Leave unclassified suites at the existing default.
		return true
	}
}

// ReadExpected reads a fixture's expectation with encoding detection. Output
// comparison suites treat a missing file as an empty expectation. Other runners,
// unsupported host setup, and failure suites without exact expectations remain
// unscored. An existing file is always used, and read/decode errors other than
// absence are returned.
func ReadExpected(category, path string) (content string, scored bool, err error) {
	content, err = encoding.DecodeFile(path)
	if !errors.Is(err, os.ErrNotExist) {
		return content, true, err
	}
	switch category {
	case "BuildScripts", "AutoFormat", "External", "DelegateLib", "FailureScripts":
		return "", false, nil
	default:
		return "", true, nil
	}
}

// BackendExpected reads the non-optimized expectation for a source. An
// existing .jstxt, even an empty one, takes precedence only for UJSCodeGen.
// Both JavaScript reports require silence when their expectation is missing,
// including for BuildScripts drivers that the interpreter suite skips.
func BackendExpected(target, category, source string) (string, bool, error) {
	if target == JSCodegen {
		profile, _ := JavaScriptProfileByName(DefaultJSProfile)
		text, _, err := profile.Expected(source)
		return text, true, err
	}
	stem := strings.TrimSuffix(source, filepath.Ext(source))
	text, scored, err := ReadExpected(category, stem+".txt")
	return text, scored || IsJavaScriptTarget(target), err
}

// NormalizeOutput matches fixture-report and the upstream comparison scripts.
func NormalizeOutput(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = strings.TrimRight(ln, " \t")
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// CompileFailureOutput applies TBuildTests.Execution's errors-only envelope.
// Runtime errors already have an envelope with a Result section.
func CompileFailureOutput(category, diagnostics string) string {
	if category == "BuildScripts" && !strings.HasPrefix(diagnostics, "Errors >>>>\n") {
		return "Errors >>>>\n" + diagnostics
	}
	return diagnostics
}
