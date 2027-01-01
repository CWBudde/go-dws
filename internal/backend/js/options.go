package js

import (
	"fmt"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/cwbudde/go-dws/internal/ir"
)

// Options enables independent transformations of a standalone program.
// None changes the host, Variant representation, runtime checks or cleanup.
type Options struct {
	Optimize        bool // Fold constants and simplify JavaScript syntax.
	InlineMagics    bool // Inline supported builtins.
	SmartLink       bool // Remove unreachable declarations.
	Devirtualize    bool // Bypass dispatch for proven single targets.
	Obfuscate       bool // Rename private JavaScript identifiers.
	OptimizeForSize bool // Remove unnecessary whitespace.
}

// EmitWithOptions emits checked Node.js code with the selected transformations.
// The zero value produces the same bytes as Emit.
func EmitWithOptions(m *ir.Module, opts Options) ([]byte, error) {
	return emit(m, true, nil, opts)
}

// Transform only generated text. Keeping the default path out of esbuild
// preserves the readable emitter's spelling and formatting exactly.
func (o Options) transform(body string, platform api.Platform) (string, error) {
	if !o.Optimize && !o.SmartLink && !o.Obfuscate && !o.OptimizeForSize {
		return body, nil
	}
	link := api.TreeShakingFalse
	if o.SmartLink {
		link = api.TreeShakingTrue
	}
	result := api.Transform(body, api.TransformOptions{
		Platform:          platform,
		Target:            api.ESNext,
		Supported:         map[string]bool{"inline-script": true},
		MinifySyntax:      o.Optimize,
		MinifyIdentifiers: o.Obfuscate,
		MinifyWhitespace:  o.OptimizeForSize,
		TreeShaking:       link,
		IgnoreAnnotations: true,
		LegalComments:     api.LegalCommentsNone,
	})
	if len(result.Errors) > 0 {
		msg := api.FormatMessages(result.Errors, api.FormatMessagesOptions{Kind: api.ErrorMessage})
		return "", fmt.Errorf("generated JavaScript: %s", msg[0])
	}
	return string(result.Code), nil
}
