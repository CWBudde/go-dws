package cmd

import (
	"errors"

	"github.com/cwbudde/go-dws/internal/filter"
	"github.com/cwbudde/go-dws/internal/frontend"
)

func validateTemplateFlags(artifact bool) error {
	switch {
	case templateRelease && !templateMode:
		return errors.New("--template-release requires --template")
	case templateMode && (artifact || bytecodeMode):
		return errors.New("--template requires source input and the AST interpreter")
	case templateMode && memoryTestHost:
		return errors.New("--template does not support --memory-test-host")
	}
	return nil
}

func compileRunTemplate(input string, opts frontend.Options, wantHints bool) (*compiledScript, bool, error) {
	// Templates only search explicit unit roots or the include directory.
	opts.UnitSearchPaths = unitSearchPaths
	opts.SkipTypeCheck = !typeCheck
	r, err := filter.Compile(input, filter.Options{Frontend: opts, Release: templateRelease})
	if err != nil {
		return nil, false, err
	}
	if r.HasFatalDiagnostics() || r.SemanticAttempted && !r.SemanticSuccessful {
		// Only the mapped diagnostics point into the template. The analyzer's
		// structured errors still refer to the synthesized server program.
		reported := *r
		reported.Analyzer = nil
		return nil, false, reportCompileFailure(&reported, input, opts.Filename)
	}
	messages, done := reportCompileMessages(r, wantHints)
	return &compiledScript{
		input: input, filename: opts.Filename, template: true, result: r,
		program: r.Program, usedUnits: extractUsedUnits(r.Program),
		searchPaths: opts.UnitSearchPaths, envelopeMsgs: messages,
	}, done, nil
}
