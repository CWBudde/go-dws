package dwscript

import (
	"github.com/cwbudde/go-dws/internal/builtins"
	"github.com/cwbudde/go-dws/internal/hostplatform"
	"github.com/cwbudde/go-dws/pkg/platform"
)

// ShareGlobalVars wraps host with a fresh, concurrency-safe store for the
// script global-variable functions. Pass the same result to [WithPlatform]
// to share those variables across runs and engines in either compile mode.
// Each call creates an independent store. Expiration uses the host's clock.
// A nil host selects the default platform for this build.
//
// Without a store supplied by the host, the VM starts each run with empty
// globals and the evaluator uses its process-wide store. This wrapper does
// not change the lifetime of variables declared in a script.
func ShareGlobalVars(host platform.Platform) platform.Platform {
	if host == nil {
		host = hostplatform.Default()
	}
	store := builtins.NewGlobalVarStore()
	store.SetClock(host.Now)
	return &globalHost{Platform: host, store: store}
}

type globalHost struct {
	platform.Platform
	store *builtins.GlobalVarStore
}

func (h *globalHost) GlobalVars() *builtins.GlobalVarStore { return h.store }
