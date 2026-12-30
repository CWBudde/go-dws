//go:build js && wasm

// Package hostplatform selects the default platform shared by execution engines.
package hostplatform

import (
	"github.com/cwbudde/go-dws/pkg/platform"
	wasmplatform "github.com/cwbudde/go-dws/pkg/platform/wasm"
)

// Default creates a WASM platform with a fresh in-memory filesystem.
// Engines reuse the platform across runs so files stay local to each engine.
func Default() platform.Platform {
	return wasmplatform.NewWASMPlatform()
}
