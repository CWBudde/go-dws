// Package wasmexec runs emitted WebAssembly with its JavaScript host in Node.js for backend tests.
package wasmexec

import (
	"github.com/cwbudde/go-dws/internal/backend"
	"github.com/cwbudde/go-dws/internal/backend/wasm"
	"github.com/cwbudde/go-dws/internal/testutil/nodeexec"
)

// Target compiles DWScript to WebAssembly with its JavaScript host for execution in Node.js.
func Target() backend.Target {
	return nodeexec.Target("wasm", wasm.Emit)
}
