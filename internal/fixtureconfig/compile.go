package fixtureconfig

import (
	"path/filepath"

	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/semantic"
	"github.com/cwbudde/go-dws/pkg/ident"
)

// CompileOnly reports whether a suite compares compiler diagnostics without
// executing code. Successful compilations in these suites do not enter lowering.
func CompileOnly(category string) bool {
	return category == "FailureScripts" || category == "COMConnectorFailure" ||
		ident.HasSuffix(category, "Fail")
}

// AnalyzeSource applies the interpreter fixture policy before execution or
// lowering. Callers supply the decoded source and the harness's diagnostic mode.
func AnalyzeSource(path, source string, compileOnly bool, hints semantic.HintsLevel) *frontend.Result {
	category := filepath.Base(filepath.Dir(path))
	opts := frontend.Options{
		Filename:                           path,
		DWScriptCompatibility:              true,
		MainFileName:                       MainFileName(path),
		AnonymousMain:                      compileOnly,
		IncludeDir:                         IncludeDir(category, path),
		Defines:                            InitialDefines(category),
		HintsLevel:                         hints,
		DisableSymbolDictionaryDiagnostics: !SymbolDictionaryDiagnostics(category),
	}
	parse := frontend.ParseWithOptions
	if category == "Memory" {
		parse = ParseMemory
	}
	return frontend.AnalyzeParsed(parse(source, opts), source, opts)
}
