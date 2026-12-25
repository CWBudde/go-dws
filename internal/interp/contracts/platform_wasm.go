//go:build js && wasm

package contracts

import (
	"github.com/cwbudde/go-dws/pkg/platform"
	wasmplatform "github.com/cwbudde/go-dws/pkg/platform/wasm"
)

// DefaultPlatform creates a WASM platform with a fresh in-memory filesystem.
// Engines reuse the platform across runs so files stay local to each engine.
func DefaultPlatform() platform.Platform {
	return wasmplatform.NewWASMPlatform()
}
