// Package jsexec runs emitted JavaScript in Node.js for backend tests.
package jsexec

import (
	"bytes"
	"context"
	"fmt"

	"github.com/evanw/esbuild/pkg/api"

	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
	"github.com/cwbudde/go-dws/internal/frontend"
	"github.com/cwbudde/go-dws/internal/ir"
	"github.com/cwbudde/go-dws/internal/lower"
	"github.com/cwbudde/go-dws/internal/testutil/nodeexec"
)

// Target reproduces the upstream JavaScript codegen configuration in Node.js.
func Target() backend.Target {
	return nodeexec.Target(fixtureconfig.JSCodegen, js.EmitForUJSCodeGen)
}

// DWScriptTarget runs the same JavaScript emitter as dwscript compile --target js.
func DWScriptTarget() backend.Target {
	return nodeexec.Target(fixtureconfig.JSDWScript, js.Emit)
}

// DWScriptTargetFor applies a row's generator switches to the production
// host. The frontend, Variant semantics and .txt expectations stay native.
func DWScriptTargetFor(p fixtureconfig.JavaScriptProfile) backend.Target {
	return nodeexec.Target(fixtureconfig.JSDWScript, func(m *ir.Module) ([]byte, error) {
		return js.EmitWithOptions(m, options(p))
	})
}

func options(p fixtureconfig.JavaScriptProfile) js.Options {
	return js.Options{
		Optimize: p.Optimize, InlineMagics: p.InlineMagics,
		SmartLink: p.SmartLink, Devirtualize: p.Devirtualize,
		Obfuscate: p.Obfuscate, OptimizeForSize: p.OptimizeForSize,
	}
}

// CompileFixture lowers and emits one checked upstream driver. The two
// compilation tests require a syntactically valid artifact without Node.js.
func CompileFixture(ctx context.Context, r *frontend.Result, dir string, p fixtureconfig.JavaScriptProfile) (backend.Program, error) {
	m, err := lower.JavaScript(r)
	if err != nil {
		return nil, err
	}
	code, err := js.EmitHarness(m, options(p))
	if err != nil {
		return nil, err
	}
	// Parse raw asm even when the profile skips all text transforms.
	// Syntax errors belong to the driver, before runtime completion is
	// required. Tool failures or an early process exit still invalidate a run.
	if p.CompileOnly || len(m.Inline) != 0 {
		if err := verifyEmission(code); err != nil {
			return nil, err
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return nodeexec.WriteProgram(dir, code)
}

func verifyEmission(code []byte) error {
	if len(bytes.TrimSpace(code)) == 0 {
		return fmt.Errorf("%w: empty JavaScript emission", backend.ErrUnsupported)
	}
	parsed := api.Transform(string(code), api.TransformOptions{Platform: api.PlatformNode, Target: api.ESNext})
	if len(parsed.Errors) != 0 {
		return fmt.Errorf("%w: invalid JavaScript: %s", backend.ErrUnsupported, parsed.Errors[0].Text)
	}
	return nil
}
