// Package jsexec runs emitted JavaScript in Node.js for backend tests.
package jsexec

import (
	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/js"
	"github.com/cwbudde/go-dws/internal/fixtureconfig"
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
