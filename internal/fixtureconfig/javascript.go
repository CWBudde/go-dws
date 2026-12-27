package fixtureconfig

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/lexer"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ident"
)

const (
	// JSCodegen selects the non-optimized upstream JavaScript harness.
	JSCodegen = "js"
	// JSDWScript runs production JavaScript against DWScript expectations.
	JSDWScript = "js-dwscript"
)

// IsJavaScriptTarget identifies the two reports with the same driver set.
func IsJavaScriptTarget(target string) bool {
	return target == JSCodegen || target == JSDWScript
}

// AnalyzeJavaScript applies UJSCodeGenTests.ExecutionNonOptimized to a decoded
// fixture. The harness keeps coSymbolDictionary and omits INLINE_MAGICS.
func AnalyzeJavaScript(path, source string) *frontend.Result {
	dir := filepath.Dir(path)
	category := filepath.Base(dir)
	hints := semantic.HintsLevelPedantic
	if category == "Algorithms" || ident.HasPrefix(category, "Functions") {
		hints = semantic.HintsLevelStrict
	}

	root := filepath.Dir(dir)
	build := filepath.Join(root, "BuildScripts")
	return frontend.CompileWithOptions(source, frontend.Options{
		Filename:              path,
		MainFileName:          filepath.Base(path),
		DWScriptCompatibility: true,
		VariablesAsVarOnly:    true,
		HintsLevel:            hints,
		Defines:               []string{"CONDITION", "JS_CODEGEN"},
		UnitSearchPaths:       []string{build},
		UnitExtensions:        []string{".pas"},
		IncludeResolver:       javaScriptIncludes(filepath.Join(root, "SimpleScripts"), build),
	})
}

// DoInclude starts each lookup at SimpleScripts, even for nested includes.
// An empty file there triggers the same fallback as a missing file.
func javaScriptIncludes(simpleDir, buildDir string) lexer.IncludeResolver {
	simple := lexer.NewFileIncludeResolver(simpleDir)
	build := lexer.NewFileIncludeResolver(buildDir)
	return func(name, _ string) (string, string, error) {
		content, path, err := simple(name, "")
		if errors.Is(err, os.ErrNotExist) || (err == nil && content == "") {
			return build(name, "")
		}
		return content, path, err
	}
}
