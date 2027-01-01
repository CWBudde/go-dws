package fixtureconfig

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/cwbudde/go-dws/internal/encoding"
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

// JavaScriptProfile describes one fresh UJSCodeGenTests compiler and generator.
// Verbose records the upstream formatting choice. It does not change semantics.
type JavaScriptProfile struct {
	Name                       string
	CompileOnly, Verbose       bool
	Optimize, InlineMagics     bool
	SmartLink, Devirtualize    bool
	Obfuscate, OptimizeForSize bool
}

// DefaultJSProfile is the historical js report.
const DefaultJSProfile = "ExecutionNonOptimized"

// JavaScriptProfiles returns a private copy in upstream test order.
func JavaScriptProfiles() []JavaScriptProfile {
	return []JavaScriptProfile{
		{Name: "CompilationNormal", CompileOnly: true, Optimize: true, InlineMagics: true},
		{Name: "CompilationWithMapAndSymbols", CompileOnly: true, Optimize: true},
		{Name: DefaultJSProfile, Verbose: true},
		{Name: "ExecutionNonOptimizedWithInlineMagics", InlineMagics: true},
		{Name: "ExecutionOptimized", Optimize: true},
		{Name: "ExecutionOptimizedWithInlineMagics", Optimize: true, InlineMagics: true},
		{Name: "ExecutionOptimizedAndSmartLinked", Optimize: true, InlineMagics: true, SmartLink: true, Devirtualize: true},
		{Name: "ExecutionOptimizedAndObfuscated", Optimize: true, InlineMagics: true, Obfuscate: true},
		{Name: "ExecutionOptimizedObfuscatedSmartLinked", Optimize: true, InlineMagics: true, SmartLink: true, Obfuscate: true, OptimizeForSize: true},
	}
}

// JavaScriptProfileByName selects an exact upstream test name.
func JavaScriptProfileByName(name string) (JavaScriptProfile, bool) {
	for _, p := range JavaScriptProfiles() {
		if p.Name == name {
			return p, true
		}
	}
	return JavaScriptProfile{}, false
}

// AnalyzeJavaScript applies UJSCodeGenTests.ExecutionNonOptimized.
func AnalyzeJavaScript(path, source string) *frontend.Result {
	profile, _ := JavaScriptProfileByName(DefaultJSProfile)
	return profile.Analyze(path, source)
}

// Analyze applies this harness's options to a decoded driver and its units.
// Compilation does not perform Execution's hint or conditional overrides.
func (p JavaScriptProfile) Analyze(path, source string) *frontend.Result {
	dir := filepath.Dir(path)
	category := filepath.Base(dir)
	hints := semantic.HintsLevelPedantic
	defines := []string{"CONDITION", "JS_CODEGEN"}
	if !p.CompileOnly {
		if category == "Algorithms" || ident.HasPrefix(category, "Functions") {
			hints = semantic.HintsLevelStrict
		}
		if p.InlineMagics {
			defines = append(defines, "INLINE_MAGICS")
		}
	}

	root := filepath.Dir(dir)
	build := filepath.Join(root, "BuildScripts")
	return frontend.CompileWithOptions(source, frontend.Options{
		Filename:              path,
		MainFileName:          filepath.Base(path),
		DWScriptCompatibility: true,
		VariablesAsVarOnly:    true,
		AllowClosures:         true,
		FilterScript:          true,
		CollectSourceContexts: true,
		HintsLevel:            hints,
		Defines:               defines,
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

// JavaScriptDriver applies the same source filter to both JavaScript reports.
func JavaScriptDriver(category, name string) bool {
	return filepath.Ext(name) == SourceExtension(category) && !strings.Contains(name, "array_element_var")
}

// Expected selects one upstream expectation before compilation. An empty
// suffix denotes a silent driver without a file. An empty file still wins.
func (p JavaScriptProfile) Expected(source string) (text, suffix string, err error) {
	stem := strings.TrimSuffix(source, filepath.Ext(source))
	suffixes := []string{".optimized.jstxt", ".jstxt", ".txt"}
	if !p.Optimize {
		suffixes = suffixes[1:]
	}
	for _, ext := range suffixes {
		text, err := encoding.DecodeFile(stem + ext)
		if !errors.Is(err, os.ErrNotExist) {
			return text, ext, err
		}
	}
	return "", "", nil
}
