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

// Fold total operations on scalar constants before emitting JavaScript.
// The syntax optimizer cannot see through the runtime's signed 64-bit
// narrowing calls. Never speculate about loads, calls or checked operations.
func (e *emitter) fold(in *ir.Instr) *ir.Instr {
	switch in.Op {
	case ir.OpConst:
		e.constants[in.Result] = in.Literal
	case ir.OpAdd, ir.OpSub, ir.OpMul:
		a, b := e.constants[in.Args[0]], e.constants[in.Args[1]]
		var value any
		switch in.Result.Type {
		case ir.Int:
			value = foldNumbers[int64](in.Op, a, b)
		case ir.Float:
			value = foldNumbers[float64](in.Op, a, b)
		}
		if value != nil {
			e.constants[in.Result] = value
			return &ir.Instr{Op: ir.OpConst, Literal: value, Result: in.Result, Pos: in.Pos}
		}
	}
	return in
}

func foldNumbers[T int64 | float64](op ir.Op, left, right any) any {
	x, ok := left.(T)
	y, both := right.(T)
	if !ok || !both {
		return nil
	}
	switch op {
	case ir.OpAdd:
		return x + y
	case ir.OpSub:
		return x - y
	case ir.OpMul:
		return x * y
	default:
		return nil
	}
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
