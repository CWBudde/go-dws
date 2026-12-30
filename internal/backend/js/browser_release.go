package js

import (
	"fmt"

	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/evanw/esbuild/pkg/api"
)

// BrowserOptions controls independent transformations on a single page
// program. The zero value emits the ordinary, readable JavaScript.
type BrowserOptions struct {
	Optimize  bool
	SmartLink bool
	Obfuscate bool
}

type methodSlot struct {
	signature *ir.Function
	index     int
}

// Only bypass dispatch when every implementation of the slot is the
// declaration itself. Interface and overridden calls keep their tables.
func directMethods(m *ir.Module) map[methodSlot]bool {
	direct := make(map[methodSlot]bool)
	for _, binding := range m.Dispatch {
		key := methodSlot{binding.Signature, binding.Slot}
		if binding.Target != binding.Signature || binding.Target.Builtin {
			direct[key] = false
		} else if _, seen := direct[key]; !seen {
			direct[key] = true
		}
	}
	return direct
}

// Fold total operations on scalar constants before emitting JavaScript.
// The syntax optimizer cannot see through the runtime's signed 64-bit
// narrowing calls. Never speculate about loads, calls or checked operations.
func (h *browserHost) fold(in *ir.Instr) *ir.Instr {
	switch in.Op {
	case ir.OpConst:
		h.constants[in.Result] = in.Literal
	case ir.OpAdd, ir.OpSub, ir.OpMul:
		a, b := h.constants[in.Args[0]], h.constants[in.Args[1]]
		var value any
		switch in.Result.Type {
		case ir.Int:
			value = foldNumbers[int64](in.Op, a, b)
		case ir.Float:
			value = foldNumbers[float64](in.Op, a, b)
		}
		if value != nil {
			h.constants[in.Result] = value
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

// Link the generated body before wrapping it. The final return keeps the
// entry routine live. Both page accessors and the generator's cross-tag
// binding stay outside this scope. All sections share one symbol graph,
// including callbacks bound by inline JavaScript and class dispatch tables.
// Rename only after wrapping. The outer accessor expressions are then
// free references to page variables, while the routines are private.
func (o BrowserOptions) transform(body string, rename bool) (string, error) {
	if !rename && !o.Optimize && !o.SmartLink {
		return body, nil
	}
	link := api.TreeShakingFalse
	if !rename && o.SmartLink {
		link = api.TreeShakingTrue
	}
	result := api.Transform(body, api.TransformOptions{
		Platform:          api.PlatformBrowser,
		Target:            api.ESNext,
		Supported:         map[string]bool{"inline-script": true},
		MinifySyntax:      o.Optimize && !rename,
		MinifyIdentifiers: rename,
		MinifyWhitespace:  o.Optimize,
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
