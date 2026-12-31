package fixtureconfig

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/cwbudde/go-dws/internal/semantic"
)

// upstreamPedanticCategories re-derives the pedantic set from the bundled
// UScriptTests.pas, the only output-comparison runner that raises
// Config.HintsLevel. A new upstream drop that moves a directory between runners
// then fails here instead of silently changing which hints fixtures expect.
func TestHintsLevel_MatchesBundledUScriptTests(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "UScriptTests.pas"))
	if err != nil {
		t.Skipf("bundled upstream runner unavailable: %v", err)
	}
	if !regexp.MustCompile(`(?i)HintsLevel\s*:=\s*hlPedantic`).Match(source) {
		t.Fatal("UScriptTests.pas no longer sets HintsLevel := hlPedantic")
	}
	collected := map[string]bool{}
	for _, m := range regexp.MustCompile(`CollectFiles\(basePath\+'([A-Za-z0-9_]+)'`).FindAllSubmatch(source, -1) {
		collected[string(m[1])] = true
	}
	if len(collected) == 0 {
		t.Fatal("no categories parsed out of UScriptTests.pas")
	}
	for category := range collected {
		if got := HintsLevel(category); got != semantic.HintsLevelPedantic {
			t.Errorf("HintsLevel(%q) = %v; UScriptTests collects it, want pedantic", category, got)
		}
	}
	for category := range pedanticCategories {
		if !collected[category] {
			t.Errorf("HintsLevel(%q) is pedantic but UScriptTests does not collect it", category)
		}
	}
}

// Case-mismatch hints are pedantic-only, so a category run by any other upstream
// runner must stay at the hlStrict default. FunctionsMath/lcm.pas is the proof:
// it spells the same builtin "Lcm" and "lcm" and expects no hint for either.
func TestHintsLevel_OtherRunnersStayStrict(t *testing.T) {
	for _, category := range []string{"Algorithms", "ClassesLib", "FunctionsMath", "FunctionsString", "Memory"} {
		if got := HintsLevel(category); got != semantic.HintsLevelStrict {
			t.Errorf("HintsLevel(%q) = %v; want strict", category, got)
		}
	}
}

func TestSymbolDictionaryDiagnostics_MatchesBundledUScriptTests(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "UScriptTests.pas"))
	if err != nil {
		t.Fatal(err)
	}
	matches := regexp.MustCompile(`CollectFiles\(basePath\+'([A-Za-z0-9_]+)'[^\n]+, (FTests|FFailures)\)`).FindAllSubmatch(source, -1)
	if len(matches) == 0 {
		t.Fatal("no upstream fixture categories found")
	}
	for _, match := range matches {
		category := string(match[1])
		want := string(match[2]) == "FFailures"
		if got := SymbolDictionaryDiagnostics(category); got != want {
			t.Errorf("%s: got %v, want %v", category, got, want)
		}
	}
	if !SymbolDictionaryDiagnostics("Unknown") {
		t.Error("unclassified suites should retain the existing default")
	}
}

func TestSymbolDictionaryDiagnostics_OtherRunners(t *testing.T) {
	// Match the path producing the ordinary .txt expectation. Compilation
	// smoke tests and optimized runs can select different options.
	for _, tt := range []struct {
		runner, method string
		categories     []string
		dictionary     bool
	}{
		{"UAlgorithmsTests", "ExecutionNonOptimized", []string{"Algorithms"}, false},
		{"UAutoFormatTests", "SetUp", []string{"AutoFormat"}, true},
		{"UBuildTests", "ExecutionNonOptimized", []string{"BuildScripts"}, false},
		{"UCOMConnectorTests", "ExecutionNonOptimized", []string{"COMConnector"}, false},
		{"UCOMConnectorTests", "CompilationFailure", []string{"COMConnectorFailure"}, false},
		{"UdwsEncodingTests", "ExecutionNonOptimized", []string{"EncodingLib"}, false},
		{"UExternalFunctionTests", "", []string{"External"}, false},
		{"UdwsFunctionsTests", "ExecutionNonOptimized", []string{
			"FunctionsByteBuffer", "FunctionsDebug", "FunctionsGlobalVars", "FunctionsMath",
			"FunctionsString", "FunctionsTime", "FunctionsVariant",
		}, true},
		{"UJSFilterTests", "", []string{"JSFilterScripts", "JSFilterScriptsFail"}, false},
		{"UJSONConnectorTests", "ExecutionNonOptimized", []string{"JSONConnectorPass"}, false},
		{"UJSONConnectorTests", "CompilationFailure", []string{"JSONConnectorFail"}, false},
		{"UMemoryTests", "ExecutionNonOptimized", []string{"Memory"}, false},
	} {
		t.Run(tt.runner+"/"+tt.method, func(t *testing.T) {
			source, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", tt.runner+".pas"))
			if err != nil {
				t.Fatal(err)
			}
			if regexp.MustCompile(`(?i)HintsLevel\s*:=`).Match(source) {
				t.Fatal("runner overrides the strict default, recheck category policy")
			}
			if tt.method == "" {
				// The HTML filter's inner JS compiler is separate from the
				// main compiler used for these fixtures.
				if regexp.MustCompile(`(?i)F(?:Main)?Compiler\.Config\.CompilerOptions\s*:=`).Match(source) {
					t.Fatal("runner no longer uses the default compiler options")
				}
			} else {
				re := regexp.MustCompile(`(?is)procedure\s+\w+\.` + tt.method + `\s*;.*?CompilerOptions\s*:=\s*([^;]+);`)
				if m := re.FindSubmatch(source); m == nil || regexp.MustCompile(`(?i)\bcoSymbolDictionary\b`).Match(m[1]) != tt.dictionary {
					t.Fatalf("recheck dictionary setting for %s", tt.method)
				}
			}
			for _, category := range tt.categories {
				if HintsLevel(category) != semantic.HintsLevelStrict || SymbolDictionaryDiagnostics(category) != tt.dictionary {
					t.Errorf("%s: want strict, dictionary=%t", category, tt.dictionary)
				}
			}
		})
	}
}
